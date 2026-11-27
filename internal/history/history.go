/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

// Package history salva le scansioni completate e confronta l'ultima con
// quelle precedenti: dispositivi nuovi, dispositivi assenti, porte aperte o
// chiuse da una scansione all'altra.
//
// Ogni scansione è un file JSON in
// ~/.local/share/mononetscan/scansioni/<subnet>/<data>.json; per ogni
// subnet restano le ultime MaxSnapshots.
package history

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"mononetscan/internal/fileutil"
	"mononetscan/internal/scanner"
)

// MaxSnapshots è il numero di scansioni tenute per ogni subnet: bastano a
// ricordare per settimane i dispositivi che si accendono di rado, senza
// riempire il disco.
const MaxSnapshots = 50

// formatVersion cambia se cambia il formato dei file: quelli di un formato
// sconosciuto vengono ignorati invece di essere letti male.
const formatVersion = 1

// Snapshot è una scansione salvata.
type Snapshot struct {
	Format  int       `json:"formato"`
	Time    time.Time `json:"ora"`
	Subnet  string    `json:"subnet"`
	Ports   PortScope `json:"porte"`
	Devices []Device  `json:"dispositivi"`
}

// PortScope dice quali porte sono state analizzate: due scansioni si
// confrontano sulle porte solo se hanno analizzato le stesse.
type PortScope struct {
	All bool `json:"tutte"`
	Top int  `json:"piu_comuni"`
}

// Device è un dispositivo salvato, senza ciò che dipende dalla sessione
// (errori, nome dato dall'utente: quello sta in aliases).
type Device struct {
	IP       string         `json:"ip"`
	MAC      string         `json:"mac,omitempty"`
	Vendor   string         `json:"produttore,omitempty"`
	Hostname string         `json:"nome,omitempty"`
	Model    string         `json:"modello,omitempty"`
	UPnPType string         `json:"tipo_upnp,omitempty"`
	Ports    []scanner.Port `json:"porte,omitempty"`
}

// NewSnapshot crea la scansione da salvare. I dispositivi in cui l'analisi
// delle porte è fallita sono tenuti, ma senza porte: non si saprebbe se sono
// chiuse.
func NewSnapshot(t time.Time, opts scanner.Options, hosts []scanner.Host) Snapshot {
	s := Snapshot{
		Format: formatVersion,
		Time:   t,
		Subnet: opts.Subnet,
		Ports:  PortScope{All: opts.AllPorts, Top: opts.TopPorts},
	}
	if s.Ports.All {
		s.Ports.Top = 0
	}
	for _, h := range hosts {
		d := Device{IP: h.IP, MAC: h.MAC, Vendor: h.Vendor, Hostname: h.Hostname, Model: h.Model, UPnPType: h.UPnPType}
		if h.Scanned && h.Err == nil {
			d.Ports = h.Ports
		}
		s.Devices = append(s.Devices, d)
	}
	return s
}

// Host restituisce il dispositivo nella forma usata dall'interfaccia.
func (d Device) Host() scanner.Host {
	return scanner.Host{IP: d.IP, MAC: d.MAC, Vendor: d.Vendor, Hostname: d.Hostname, Model: d.Model,
		UPnPType: d.UPnPType, Ports: d.Ports, Scanned: true}
}

// Key identifica un dispositivo da una scansione all'altra: il MAC, che non
// cambia, o l'IP se il MAC non è noto.
func Key(mac, ip string) string {
	if mac != "" {
		return "mac:" + strings.ToUpper(mac)
	}
	return "ip:" + ip
}

// Store è la cartella delle scansioni.
type Store struct{ dir string }

// DefaultDir è la cartella delle scansioni nei dati dell'utente
// (XDG_DATA_HOME, di solito ~/.local/share).
func DefaultDir() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "mononetscan", "scansioni")
}

// NewStore usa le scansioni in dir.
func NewStore(dir string) *Store { return &Store{dir: dir} }

// subnetDir è la cartella di una subnet: "192.168.1.0/24" → "192.168.1.0_24".
func (st *Store) subnetDir(subnet string) string {
	return filepath.Join(st.dir, strings.NewReplacer("/", "_", ":", "-").Replace(subnet))
}

// Save salva la scansione e toglie le più vecchie oltre MaxSnapshots.
func (st *Store) Save(s Snapshot) error {
	if st.dir == "" {
		return errors.New(tr("cartella dei dati non trovata"))
	}
	dir := st.subnetDir(s.Subnet)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	name := s.Time.UTC().Format("20060102-150405.000") + ".json"
	if err := fileutil.WriteAtomic(filepath.Join(dir, name), append(data, '\n'), 0o600); err != nil {
		return err
	}
	return st.prune(dir)
}

