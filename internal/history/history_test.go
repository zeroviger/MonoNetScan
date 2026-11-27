/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package history

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"mononetscan/internal/scanner"
)

var opts = scanner.Options{Subnet: "192.168.1.0/24", TopPorts: 100}

func host(ip, mac string, ports ...int) scanner.Host {
	h := scanner.Host{IP: ip, MAC: mac, Scanned: true}
	for _, p := range ports {
		h.Ports = append(h.Ports, scanner.Port{Number: p, Proto: "tcp"})
	}
	return h
}

func TestSaveLoadPrune(t *testing.T) {
	st := NewStore(t.TempDir())
	t0 := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	for i := range MaxSnapshots + 3 {
		s := NewSnapshot(t0.Add(time.Duration(i)*time.Minute), opts, []scanner.Host{host("192.168.1.1", "AA:BB:CC:00:00:01", 80)})
		if err := st.Save(s); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.Load(opts.Subnet)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != MaxSnapshots {
		t.Fatalf("scansioni tenute: %d, attese %d", len(got), MaxSnapshots)
	}
	if !got[0].Time.Equal(t0.Add((MaxSnapshots + 2) * time.Minute)) {
		t.Errorf("la prima deve essere la più recente: %v", got[0].Time)
	}
	if d := got[0].Devices[0]; d.MAC != "AA:BB:CC:00:00:01" || len(d.Ports) != 1 || d.Ports[0].Number != 80 {
		t.Errorf("dispositivo letto male: %+v", d)
	}

	// Un file rovinato o di un altro formato viene saltato.
	dir := st.subnetDir(opts.Subnet)
	os.WriteFile(filepath.Join(dir, "99999999-rotto.json"), []byte("{rotto"), 0o600)
	os.WriteFile(filepath.Join(dir, "99999999-futuro.json"), []byte(`{"formato": 99}`), 0o600)
	if got, _ := st.Load(opts.Subnet); len(got) != MaxSnapshots {
		t.Errorf("con file rovinati: %d scansioni", len(got))
	}
	// Una subnet mai scansionata non ha scansioni e non è un errore.
	if got, err := st.Load("10.0.0.0/8"); err != nil || len(got) != 0 {
		t.Errorf("subnet nuova: %v, %v", got, err)
	}
}

func TestCompare(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	older := NewSnapshot(t0, opts, []scanner.Host{
		host("192.168.1.1", "AA:00:00:00:00:01", 53, 80),
		host("192.168.1.50", "AA:00:00:00:00:50", 22), // poi spento
	})
	prev := NewSnapshot(t0.Add(24*time.Hour), opts, []scanner.Host{
		host("192.168.1.1", "AA:00:00:00:00:01", 53, 80),
		host("192.168.1.7", "", 9100), // senza MAC: riconosciuto dall'IP
	})
	cur := NewSnapshot(t0.Add(48*time.Hour), opts, []scanner.Host{
		host("192.168.1.2", "AA:00:00:00:00:01", 53, 443), // stesso MAC, IP cambiato
		host("192.168.1.7", "", 9100),
		host("192.168.1.99", "AA:00:00:00:00:99", 8080), // mai visto
	})

	d := Compare(cur, []Snapshot{prev, older})
	router := Key("AA:00:00:00:00:01", "")
	if d.First || !d.New[Key("AA:00:00:00:00:99", "")] || len(d.New) != 1 {
		t.Errorf("nuovi: %v (prima: %v)", d.New, d.First)
	}
	if !slices.Equal(d.Opened[router], []string{"443/tcp"}) || !slices.Equal(d.Closed[router], []string{"80/tcp"}) {
		t.Errorf("porte del router: aperte %v, chiuse %v", d.Opened[router], d.Closed[router])
	}
	if d.Changed(Key("", "192.168.1.7")) {
		t.Error("la stampante non è cambiata")
	}
	if len(d.Absent) != 1 || d.Absent[0].Device.IP != "192.168.1.50" || !d.Absent[0].LastSeen.Equal(t0) {
		t.Errorf("assenti: %+v", d.Absent)
	}

	// Prima scansione: niente è nuovo.
	if d := Compare(cur, nil); !d.First || len(d.New) != 0 {
		t.Errorf("prima scansione: %+v", d)
	}

	// Porte analizzate diverse: le porte non si confrontano.
	all := opts
	all.AllPorts = true
	if d := Compare(NewSnapshot(t0.Add(72*time.Hour), all, []scanner.Host{host("192.168.1.2", "AA:00:00:00:00:01", 53)}), []Snapshot{prev}); len(d.Closed) != 0 {
		t.Errorf("porte confrontate con un'analisi diversa: %v", d.Closed)
	}
}
