/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

// SetupLog limita i messaggi sul terminale ad avvisi ed errori, come in
// MonoISO. gotk4 manda i messaggi di GLib e GTK a slog, che di suo stampa
// anche quelli informativi (per esempio decine di righe del loader Vulkan
// a ogni avvio). G_MESSAGES_DEBUG, come nelle app GTK in C, riattiva tutto.
// Va chiamata prima di creare l'applicazione GTK.
func SetupLog() {
	debug := os.Getenv("G_MESSAGES_DEBUG") != ""
	level := slog.LevelWarn
	if debug {
		level = slog.LevelDebug
	}
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(logFilter{h, debug}))
}

// Avvisi di GTK innocui, che non dicono nulla di utile a chi usa l'app.
var ignoredWarnings = []string{
	// Il compositor segnala un fotogramma con qualche millisecondo di
	// differenza dal previsto.
	"Duplicate call to gdk_frame_timings_presented()",
}

// logFilter scarta gli ignoredWarnings, salvo con G_MESSAGES_DEBUG, e passa
// il resto all'handler che contiene.
type logFilter struct {
	slog.Handler
	debug bool
}

func (f logFilter) Handle(ctx context.Context, r slog.Record) error {
	if !f.debug {
		for _, w := range ignoredWarnings {
			if strings.HasPrefix(r.Message, w) {
				return nil
			}
		}
	}
	return f.Handler.Handle(ctx, r)
}

func (f logFilter) WithAttrs(a []slog.Attr) slog.Handler {
	return logFilter{f.Handler.WithAttrs(a), f.debug}
}

func (f logFilter) WithGroup(g string) slog.Handler {
	return logFilter{f.Handler.WithGroup(g), f.debug}
}
