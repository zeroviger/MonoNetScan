/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

// Package fileutil contiene la scrittura sicura dei file, usata per le
// icone in cache, per i nomi dei dispositivi e per i report esportati.
package fileutil

import (
	"os"
	"path/filepath"
)

// WriteAtomic scrive data in path senza mai lasciare un file a metà: scrive
// in un file temporaneo nella stessa cartella e alla fine lo rinomina, così
// chi legge path trova sempre il contenuto vecchio o quello nuovo, anche se
// la scrittura si interrompe (disco pieno, programma chiuso). Anche due
// processi che scrivono lo stesso file non si mescolano.
func WriteAtomic(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	// Dopo la rinomina il file temporaneo non c'è più e Remove non fa nulla.
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	// CreateTemp crea il file leggibile solo dal proprietario.
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
