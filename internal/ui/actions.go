/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

// Azioni sul dispositivo selezionato, nei pulsanti dell'intestazione dei
// dettagli: riscansione, ping, SSH, Wake-on-LAN, nome personalizzato e
// copia dell'indirizzo.

import (
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"mononetscan/internal/aliases"
	"mononetscan/internal/lang"
	"mononetscan/internal/scanner"
)

// loadAliases legge i nomi dati ai dispositivi. Un file rovinato non
// blocca l'app: si parte con un elenco vuoto e lo si segnala.
func (w *Window) loadAliases() {
	store, err := aliases.Load(aliases.DefaultPath())
	w.aliases = store
	if err != nil {
		glib.IdleAdd(func() { w.setStatus(trf("Nomi dei dispositivi non letti: %s", err), true) })
	}
}

// applyAlias mette nell'host il nome che l'utente gli ha dato, se c'è.
func (w *Window) applyAlias(h *scanner.Host) {
	if h.MAC != "" {
		h.Alias = w.aliases.Get(h.MAC)
	}
}

// currentOptions legge le opzioni di scansione dalla finestra delle opzioni.
func (w *Window) currentOptions() scanner.Options {
	return scanner.Options{
		Subnet:         strings.TrimSpace(w.subnetEntry.Text()),
		TopPorts:       w.portsSpin.ValueAsInt(),
		AllPorts:       w.allPorts.Active(),
		ServiceVersion: w.versions.Active(),
		Parallel:       w.parallel.ValueAsInt(),
	}
}

// appendHostActions aggiunge all'intestazione i pulsanti per l'host i.
func (w *Window) appendHostActions(head *gtk.Box, i int) {
	h := w.hosts[i]
	// Le icone dei pulsanti vanno via con il pannello dei dettagli.
	button := func(iconName, tooltip string, onClick func()) *gtk.Button {
		return w.iconButton(&w.previewIcons, iconName, tooltip, onClick)
	}

	absent := w.markOf(i).absent

	rescan := button("refresh-cw", tr("Riscansiona questo dispositivo"), func() { w.rescanHost(h.IP) })
	switch {
	case w.cancel != nil:
		rescan.SetSensitive(false)
		rescan.SetTooltipText(tr("Riscansione disponibile a scansione finita"))
	case w.rescans[h.IP] != nil:
		rescan.SetSensitive(false)
		rescan.SetTooltipText(tr("Riscansione in corso…"))
	}
	// Un dispositivo assente si può solo provare a raggiungere (ping), accendere
	// (Wake-on-LAN), rinominare o copiare: le altre azioni richiedono che sia in
	// rete, e il suo IP potrebbe ormai essere di un altro dispositivo.
	if !absent {
		head.Append(rescan)
	}

	head.Append(button("activity", tr("Ping"), func() { w.pingHost(h.IP) }))

	if hasPort(h, 22) && !absent {
		head.Append(button("terminal", tr("Apri SSH in un terminale"), func() { w.sshHost(h.IP) }))
	}
	if h.MAC != "" {
		head.Append(button("power", tr("Accendi con Wake-on-LAN"), func() { w.wakeHost(h.MAC) }))
	}

	rename := button("pencil", tr("Dai un nome al dispositivo"), func() { w.renameHost(h.IP) })
	if h.MAC == "" {
		rename.SetSensitive(false)
		rename.SetTooltipText(tr("Serve il MAC per riconoscere il dispositivo anche se cambia IP"))
	}
	head.Append(rename)

	head.Append(button("copy", tr("Copia indirizzo IP"), func() {
		w.win.Clipboard().SetText(h.IP)
		w.setStatus(trf("Copiato %s", h.IP), false)
	}))
}

// hostIndex restituisce la posizione dell'host con quell'IP, o -1.
func (w *Window) hostIndex(ip string) int {
	for i, h := range w.hosts {
		if h.IP == ip {
			return i
		}
	}
	return -1
}

// rescanHost analizza di nuovo un solo dispositivo con le opzioni attuali.
func (w *Window) rescanHost(ip string) {
	i := w.hostIndex(ip)
	if i < 0 || w.cancel != nil || w.rescans[ip] != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.rescans[ip] = cancel
	gen := w.generation
	old := w.hosts[i]
	opts := w.currentOptions()

	w.hosts[i].Scanned = false
	w.refreshRow(i)
	if i == w.selected {
		w.showHost(i)
	}
	w.setStatus(trf("Riscansione di %s…", ip), false)

	go func() {
		h := scanner.ScanHost(ctx, old, opts)
		glib.IdleAdd(func() {
			cancel()
			delete(w.rescans, ip)
			i := w.hostIndex(ip)
			if gen != w.generation || i < 0 {
				return // nel frattempo è partita una scansione nuova
			}
			if ctx.Err() != nil {
				h = old
			}
			w.applyAlias(&h)
			w.hosts[i] = h
			w.refreshRow(i)
			w.rows[i].row.Changed()
			if i == w.selected {
				w.showHost(i)
			}
			w.updateCounts()
			switch {
			case h.Err != nil:
				w.setStatus(trf("Riscansione di %s: %s", ip, h.Err), true)
			default:
				w.setStatus(trf("Riscansione di %s completata · %d porte aperte", ip, len(h.Ports)), false)
			}
		})
	}()
}

// cancelRescans annulla le riscansioni in corso (parte una scansione nuova).
func (w *Window) cancelRescans() {
	for ip, cancel := range w.rescans {
		cancel()
		delete(w.rescans, ip)
	}
}

