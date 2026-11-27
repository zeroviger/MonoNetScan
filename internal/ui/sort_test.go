/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

import (
	"slices"
	"testing"

	"mononetscan/internal/scanner"
)

func TestCompareHosts(t *testing.T) {
	hosts := []scanner.Host{
		{IP: "192.168.1.20", Hostname: "zeta.lan", Scanned: true},
		{IP: "192.168.1.3", Scanned: true, Ports: []scanner.Port{{Number: 22}, {Number: 80}}},
		{IP: "192.168.1.100", Hostname: "beta.lan", Alias: "Alfa", Scanned: true, Ports: []scanner.Port{{Number: 443}}},
		{IP: "192.168.1.9"}, // ancora in analisi
	}
	order := func(mode int) []string {
		hs := slices.Clone(hosts)
		slices.SortFunc(hs, func(a, b scanner.Host) int { return compareHosts(a, b, mode) })
		var ips []string
		for _, h := range hs {
			ips = append(ips, h.IP)
		}
		return ips
	}
	for mode, want := range map[int][]string{
		// IP come numeri, non come testo: .3 prima di .20 e .100.
		sortByIP: {"192.168.1.3", "192.168.1.9", "192.168.1.20", "192.168.1.100"},
		// Il nome dato dall'utente conta più di quello di rete; senza nome in fondo.
		sortByName: {"192.168.1.100", "192.168.1.20", "192.168.1.3", "192.168.1.9"},
		// Più porte prima; chi è ancora in analisi in fondo.
		sortByPorts: {"192.168.1.3", "192.168.1.100", "192.168.1.20", "192.168.1.9"},
	} {
		if got := order(mode); !slices.Equal(got, want) {
			t.Errorf("ordinamento %d: %v, atteso %v", mode, got, want)
		}
	}
}
