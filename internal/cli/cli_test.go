/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package cli

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"mononetscan/internal/history"
	"mononetscan/internal/lang"
	"mononetscan/internal/scanner"
)

func TestWriteSummary(t *testing.T) {
	lang.SetItalian(true)
	hosts := []scanner.Host{
		{IP: "192.168.1.1", Hostname: "router.lan", Vendor: "zte", MAC: "AA:00:00:00:00:01", Scanned: true,
			Ports: []scanner.Port{{Number: 53, Proto: "tcp"}, {Number: 53, Proto: "udp"}, {Number: 443, Proto: "tcp"}}},
		{IP: "192.168.1.42", Hostname: "TV soggiorno", Alias: "Televisore", MAC: "AA:00:00:00:00:42", Scanned: true,
			Ports: []scanner.Port{{Number: 8001, Proto: "tcp"}}},
		{IP: "192.168.1.57", Scanned: true},
		{IP: "192.168.1.60", Vendor: "Un produttore con un nome davvero lunghissimo", Scanned: true, Err: errors.New("x")},
	}
	d := history.Diff{
		New:    map[string]bool{history.Key("AA:00:00:00:00:42", ""): true},
		Opened: map[string][]string{history.Key("AA:00:00:00:00:01", ""): {"443/tcp"}},
		Absent: []history.Absent{{Device: history.Device{IP: "192.168.1.64", Hostname: "portatile.lan"},
			LastSeen: time.Date(2026, 11, 24, 21, 15, 0, 0, time.Local)}},
	}
	var b bytes.Buffer
	if err := WriteSummary(&b, hosts, d, "nuovi: 1 · porte cambiate: 1 · assenti: 1"); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"IP            NOME        PRODUTTORE              PORTE\n",
		"53,53/udp,443", "[cambiato]",
		"Televisore", "[nuovo]", // il nome dato dall'utente vince su quello di rete
		"Un produttore con un …", "errore",
		"Completata · 4 dispositivi · 4 porte aperte · nuovi: 1 · porte cambiate: 1 · assenti: 1",
		"Assenti:", "192.168.1.64  portatile.lan  Visto l'ultima volta il 24/11/2026 21:15",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("manca %q in:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasSuffix(line, " ") {
			t.Errorf("spazi in fondo alla riga %q", line)
		}
	}
	if strings.Contains(out, "TV soggiorno") {
		t.Errorf("il nome di rete non deve comparire se c'è quello dato dall'utente:\n%s", out)
	}
}

func TestProgressLine(t *testing.T) {
	var b bytes.Buffer
	(&progressLine{w: &b}).show("non live")
	if b.Len() != 0 {
		t.Errorf("senza terminale l'avanzamento non va scritto: %q", b.String())
	}
	p := &progressLine{w: &b, live: true}
	p.show("Scansione porte · 10/12")
	p.show("fine")
	p.clear()
	if got := b.String(); !strings.HasPrefix(got, "\rScansione porte · 10/12\rfine   ") || !strings.HasSuffix(got, "\r") {
		t.Errorf("avanzamento: %q", got)
	}
}

func TestWriteBoxed(t *testing.T) {
	lang.SetItalian(true)
	hosts := []scanner.Host{
		{IP: "192.168.1.1", Hostname: "router.lan", Vendor: "zte", MAC: "AA:00:00:00:00:01", Scanned: true,
			Ports: []scanner.Port{{Number: 53, Proto: "tcp"}, {Number: 443, Proto: "tcp"}}},
		{IP: "192.168.1.42", Hostname: "TV soggiorno", MAC: "AA:00:00:00:00:42", Scanned: true},
	}
	d := history.Diff{
		New: map[string]bool{history.Key("AA:00:00:00:00:42", ""): true},
		Absent: []history.Absent{{Device: history.Device{IP: "192.168.1.64", Hostname: "portatile.lan"},
			LastSeen: time.Date(2026, 11, 24, 21, 15, 0, 0, time.Local)}},
	}
	when := time.Date(2026, 11, 27, 12, 50, 0, 0, time.Local)

	var b bytes.Buffer
	WriteBoxed(&b, "192.168.1.0/24", when, hosts, d, "nuovi: 1 · assenti: 1", false)
	want := `
MonoNetScan · 192.168.1.0/24 · 27/11/2026 12:50
╭──────────────┬──────────────┬────────────┬────────┬───────╮
│ IP           │ NOME         │ PRODUTTORE │ PORTE  │       │
├──────────────┼──────────────┼────────────┼────────┼───────┤
│ 192.168.1.1  │ router.lan   │ zte        │ 53,443 │       │
│ 192.168.1.42 │ TV soggiorno │ —          │ —      │ nuovo │
╰──────────────┴──────────────┴────────────┴────────┴───────╯
 Completata · 2 dispositivi · 2 porte aperte · nuovi: 1 · assenti: 1

Assenti
╭──────────────┬───────────────┬──────────────────────────────────────────╮
│ 192.168.1.64 │ portatile.lan │ Visto l'ultima volta il 24/11/2026 21:15 │
╰──────────────┴───────────────┴──────────────────────────────────────────╯
`
	if got := b.String(); got != want {
		t.Errorf("riquadri senza colori:\n%s\natteso:\n%s", got, want)
	}

	// Con i colori i bordi restano allineati: i codici ANSI non contano
	// nella larghezza.
	b.Reset()
	WriteBoxed(&b, "192.168.1.0/24", when, hosts, d, "", true)
	plain := ansi.ReplaceAllString(b.String(), "")
	for i, line := range strings.Split(strings.TrimSpace(plain), "\n")[1:4] { // TrimSpace toglie la riga vuota
		if n := utf8.RuneCountInString(line); n != 61 {
			t.Errorf("riga %d larga %d invece di 61: %q", i, n, line)
		}
	}
	if !strings.Contains(b.String(), "\x1b[32m\x1b[1mnuovo") {
		t.Error("il segno «nuovo» deve essere verde")
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")
