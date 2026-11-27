/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package scanner

// MAC e produttore senza privilegi di root. nmap li riporta solo quando
// gira come root, ma per scoprire gli host il kernel deve comunque
// risolverne l'indirizzo con ARP: dopo la scoperta la tabella ARP del
// sistema (/proc/net/arp, leggibile da tutti) contiene già i MAC dei
// dispositivi della rete locale. Il produttore si ricava dal prefisso del
// MAC con lo stesso file che usa nmap.

import (
	"bufio"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// randomMACVendor è il produttore mostrato per i MAC scelti dal sistema
// invece che dal costruttore: telefoni con il MAC privato attivo, ma anche
// schede virtuali (Docker, bridge). Il prefisso non indica nessun
// costruttore.
func randomMACVendor() string { return tr("MAC locale (casuale o virtuale)") }

// Flag di /proc/net/arp per una voce risolta (ATF_COM).
const arpComplete = 0x2

// FillMACs completa MAC e produttore degli host che non li hanno: dalla
// tabella ARP del sistema o, per il computer stesso, dalle sue interfacce.
func FillMACs(hosts []Host) {
	macs := localMACs()
	if f, err := os.Open("/proc/net/arp"); err == nil {
		for ip, mac := range parseARP(f) {
			macs[ip] = mac
		}
		f.Close()
	}
	for i := range hosts {
		h := &hosts[i]
		if h.MAC == "" {
			h.MAC = macs[h.IP]
		}
		if h.MAC != "" && h.Vendor == "" {
			h.Vendor = Vendor(h.MAC)
		}
	}
}

// parseARP legge il formato di /proc/net/arp e restituisce, per ogni IP
// risolto, il MAC in maiuscolo come lo scrive nmap.
func parseARP(r io.Reader) map[string]string {
	macs := map[string]string{}
	sc := bufio.NewScanner(r)
	sc.Scan() // intestazione
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 {
			continue
		}
		flags, err := strconv.ParseInt(f[2], 0, 0) // "0x2"
		if err != nil || flags&arpComplete == 0 {
			continue
		}
		mac := strings.ToUpper(f[3])
		if mac == "00:00:00:00:00:00" {
			continue
		}
		macs[f[0]] = mac
	}
	return macs
}

// localMACs restituisce il MAC di ogni indirizzo IPv4 del computer: il
// computer stesso non compare nella propria tabella ARP.
func localMACs() map[string]string {
	macs := map[string]string{}
	ifaces, err := net.Interfaces()
	if err != nil {
		return macs
	}
	for _, ifi := range ifaces {
		if len(ifi.HardwareAddr) != 6 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				macs[ipn.IP.String()] = strings.ToUpper(ifi.HardwareAddr.String())
			}
		}
	}
	return macs
}

// Vendor restituisce il produttore della scheda di rete dal prefisso del
// MAC, oppure "" se è sconosciuto.
func Vendor(mac string) string {
	hex := strings.ToUpper(strings.NewReplacer(":", "", "-", "", ".", "").Replace(mac))
	if len(hex) != 12 {
		return ""
	}
	prefixes := macPrefixes()
	// Prima i blocchi più piccoli (MA-S da 9 cifre, MA-M da 7), che
	// all'interno di un blocco da 6 indicano un altro costruttore.
	for _, n := range []int{9, 7, 6} {
		if v, ok := prefixes[hex[:n]]; ok {
			return v
		}
	}
	// Bit "amministrato localmente": MAC scelto dal sistema, non dal
	// costruttore. Viene dopo l'elenco di nmap, che conosce alcuni di
	// questi prefissi (52:54:00, le schede virtuali di QEMU).
	if strings.ContainsRune("2367ABEF", rune(hex[1])) {
		return randomMACVendor()
	}
	return ""
}

var (
	prefixesOnce sync.Once
	prefixes     map[string]string
)

// Cartelle in cui le distribuzioni installano i dati di nmap.
var nmapDataDirs = []string{"/usr/share/nmap", "/usr/local/share/nmap"}

// macPrefixes carica una volta sola nmap-mac-prefixes.
func macPrefixes() map[string]string {
	prefixesOnce.Do(func() {
		prefixes = map[string]string{}
		for _, dir := range nmapDataDirs {
			f, err := os.Open(filepath.Join(dir, "nmap-mac-prefixes"))
			if err != nil {
				continue
			}
			prefixes = parseMACPrefixes(f)
			f.Close()
			return
		}
	})
	return prefixes
}

// parseMACPrefixes legge righe "PREFISSO Produttore", ignorando i commenti.
func parseMACPrefixes(r io.Reader) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		prefix, vendor, ok := strings.Cut(line, " ")
		if ok {
			m[strings.ToUpper(prefix)] = strings.TrimSpace(vendor)
		}
	}
	return m
}