// pingHost fa un ping e ne mostra il risultato nella barra di stato.
func (w *Window) pingHost(ip string) {
	w.setStatus(trf("Ping di %s…", ip), false)
	go func() {
		r, err := scanner.Ping(context.Background(), ip)
		glib.IdleAdd(func() {
			switch {
			case err != nil:
				w.setStatus(trf("Ping di %s non riuscito: %s", ip, err), true)
			case r.Received == 0:
				w.setStatus(trf("Ping di %s: nessuna risposta su %d", ip, r.Sent), true)
			default:
				w.setStatus(trf("Ping di %s: %d/%d risposte · %s ms in media", ip, r.Received, r.Sent, lang.Decimal(r.AvgMs, 1)), false)
			}
		})
	}()
}

// Terminali provati, nell'ordine, se manca xdg-terminal-exec: comando e
// argomento che precede il comando da eseguire.
var terminals = [][2]string{
	{"alacritty", "-e"}, {"kitty", ""}, {"ghostty", "-e"}, {"foot", ""},
	{"gnome-terminal", "--"}, {"konsole", "-e"}, {"xterm", "-e"},
}

// sshHost apre ssh verso il dispositivo nel terminale predefinito.
func (w *Window) sshHost(ip string) {
	args, err := terminalCommand("ssh", ip)
	if err == nil {
		cmd := exec.Command(args[0], args[1:]...)
		if err = cmd.Start(); err == nil {
			// Senza Wait il terminale, una volta chiuso, resterebbe un
			// processo "zombie" fino alla chiusura di MonoNetScan.
			go cmd.Wait()
		}
	}
	if err != nil {
		w.setStatus(trf("Impossibile aprire il terminale: %s", err), true)
		return
	}
	w.setStatus(trf("SSH verso %s aperto in un terminale", ip), false)
}

// openURL apre l'indirizzo nel browser predefinito con il lanciatore di
// GTK, che passa dal portale del desktop e non lascia processi da attendere.
func (w *Window) openURL(url string) {
	launcher := gtk.NewURILauncher(url)
	launcher.Launch(context.Background(), &w.win.Window, func(res gio.AsyncResulter) {
		if err := launcher.LaunchFinish(res); err != nil {
			w.setStatus(trf("Impossibile aprire il browser: %s", err), true)
		}
	})
}

// terminalCommand costruisce il comando che esegue cmd in un terminale:
// xdg-terminal-exec (lo standard usato da Omarchy), poi $TERMINAL, poi i
// terminali più diffusi.
func terminalCommand(cmd ...string) ([]string, error) {
	if p, err := exec.LookPath("xdg-terminal-exec"); err == nil {
		return append([]string{p}, cmd...), nil
	}
	if t := os.Getenv("TERMINAL"); t != "" {
		if p, err := exec.LookPath(t); err == nil {
			return append([]string{p, "-e"}, cmd...), nil
		}
	}
	for _, t := range terminals {
		if p, err := exec.LookPath(t[0]); err == nil {
			args := []string{p}
			if t[1] != "" {
				args = append(args, t[1])
			}
			return append(args, cmd...), nil
		}
	}
	return nil, errors.New(tr("nessun terminale trovato"))
}

// wakeHost invia il pacchetto Wake-on-LAN al MAC.
func (w *Window) wakeHost(mac string) {
	if err := scanner.WakeOnLAN(mac, strings.TrimSpace(w.subnetEntry.Text())); err != nil {
		w.setStatus(trf("Wake-on-LAN non inviato: %s", err), true)
		return
	}
	w.setStatus(trf("Wake-on-LAN inviato a %s", mac), false)
}

// renameHost chiede il nome da dare al dispositivo, in una finestra al
// centro del programma come quella delle opzioni. Un nome vuoto toglie
// quello dato prima.
func (w *Window) renameHost(ip string) {
	i := w.hostIndex(ip)
	if i < 0 || w.hosts[i].MAC == "" {
		return
	}
	mac := w.hosts[i].MAC

	d, box, closeDialog := w.newDialog(tr("Nome del dispositivo"), false)
	info := gtk.NewLabel(trf("%s · %s\nIl nome resta legato al MAC, anche se l'IP cambia. Vuoto per toglierlo.", ip, mac))
	info.AddCSSClass("empty")
	info.SetXAlign(0)
	box.Append(info)

	entry := gtk.NewEntry()
	entry.SetText(w.hosts[i].Alias)
	// Nel campo vuoto si suggerisce il nome di rete, se c'è.
	entry.SetPlaceholderText(cmp.Or(w.hosts[i].Hostname, tr("es. Stampante ufficio")))
	entry.SetWidthChars(32)
	box.Append(entry)

	save := func() {
		name := entry.Text()
		closeDialog()
		if err := w.aliases.Set(mac, name); err != nil {
			w.setStatus(trf("Nome non salvato: %s", err), true)
			return
		}
		// Lo stesso MAC può comparire una volta sola, ma l'IP può essere
		// cambiato nel frattempo: si aggiornano tutte le righe con quel MAC.
		for j := range w.hosts {
			if strings.EqualFold(w.hosts[j].MAC, mac) {
				w.applyAlias(&w.hosts[j])
				w.refreshRow(j)
				w.rows[j].row.Changed()
				if j == w.selected {
					w.showHost(j)
				}
			}
		}
		w.updateCounts()
		w.updateCrumbs()
		if strings.TrimSpace(name) == "" {
			w.setStatus(trf("Nome tolto da %s", ip), false)
		} else {
			w.setStatus(trf("Nome salvato per %s", ip), false)
		}
	}
	entry.ConnectActivate(save)

	appendDialogButtons(box,
		dialogButton(tr("Annulla"), "flat", closeDialog),
		dialogButton(tr("Salva"), "primary", save))
	d.SetVisible(true)
	entry.GrabFocus()
}
