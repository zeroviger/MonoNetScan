/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

// Package cli è la scansione da terminale (mononetscan --scan): niente
// finestra, un riepilogo compatto su stdout e l'avanzamento su stderr. Non
// dipende da GTK.
package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"mononetscan/internal/aliases"
	"mononetscan/internal/history"
	"mononetscan/internal/lang"
	"mononetscan/internal/scanner"
)

// Codici d'uscita.
const (
	exitOK          = 0
	exitError       = 1
	exitInterrupted = 130 // come una shell interrotta da Ctrl+C
)

// Larghezza massima delle colonne di testo: oltre si accorcia con «…».
const (
	maxName   = 28
	maxVendor = 22
)

// Terminal dice che cosa sono stdout e stderr.
type Terminal struct {
	Progress bool // stderr è un terminale: si mostra l'avanzamento
	Boxed    bool // stdout è un terminale: riepilogo in riquadri
	Color    bool // con i riquadri, anche i colori (spenti da NO_COLOR)
}

// Scan scansiona la subnet (quella rilevata se vuota) con le stesse opzioni
// predefinite della finestra, aggiorna lo storico e scrive il riepilogo su
// out: in riquadri se è un terminale, come tabella semplice se è un file o
// una pipe, più comoda negli script. L'avanzamento va su progress solo se è
// un terminale. Restituisce il codice d'uscita.
func Scan(ctx context.Context, subnet string, out, progress io.Writer, term Terminal) int {
	if subnet == "" {
		var err error
		if subnet, _, err = scanner.DetectSubnet(); err != nil {
			fmt.Fprintln(progress, trf("Rete non rilevata: %s", err))
			return exitError
		}
	}
	opts := scanner.Options{Subnet: subnet, TopPorts: 100, ServiceVersion: true, Parallel: 8}

	names, err := aliases.Load(aliases.DefaultPath())
	if err != nil {
		fmt.Fprintln(progress, trf("Nomi dei dispositivi non letti: %s", err))
	}

	p := &progressLine{w: progress, live: term.Progress}
	p.show(trf("Ricerca dispositivi in %s…", subnet))
	var total, done int
	var mu sync.Mutex
	hosts, err := scanner.Run(ctx, opts, scanner.Callbacks{
		OnDiscovered: func(h []scanner.Host) {
			mu.Lock()
			defer mu.Unlock()
			total = len(h)
			p.show(trf("Scansione porte · %d/%d", done, total))
		},
		OnHost: func(int, scanner.Host) {
			mu.Lock()
			defer mu.Unlock()
			done++
			p.show(trf("Scansione porte · %d/%d", done, total))
		},
	})
	p.clear()
	switch {
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(progress, tr("Scansione interrotta"))
		return exitInterrupted
	case err != nil:
		fmt.Fprintln(progress, err)
		return exitError
	}

	for i := range hosts {
		if hosts[i].MAC != "" {
			hosts[i].Alias = names.Get(hosts[i].MAC)
		}
	}
	snap := history.NewSnapshot(time.Now(), opts, hosts)
	diff, err := history.NewStore(history.DefaultDir()).Record(snap)
	if err != nil {
		fmt.Fprintln(progress, trf("storico non aggiornato: %s", err))
	}
	// Anche per gli assenti vale il nome dato dall'utente.
	for i := range diff.Absent {
		if dev := &diff.Absent[i].Device; dev.MAC != "" {
			dev.Hostname = cmp.Or(names.Get(dev.MAC), dev.Hostname)
		}
	}

	if term.Boxed {
		WriteBoxed(out, subnet, snap.Time, hosts, diff, diff.Summary(snap), term.Color)
		return exitOK
	}
	if err := WriteSummary(out, hosts, diff, diff.Summary(snap)); err != nil {
		fmt.Fprintln(progress, err)
		return exitError
	}
	return exitOK
}

// WriteSummary scrive la tabella dei dispositivi, il totale con il
// confronto dello storico (summary, vuoto se non c'è nulla da dire) e gli
// assenti.
func WriteSummary(w io.Writer, hosts []scanner.Host, d history.Diff, summary string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join([]string{"IP", tr("NOME"), tr("PRODUTTORE"), tr("PORTE")}, "\t"))
	ports := 0
	for _, h := range hosts {
		ports += len(h.Ports)
		k := history.Key(h.MAC, h.IP)
		flag := ""
		switch {
		case d.New[k]:
			flag = "[" + tr("nuovo") + "]"
		case d.Changed(k):
			flag = "[" + tr("cambiato") + "]"
		}
		cells := []string{
			h.IP,
			shorten(cmp.Or(h.Alias, h.Hostname, "—"), maxName),
			shorten(cmp.Or(h.Vendor, "—"), maxVendor),
			portList(h),
		}
		// Il segno solo se c'è: una colonna vuota in fondo lascerebbe spazi
		// alla fine delle righe.
		if flag != "" {
			cells = append(cells, flag)
		}
		fmt.Fprintln(tw, strings.Join(cells, "\t"))
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	total := trf("Completata · %d dispositivi · %d porte aperte", len(hosts), ports)
	if summary != "" {
		total += " · " + summary
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, total)

	if len(d.Absent) > 0 {
		fmt.Fprintln(w, tr("Assenti")+":")
		tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, a := range d.Absent {
			fmt.Fprintln(tw, strings.Join([]string{
				"  " + a.Device.IP,
				shorten(cmp.Or(a.Device.Hostname, "—"), maxName),
				trf("Visto l'ultima volta il %s", lang.DateTime(a.LastSeen)),
			}, "\t"))
		}
		return tw.Flush()
	}
	return nil
}

// portList elenca le porte aperte: «22,80,443», «—» se non ce ne sono.
func portList(h scanner.Host) string {
	if h.Err != nil {
		return tr("errore")
	}
	if len(h.Ports) == 0 {
		return "—"
	}
	nums := make([]string, len(h.Ports))
	for i, p := range h.Ports {
		nums[i] = strconv.Itoa(p.Number)
		if p.Proto != "" && p.Proto != "tcp" {
			nums[i] += "/" + p.Proto
		}
	}
	return strings.Join(nums, ",")
}

// shorten accorcia s a max caratteri, con «…» in fondo.
func shorten(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// progressLine scrive l'avanzamento su una sola riga, riscritta con \r, solo
// se live.
type progressLine struct {
	w    io.Writer
	live bool
	last int // lunghezza dell'ultima riga, da cancellare
}

func (p *progressLine) show(s string) {
	if !p.live {
		return
	}
	pad := p.last - utf8.RuneCountInString(s)
	fmt.Fprint(p.w, "\r"+s+strings.Repeat(" ", max(pad, 0)))
	p.last = utf8.RuneCountInString(s)
}

func (p *progressLine) clear() {
	if p.live && p.last > 0 {
		fmt.Fprint(p.w, "\r"+strings.Repeat(" ", p.last)+"\r")
		p.last = 0
	}
}
