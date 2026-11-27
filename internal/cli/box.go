/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package cli

// Il riepilogo per il terminale: tabelle in riquadri con i caratteri di
// disegno Unicode e, se richiesto, i colori ANSI del terminale (che seguono
// il suo tema, quindi anche quello di Omarchy).

import (
	"cmp"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"mononetscan/internal/history"
	"mononetscan/internal/lang"
	"mononetscan/internal/scanner"
)

// Stili ANSI. Con i colori spenti sono stringhe vuote.
type palette struct{ bold, dim, green, yellow, reset string }

func newPalette(color bool) palette {
	if !color {
		return palette{}
	}
	return palette{bold: "\x1b[1m", dim: "\x1b[2m", green: "\x1b[32m", yellow: "\x1b[33m", reset: "\x1b[0m"}
}

// cell è il testo di una casella e lo stile con cui scriverlo: la larghezza
// si calcola sul testo, senza i codici dei colori.
type cell struct {
	text  string
	style string
}

// WriteBoxed scrive il riepilogo per un terminale: un titolo con rete e ora,
// la tabella dei dispositivi in un riquadro, il totale e, se ce ne sono, gli
// assenti in un secondo riquadro.
func WriteBoxed(w io.Writer, subnet string, when time.Time, hosts []scanner.Host, d history.Diff, summary string, color bool) {
	p := newPalette(color)
	// Una riga vuota prima del titolo lo stacca dal comando appena scritto.
	fmt.Fprintf(w, "\n%sMonoNetScan%s %s· %s · %s%s\n", p.bold, p.reset, p.dim, subnet, lang.DateTime(when), p.reset)

	// La colonna dei segni c'è solo se qualche dispositivo ne ha uno.
	flags := false
	for _, h := range hosts {
		if d.Changed(history.Key(h.MAC, h.IP)) {
			flags = true
		}
	}
	head := []string{"IP", tr("NOME"), tr("PRODUTTORE"), tr("PORTE")}
	if flags {
		head = append(head, "")
	}
	rows := make([][]cell, 0, len(hosts))
	ports := 0
	for _, h := range hosts {
		ports += len(h.Ports)
		row := []cell{
			{h.IP, p.bold},
			{shorten(cmp.Or(h.Alias, h.Hostname, "—"), maxName), ""},
			{shorten(cmp.Or(h.Vendor, "—"), maxVendor), p.dim},
			{portList(h), ""},
		}
		if flags {
			k := history.Key(h.MAC, h.IP)
			switch {
			case d.New[k]:
				row = append(row, cell{tr("nuovo"), p.green + p.bold})
			case d.Changed(k):
				row = append(row, cell{tr("cambiato"), p.yellow + p.bold})
			default:
				row = append(row, cell{})
			}
		}
		rows = append(rows, row)
	}
	writeBox(w, head, rows, p)

	total := trf("Completata · %d dispositivi · %d porte aperte", len(hosts), ports)
	if summary != "" {
		total += " · " + summary
	}
	fmt.Fprintf(w, " %s\n", total)

	if len(d.Absent) > 0 {
		fmt.Fprintf(w, "\n%s%s%s\n", p.bold, tr("Assenti"), p.reset)
		rows = rows[:0]
		for _, a := range d.Absent {
			rows = append(rows, []cell{
				{a.Device.IP, p.dim},
				{shorten(cmp.Or(a.Device.Hostname, "—"), maxName), p.dim},
				{trf("Visto l'ultima volta il %s", lang.DateTime(a.LastSeen)), p.dim},
			})
		}
		writeBox(w, nil, rows, p)
	}
}

// writeBox disegna una tabella in un riquadro con angoli arrotondati; head,
// se c'è, è separata dalle righe da una linea.
func writeBox(w io.Writer, head []string, rows [][]cell, p palette) {
	n := len(head)
	if n == 0 && len(rows) > 0 {
		n = len(rows[0])
	}
	widths := make([]int, n)
	for i, h := range head {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, r := range rows {
		for i, c := range r {
			widths[i] = max(widths[i], utf8.RuneCountInString(c.text))
		}
	}

	line := func(left, mid, right string) {
		parts := make([]string, n)
		for i, wd := range widths {
			parts[i] = strings.Repeat("─", wd+2)
		}
		fmt.Fprintf(w, "%s%s%s%s%s\n", p.dim, left, strings.Join(parts, mid), right, p.reset)
	}
	row := func(cells []cell) {
		var b strings.Builder
		bar := p.dim + "│" + p.reset
		b.WriteString(bar)
		for i, c := range cells {
			pad := strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c.text))
			if c.style != "" && c.text != "" {
				fmt.Fprintf(&b, " %s%s%s%s ", c.style, c.text, p.reset, pad)
			} else {
				fmt.Fprintf(&b, " %s%s ", c.text, pad)
			}
			b.WriteString(bar)
		}
		fmt.Fprintln(w, b.String())
	}

	line("╭", "┬", "╮")
	if head != nil {
		hc := make([]cell, n)
		for i, h := range head {
			hc[i] = cell{h, p.bold}
		}
		row(hc)
		line("├", "┼", "┤")
	}
	for _, r := range rows {
		row(r)
	}
	line("╰", "┴", "╯")
}
