/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

// Package aliases conserva i nomi che l'utente dà ai dispositivi, legati al
// MAC (l'IP può cambiare a ogni accensione), in
// ~/.config/mononetscan/nomi.json.
package aliases

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"mononetscan/internal/fileutil"
)

// Store è l'elenco dei nomi, per MAC in maiuscolo.
type Store struct {
	path  string
	names map[string]string
}

// DefaultPath è il file dei nomi nella configurazione dell'utente.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "mononetscan", "nomi.json")
}

// Load legge i nomi da path. Un file mancante dà un elenco vuoto; un file
// illeggibile dà un elenco vuoto e l'errore, così l'app funziona comunque.
func Load(path string) (*Store, error) {
	s := &Store{path: path, names: map[string]string{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var names map[string]string
	if err := json.Unmarshal(data, &names); err != nil {
		return s, err
	}
	for mac, name := range names {
		if mac, name = key(mac), strings.TrimSpace(name); mac != "" && name != "" {
			s.names[mac] = name
		}
	}
	return s, nil
}

// Get restituisce il nome dato al dispositivo con quel MAC, o "".
func (s *Store) Get(mac string) string {
	return s.names[key(mac)]
}

// Set dà un nome al dispositivo (un nome vuoto lo toglie) e salva subito.
func (s *Store) Set(mac, name string) error {
	k := key(mac)
	if k == "" {
		return errors.New(tr("il dispositivo non ha un MAC"))
	}
	if name = strings.TrimSpace(name); name == "" {
		delete(s.names, k)
	} else {
		s.names[k] = name
	}
	return s.save()
}

func key(mac string) string {
	return strings.ToUpper(strings.TrimSpace(mac))
}

// save scrive il file senza mai lasciarlo a metà.
func (s *Store) save() error {
	if s.path == "" {
		return errors.New(tr("cartella di configurazione non trovata"))
	}
	data, err := json.MarshalIndent(s.names, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	return fileutil.WriteAtomic(s.path, append(data, '\n'), 0o600)
}
