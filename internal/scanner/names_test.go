/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package scanner

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// nbstatResponse costruisce una risposta NBSTAT con i nomi dati.
func nbstatResponse(names []struct {
	name   string
	suffix byte
	group  bool
}) []byte {
	p := []byte{0x12, 0x34, 0x84, 0x00, 0, 0, 0, 1, 0, 0, 0, 0}
	p = append(p, nbstatRequest(0)[12:12+34]...) // stesso nome della domanda
	p = append(p, 0, 0x21, 0, 1, 0, 0, 0, 0)     // tipo, classe, TTL
	rdata := []byte{byte(len(names))}
	for _, n := range names {
		e := make([]byte, 18)
		copy(e, []byte(n.name+strings.Repeat(" ", 15-len(n.name))))
		e[15] = n.suffix
		if n.group {
			binary.BigEndian.PutUint16(e[16:], 0x8400)
		} else {
			binary.BigEndian.PutUint16(e[16:], 0x0400)
		}
		rdata = append(rdata, e...)
	}
	p = binary.BigEndian.AppendUint16(p, uint16(len(rdata)))
	return append(p, rdata...)
}

func TestNBSTAT(t *testing.T) {
	req := nbstatRequest(0xabcd)
	if len(req) != 50 || req[12] != 0x20 || string(req[13:15]) != "CK" || req[47] != 0x21 {
		t.Fatalf("richiesta NBSTAT errata: % x", req)
	}
	resp := nbstatResponse([]struct {
		name   string
		suffix byte
		group  bool
	}{
		{"WORKGROUP", 0x00, true},
		{"UFFICIO-PC", 0x20, false},
		{"UFFICIO-PC", 0x00, false},
	})
	if name, err := parseNBSTAT(resp); err != nil || name != "UFFICIO-PC" {
		t.Errorf("nome NetBIOS = %q, %v", name, err)
	}
	if _, err := parseNBSTAT(resp[:20]); err == nil {
		t.Error("risposta troncata accettata")
	}
}

func TestSSDPAndUPnP(t *testing.T) {
	resp := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nLocation: http://192.168.1.20:8080/desc.xml\r\nST: upnp:rootdevice\r\n\r\n"
	loc, st := parseSSDP([]byte(resp))
	if loc != "http://192.168.1.20:8080/desc.xml" || st != "upnp:rootdevice" {
		t.Errorf("SSDP letto male: %q %q", loc, st)
	}
	if !sameHost(loc, "192.168.1.20") || sameHost(loc, "192.168.1.21") || sameHost("file:///etc/passwd", "") {
		t.Error("controllo dell'host della descrizione errato")
	}

	desc := `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><device>
<deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>
<friendlyName>TV soggiorno</friendlyName>
<manufacturer>Samsung Electronics</manufacturer>
<modelName>UE55</modelName><modelNumber>AU7172</modelNumber>
</device></root>`
	info, ok := parseUPnPDescription([]byte(desc))
	want := UPnPInfo{Type: "MediaRenderer", FriendlyName: "TV soggiorno", Manufacturer: "Samsung Electronics", Model: "UE55 AU7172"}
	if !ok || info != want {
		t.Errorf("descrizione UPnP = %+v, attesa %+v", info, want)
	}

	var h Host
	applyUPnP(&h, info)
	if h.Hostname != "TV soggiorno" || h.Model != "Samsung Electronics UE55 AU7172" || h.UPnPType != "MediaRenderer" {
		t.Errorf("host dopo UPnP: %+v", h)
	}
	h = Host{Hostname: "tv.lan"}
	applyUPnP(&h, UPnPInfo{FriendlyName: "TV", Manufacturer: "HP", Model: "HP LaserJet"})
	if h.Hostname != "tv.lan" || h.Model != "HP LaserJet" {
		t.Errorf("il nome DNS va tenuto e il produttore non ripetuto: %+v", h)
	}
}

func TestPing(t *testing.T) {
	out := `PING 192.168.1.1 (192.168.1.1) 56(84) bytes of data.

--- 192.168.1.1 ping statistics ---
4 packets transmitted, 3 received, 25% packet loss, time 905ms
rtt min/avg/max/mdev = 0.512/1.234/2.001/0.400 ms
`
	r, err := parsePing(out)
	if err != nil || r != (PingResult{Sent: 4, Received: 3, AvgMs: 1.234}) {
		t.Errorf("ping = %+v, %v", r, err)
	}
	r, err = parsePing("4 packets transmitted, 0 received, 100% packet loss, time 3000ms\n")
	if err != nil || r != (PingResult{Sent: 4}) {
		t.Errorf("ping senza risposte = %+v, %v", r, err)
	}
	if _, err := parsePing("ping: unknown host"); err == nil {
		t.Error("output non riconosciuto accettato")
	}
}

func TestWakeOnLAN(t *testing.T) {
	p, err := magicPacket("00:11:32:aa:bb:cc")
	if err != nil || len(p) != 102 || !bytes.Equal(p[:6], bytes.Repeat([]byte{0xff}, 6)) ||
		!bytes.Equal(p[96:], []byte{0x00, 0x11, 0x32, 0xaa, 0xbb, 0xcc}) {
		t.Errorf("magic packet errato: % x, %v", p, err)
	}
	if _, err := magicPacket("zz"); err == nil {
		t.Error("MAC non valido accettato")
	}
	for subnet, want := range map[string]string{
		"192.168.1.0/24": "192.168.1.255",
		"10.0.0.0/8":     "10.255.255.255",
		"172.16.4.0/22":  "172.16.7.255",
	} {
		if got, ok := broadcastAddr(subnet); !ok || got != want {
			t.Errorf("broadcast di %s = %q, atteso %q", subnet, got, want)
		}
	}
	if _, ok := broadcastAddr("192.168.1.5/32"); ok {
		t.Error("un /32 non ha broadcast")
	}
}

// Un finto dispositivo UPnP su 127.0.0.1: risponde alla ricerca SSDP
// unicast e serve la sua descrizione via HTTP. Verifica tutto il percorso
// di DiscoverUPnP, compresa la richiesta inviata al singolo IP.
func TestDiscoverUPnPLocale(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<root><device><deviceType>urn:schemas-upnp-org:device:Printer:1</deviceType>`+
			`<friendlyName>Stampante ufficio</friendlyName><manufacturer>HP</manufacturer>`+
			`<modelName>LaserJet M110</modelName></device></root>`)
	}))
	defer srv.Close()

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1900})
	if err != nil {
		t.Skipf("porta 1900 non disponibile: %v", err)
	}
	defer conn.Close()
	go func() {
		buf := make([]byte, 1024)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if bytes.HasPrefix(buf[:n], []byte("M-SEARCH")) {
				_, _ = conn.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nST: upnp:rootdevice\r\nLOCATION: "+srv.URL+"/desc.xml\r\n\r\n"), from)
			}
		}
	}()

	// Il finto dispositivo risponde subito: non serve aspettare 3 secondi.
	defer func(d time.Duration) { ssdpWait = d }(ssdpWait)
	ssdpWait = 300 * time.Millisecond
	got := DiscoverUPnP(context.Background(), []string{"127.0.0.1"})
	want := UPnPInfo{Type: "Printer", FriendlyName: "Stampante ufficio", Manufacturer: "HP", Model: "LaserJet M110"}
	if got["127.0.0.1"] != want {
		t.Errorf("DiscoverUPnP = %+v, atteso %+v", got, want)
	}
}
