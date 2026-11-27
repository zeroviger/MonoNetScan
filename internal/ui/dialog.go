/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

import (
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// newDialog crea una finestra di dialogo come quelle di MonoISO: modale,
// senza decorazioni e legata alla finestra principale, che il compositor
// centra sul programma. Restituisce la finestra, il contenitore in cui
// aggiungere i contenuti (il titolo c'è già) e la funzione che la chiude,
// collegata anche a Esc. Se persistent, chiudere la nasconde soltanto, per
// riusarla (le opzioni di scansione); altrimenti la distrugge.
func (w *Window) newDialog(title string, persistent bool) (*gtk.Window, *gtk.Box, func()) {
	d := gtk.NewWindow()
	d.SetTransientFor(&w.win.Window)
	d.SetModal(true)
	d.SetDecorated(false)
	d.SetResizable(false)
	d.SetTitle(title)

	closeDialog := d.Destroy
	if persistent {
		d.SetHideOnClose(true)
		closeDialog = func() { d.SetVisible(false) }
	}

	box := gtk.NewBox(gtk.OrientationVertical, 12)
	box.AddCSSClass("dialog")
	t := gtk.NewLabel(title)
	t.AddCSSClass("dialog-title")
	t.SetXAlign(0)
	box.Append(t)
	d.SetChild(box)

	keys := gtk.NewEventControllerKey()
	keys.ConnectKeyPressed(func(keyval, _ uint, _ gdk.ModifierType) bool {
		if keyval == gdk.KEY_Escape {
			closeDialog()
			return true
		}
		return false
	})
	d.AddController(keys)
	return d, box, closeDialog
}

// dialogButton crea un pulsante con testo per le finestre di dialogo; class
// è "primary" per l'azione principale, "flat" per le altre.
func dialogButton(label, class string, onClick func()) *gtk.Button {
	b := gtk.NewButtonWithLabel(label)
	b.AddCSSClass(class)
	b.ConnectClicked(onClick)
	return b
}

// appendDialogButtons aggiunge in fondo al dialogo la fila dei pulsanti,
// allineata a destra.
func appendDialogButtons(box *gtk.Box, buttons ...*gtk.Button) {
	row := gtk.NewBox(gtk.OrientationHorizontal, 8)
	row.SetHAlign(gtk.AlignEnd)
	row.SetMarginTop(8)
	for _, b := range buttons {
		row.Append(b)
	}
	box.Append(row)
}
