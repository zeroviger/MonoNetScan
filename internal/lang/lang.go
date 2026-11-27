/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

// Package lang sceglie tra italiano e inglese e traduce le scritte, come in
// MonoISO: sono in italiano nel codice e passano da Tr e Trf, che ogni
// pacchetto chiama con due alias locali, tr e trf, dichiarati nel suo
// tr.go. TestTranslations controlla che ogni scritta abbia la traduzione.
package lang

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var italian = FromSystem()

// FromSystem segue l'ordine di gettext: LANGUAGE (un elenco, conta la
// prima), poi LC_ALL, LC_MESSAGES e LANG. "C", "POSIX" e nessuna variabile
// valgono inglese.
func FromSystem() bool {
	if l := os.Getenv("LANGUAGE"); l != "" {
		return strings.HasPrefix(strings.Split(l, ":")[0], "it")
	}
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := os.Getenv(v); l != "" {
			return strings.HasPrefix(l, "it")
		}
	}
	return false
}

// Tr restituisce la scritta nella lingua del sistema.
func Tr(s string) string {
	if italian {
		return s
	}
	if t, ok := english[s]; ok {
		return t
	}
	return s
}

// Trf traduce un formato e lo completa come fmt.Sprintf.
func Trf(format string, args ...any) string {
	return fmt.Sprintf(Tr(format), args...)
}

// Italian dice se l'interfaccia è in italiano.
func Italian() bool { return italian }

// SetItalian sceglie la lingua; serve ai test.
func SetItalian(yes bool) { italian = yes }

// DateTime scrive data e ora locali: «27/11/2026 18:30» in italiano,
// «2026-11-27 18:30» in inglese, dove 11/27 e 27/11 si confonderebbero.
func DateTime(t time.Time) string {
	if italian {
		return t.Local().Format("02/01/2006 15:04")
	}
	return t.Local().Format("2006-01-02 15:04")
}

// Decimal scrive un numero con prec decimali e la virgola in italiano.
func Decimal(v float64, prec int) string {
	s := strconv.FormatFloat(v, 'f', prec, 64)
	if italian {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}
