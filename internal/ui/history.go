/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

// Storico delle scansioni nella finestra: a fine scansione la si salva, la
// si confronta con le precedenti della stessa subnet e si segnano i
// dispositivi nuovi, quelli con porte cambiate e quelli assenti.

import (
	"time"

	"mononetscan/internal/history"
	"mononetscan/internal/lang"
	"mononetscan/internal/scanner"
)

// mark è ciò che lo storico dice di un dispositivo dell'elenco.
type mark struct {
	isNew    bool      // mai visto nelle scansioni precedenti
	absent   bool      // visto prima, non in questa scansione
	lastSeen time.Time // per gli assenti: l'ultima scansione in cui c'era
	opened   []string  // porte aperte rispetto alla scansione precedente ("22/tcp")
	closed   []string  // porte chiuse rispetto alla scansione precedente
}

// changed dice se il dispositivo va nel filtro «Novità».
func (m mark) changed() bool { return m.isNew || len(m.opened) > 0 || len(m.closed) > 0 }

// markOf restituisce i segni dell'host i (nessuno, se lo storico non ne ha).
func (w *Window) markOf(i int) mark {
	if i < 0 || i >= len(w.marks) {
		return mark{}
	}
	return w.marks[i]
}

// presentHosts sono gli host di questa scansione, senza gli assenti, che
// stanno in fondo a w.hosts.
func (w *Window) presentHosts() []scanner.Host {
	n := len(w.hosts)
	for n > 0 && w.markOf(n-1).absent {
		n--
	}
	return w.hosts[:n]
}

// recordScan salva la scansione appena finita, la confronta con le
// precedenti della stessa subnet e segna i dispositivi. Restituisce il
// riepilogo da aggiungere al messaggio di fine scansione (vuoto se non c'è
// nulla da dire). I dispositivi assenti vanno aggiunti dopo, con
// addAbsentRows, perché il riepilogo conta solo quelli presenti.
func (w *Window) recordScan() (summary string, diff history.Diff) {
	if w.history == nil {
		w.marks = make([]mark, len(w.hosts))
		return "", history.Diff{First: true}
	}
	snap := history.NewSnapshot(time.Now(), w.scanOpts, w.hosts)
	diff, w.historyErr = w.history.Record(snap)

	w.marks = make([]mark, len(w.hosts))
	for i, h := range w.hosts {
		k := history.Key(h.MAC, h.IP)
		w.marks[i] = mark{isNew: diff.New[k], opened: diff.Opened[k], closed: diff.Closed[k]}
	}
	if s := diff.Summary(snap); s != "" {
		summary = " · " + s
	}
	return summary, diff
}

// addAbsentRows aggiunge in fondo all'elenco i dispositivi assenti, visibili
// con il filtro «Assenti».
func (w *Window) addAbsentRows(diff history.Diff) {
	for _, a := range diff.Absent {
		h := a.Device.Host()
		w.applyAlias(&h)
		i := len(w.hosts)
		w.hosts = append(w.hosts, h)
		w.marks = append(w.marks, mark{absent: true, lastSeen: a.LastSeen})
		w.appendRow(i)
	}
	w.updateCounts()
}

// historyNote è la riga sotto il titolo dei dettagli: da quando il
// dispositivo manca, o che è nuovo.
func historyNote(m mark) string {
	switch {
	case m.absent:
		return trf("Non presente in questa scansione · visto l'ultima volta il %s", lang.DateTime(m.lastSeen))
	case m.isNew:
		return tr("Nuovo: mai visto nelle scansioni precedenti di questa rete")
	}
	return ""
}
