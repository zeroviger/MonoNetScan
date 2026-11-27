/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package aliases

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "nomi.json")
	s, err := Load(path)
	if err != nil || s.Get("aa:bb:cc:dd:ee:ff") != "" {
		t.Fatalf("file mancante: %v", err)
	}
	if err := s.Set("aa:bb:cc:dd:ee:ff", "  Stampante ufficio "); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("", "senza MAC"); err == nil {
		t.Error("nome senza MAC accettato")
	}

	s2, err := Load(path)
	if err != nil || s2.Get("AA:BB:CC:DD:EE:FF") != "Stampante ufficio" {
		t.Fatalf("nome non salvato: %q, %v", s2.Get("AA:BB:CC:DD:EE:FF"), err)
	}
	if err := s2.Set("AA:BB:CC:DD:EE:FF", ""); err != nil || s2.Get("AA:BB:CC:DD:EE:FF") != "" {
		t.Errorf("nome non tolto: %v", err)
	}

	if err := os.WriteFile(path, []byte("{rotto"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s3, err := Load(path); err == nil || s3 == nil {
		t.Error("un file rovinato deve dare un errore e un elenco vuoto")
	}
}
