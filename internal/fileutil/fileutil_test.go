/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package fileutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	for _, content := range []string{"prima", "seconda versione"} {
		if err := WriteAtomic(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != content {
			t.Fatalf("contenuto %q, %v; atteso %q", got, err, content)
		}
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o644 {
		t.Errorf("permessi %v, attesi 0644", fi.Mode().Perm())
	}
	// Nessun file temporaneo rimasto nella cartella.
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("file nella cartella: %d, atteso 1", len(entries))
	}
	if err := WriteAtomic(filepath.Join(dir, "manca", "x"), nil, 0o644); err == nil {
		t.Error("cartella inesistente accettata")
	}
}
