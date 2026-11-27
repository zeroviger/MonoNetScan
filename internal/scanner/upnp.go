/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package scanner

// UPnP: televisori, router, stampanti, NAS e lettori multimediali si
// annunciano con SSDP. Una ricerca multicast restituisce l'indirizzo della
// loro descrizione XML, che contiene nome "amichevole", produttore e
// modello (per esempio "Samsung TV", "HP LaserJet").

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// UPnPInfo descrive un dispositivo come si presenta via UPnP.
type UPnPInfo struct {
	Type         string // tipo breve: "MediaRenderer", "InternetGatewayDevice"…
	FriendlyName string
	Manufacturer string
	Model        string
}

// Durata della ricerca SSDP (una variabile solo perché i test la
// accorciano) e limiti del download di ogni descrizione.
var ssdpWait = 3 * time.Second

const (
	upnpFetchMax = 2 * time.Second
	upnpMaxBytes = 256 << 10
)

// ssdpSearch è la richiesta M-SEARCH per host (multicast o un solo IP).
func ssdpSearch(host string) []byte {
	return []byte("M-SEARCH * HTTP/1.1\r\n" +
		"HOST: " + host + ":1900\r\n" +
		"MAN: \"ssdp:discover\"\r\n" +
		"MX: 2\r\n" +
		"ST: ssdp:all\r\n\r\n")
}

// DiscoverUPnP cerca i dispositivi UPnP della rete e ne legge la
// descrizione. Restituisce le informazioni per indirizzo IP; una mappa
// vuota se nessuno risponde.
//
// La ricerca va in multicast e anche, una per una, agli ips già trovati:
// un firewall come ufw scarta le risposte alla richiesta multicast (non sa
// collegarle a una richiesta uscita), ma lascia passare quelle a una
// richiesta inviata proprio a quel dispositivo.
func DiscoverUPnP(ctx context.Context, ips []string) map[string]UPnPInfo {
	locations := ssdpLocations(ctx, ips)
	result := map[string]UPnPInfo{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for ip, loc := range locations {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if info, ok := fetchUPnP(ctx, loc); ok {
				mu.Lock()
				result[ip] = info
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return result
}

// ssdpLocations invia la ricerca SSDP e raccoglie, per ogni IP che
// risponde, l'indirizzo della descrizione (preferendo quella del
// dispositivo principale).
func ssdpLocations(ctx context.Context, ips []string) map[string]string {
	locs := map[string]string{}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return locs
	}
	defer conn.Close()
	// Due invii: UDP può perdere un pacchetto. Gli errori di un singolo
	// invio (un indirizzo irraggiungibile) non fermano gli altri.
	for range 2 {
		_, _ = conn.WriteToUDP(ssdpSearch("239.255.255.250"), &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
		for _, ip := range ips {
			if a := net.ParseIP(ip).To4(); a != nil {
				_, _ = conn.WriteToUDP(ssdpSearch(ip), &net.UDPAddr{IP: a, Port: 1900})
			}
		}
	}
	_ = conn.SetReadDeadline(time.Now().Add(ssdpWait))
	stop := context.AfterFunc(ctx, func() { _ = conn.SetReadDeadline(time.Now()) })
	defer stop()

	root := map[string]bool{}
	buf := make([]byte, 2048)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return locs
		}
		ip := from.IP.String()
		loc, st := parseSSDP(buf[:n])
		if loc == "" || !sameHost(loc, ip) {
			continue
		}
		isRoot := st == "upnp:rootdevice"
		if _, ok := locs[ip]; !ok || (isRoot && !root[ip]) {
			locs[ip], root[ip] = loc, isRoot
		}
	}
}

// parseSSDP estrae LOCATION e ST da una risposta SSDP.
func parseSSDP(p []byte) (location, st string) {
	sc := bufio.NewScanner(bytes.NewReader(p))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(k)) {
		case "LOCATION":
			location = strings.TrimSpace(v)
		case "ST":
			st = strings.TrimSpace(v)
		}
	}
	return location, st
}

// sameHost accetta solo descrizioni ospitate dal dispositivo che ha
// risposto: un dispositivo non deve poterci far scaricare pagine da altri.
func sameHost(location, ip string) bool {
	u, err := url.Parse(location)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() == ip
}

type upnpDescription struct {
	Device struct {
		DeviceType   string `xml:"deviceType"`
		FriendlyName string `xml:"friendlyName"`
		Manufacturer string `xml:"manufacturer"`
		ModelName    string `xml:"modelName"`
		ModelNumber  string `xml:"modelNumber"`
	} `xml:"device"`
}

// fetchUPnP scarica e legge la descrizione XML di un dispositivo.
func fetchUPnP(ctx context.Context, location string) (UPnPInfo, bool) {
	c, cancel := context.WithTimeout(ctx, upnpFetchMax)
	defer cancel()
	req, err := http.NewRequestWithContext(c, http.MethodGet, location, nil)
	if err != nil {
		return UPnPInfo{}, false
	}
	client := &http.Client{
		// Nessun reindirizzamento: resteremmo sul dispositivo solo per caso.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return UPnPInfo{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UPnPInfo{}, false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, upnpMaxBytes))
	if err != nil {
		return UPnPInfo{}, false
	}
	return parseUPnPDescription(data)
}

// parseUPnPDescription legge nome, produttore, modello e tipo.
func parseUPnPDescription(data []byte) (UPnPInfo, bool) {
	var d upnpDescription
	if err := xml.Unmarshal(data, &d); err != nil {
		return UPnPInfo{}, false
	}
	dev := d.Device
	model := strings.TrimSpace(dev.ModelName)
	if n := strings.TrimSpace(dev.ModelNumber); n != "" && !strings.Contains(model, n) {
		model = strings.TrimSpace(model + " " + n)
	}
	info := UPnPInfo{
		Type:         upnpType(dev.DeviceType),
		FriendlyName: strings.TrimSpace(dev.FriendlyName),
		Manufacturer: strings.TrimSpace(dev.Manufacturer),
		Model:        model,
	}
	return info, info != UPnPInfo{}
}

// upnpType riduce "urn:schemas-upnp-org:device:MediaRenderer:1" a
// "MediaRenderer".
func upnpType(urn string) string {
	parts := strings.Split(strings.TrimSpace(urn), ":")
	if len(parts) == 5 && parts[0] == "urn" && parts[2] == "device" {
		return parts[3]
	}
	return ""
}