// prune tiene solo le MaxSnapshots scansioni più recenti della cartella.
func (st *Store) prune(dir string) error {
	names, err := snapshotFiles(dir)
	if err != nil {
		return err
	}
	for len(names) > MaxSnapshots {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

// snapshotFiles elenca i file delle scansioni, dal più vecchio: il nome è
// la data, quindi l'ordine alfabetico è quello cronologico.
func snapshotFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

// Load restituisce le scansioni salvate della subnet, dalla più recente.
// I file illeggibili o di un altro formato vengono saltati: un file rovinato
// non deve impedire di usare gli altri.
func (st *Store) Load(subnet string) ([]Snapshot, error) {
	if st.dir == "" {
		return nil, nil
	}
	dir := st.subnetDir(subnet)
	names, err := snapshotFiles(dir)
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var s Snapshot
		if json.Unmarshal(data, &s) != nil || s.Format != formatVersion {
			continue
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Snapshot) int { return b.Time.Compare(a.Time) })
	return out, nil
}

// Absent è un dispositivo visto in una scansione precedente ma non in
// quella attuale.
type Absent struct {
	Device   Device
	LastSeen time.Time
}

// Diff è il confronto della scansione attuale con quelle precedenti.
type Diff struct {
	// First è vero se non c'erano scansioni precedenti: niente è nuovo.
	First bool
	// New sono le chiavi (Key) dei dispositivi mai visti prima.
	New map[string]bool
	// Opened e Closed sono, per chiave, le porte aperte o chiuse rispetto
	// all'ultima scansione che conteneva il dispositivo e aveva analizzato
	// le stesse porte. Il numero è seguito dal protocollo: "22/tcp".
	Opened, Closed map[string][]string
	// Absent sono i dispositivi visti prima e non ora, dal visto più di
	// recente.
	Absent []Absent
}

// Changed dice se il dispositivo è nuovo o ha porte aperte o chiuse.
func (d Diff) Changed(key string) bool {
	return d.New[key] || len(d.Opened[key]) > 0 || len(d.Closed[key]) > 0
}

// Compare confronta la scansione attuale con le precedenti (dalla più
// recente, come le restituisce Load; quella attuale non deve esserci).
func Compare(cur Snapshot, previous []Snapshot) Diff {
	d := Diff{
		First:  len(previous) == 0,
		New:    map[string]bool{},
		Opened: map[string][]string{},
		Closed: map[string][]string{},
	}
	present := map[string]bool{}
	for _, dev := range cur.Devices {
		present[Key(dev.MAC, dev.IP)] = true
	}

	// Per ogni dispositivo già visto: l'ultima volta che c'era (per gli
	// assenti) e le sue porte nell'ultima scansione confrontabile.
	seen := map[string]bool{}
	lastPorts := map[string][]scanner.Port{}
	for _, s := range previous {
		comparable := s.Ports == cur.Ports
		for _, dev := range s.Devices {
			k := Key(dev.MAC, dev.IP)
			if !seen[k] {
				seen[k] = true
				if !present[k] {
					d.Absent = append(d.Absent, Absent{Device: dev, LastSeen: s.Time})
				}
			}
			if _, ok := lastPorts[k]; !ok && comparable {
				lastPorts[k] = dev.Ports
			}
		}
	}

	for _, dev := range cur.Devices {
		k := Key(dev.MAC, dev.IP)
		if !d.First && !seen[k] {
			d.New[k] = true
			continue
		}
		old, ok := lastPorts[k]
		if !ok {
			continue
		}
		if opened := portsMinus(dev.Ports, old); len(opened) > 0 {
			d.Opened[k] = opened
		}
		if closed := portsMinus(old, dev.Ports); len(closed) > 0 {
			d.Closed[k] = closed
		}
	}
	return d
}

// portsMinus restituisce le porte di a che non sono in b, come "22/tcp".
func portsMinus(a, b []scanner.Port) []string {
	in := map[string]bool{}
	for _, p := range b {
		in[PortName(p)] = true
	}
	var out []string
	for _, p := range slices.SortedFunc(slices.Values(a), func(x, y scanner.Port) int {
		return cmp.Or(cmp.Compare(x.Number, y.Number), strings.Compare(x.Proto, y.Proto))
	}) {
		if n := PortName(p); !in[n] {
			out = append(out, n)
		}
	}
	return out
}

// PortName scrive una porta come "22/tcp".
func PortName(p scanner.Port) string {
	return strconv.Itoa(p.Number) + "/" + cmp.Or(p.Proto, "tcp")
}

// Record confronta la scansione con le precedenti della stessa subnet e la
// salva. Il confronto viene prima del salvataggio, così la scansione non si
// confronta con se stessa. Un errore di lettura o di salvataggio non impedisce
// il confronto: viene restituito insieme al risultato.
func (st *Store) Record(snap Snapshot) (Diff, error) {
	previous, loadErr := st.Load(snap.Subnet)
	diff := Compare(snap, previous)
	if err := st.Save(snap); err != nil {
		return diff, err
	}
	return diff, loadErr
}

// Summary riassume il confronto per il messaggio di fine scansione:
// «nuovi: 1 · porte cambiate: 2 · assenti: 1», oppure «prima scansione di
// questa rete». È vuoto se non c'è nulla da dire. I conteggi riguardano i
// dispositivi di cur.
func (d Diff) Summary(cur Snapshot) string {
	nNew, nChanged := 0, 0
	for _, dev := range cur.Devices {
		k := Key(dev.MAC, dev.IP)
		switch {
		case d.New[k]:
			nNew++
		case d.Changed(k):
			nChanged++
		}
	}
	var parts []string
	if d.First {
		parts = append(parts, tr("prima scansione di questa rete"))
	}
	if nNew > 0 {
		parts = append(parts, trf("nuovi: %d", nNew))
	}
	if nChanged > 0 {
		parts = append(parts, trf("porte cambiate: %d", nChanged))
	}
	if len(d.Absent) > 0 {
		parts = append(parts, trf("assenti: %d", len(d.Absent)))
	}
	return strings.Join(parts, " · ")
}
