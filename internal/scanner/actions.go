/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package scanner

// Azioni su un singolo dispositivo: ping e Wake-on-LAN.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// PingResult riassume un ping.
type PingResult struct {
	Sent, Received int
	AvgMs          float64 // tempo medio di risposta; 0 se nessuna risposta
}

// Numero di pacchetti inviati da Ping.
const pingCount = 4

// Ping invia pingCount richieste con il comando ping del sistema, che
// funziona senza privilegi (socket ICMP non privilegiati o setuid).
func Ping(ctx context.Context, ip string) (PingResult, error) {
	if _, err := netip.ParseAddr(ip); err != nil {
		return PingResult{}, fmt.Errorf(tr("indirizzo non valido: %q"), ip)
	}
	cmd := command(ctx, "ping", "-n", "-c", strconv.Itoa(pingCount), "-i", "0.3", "-W", "1", ip)
	// Output in inglese, l'unico che parsePing sa leggere.
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return PingResult{}, ctx.Err()
	}
	res, perr := parsePing(string(out))
	if perr != nil {
		if err != nil {
			return PingResult{}, fmt.Errorf("ping: %w", err)
		}
		return PingResult{}, perr
	}
	// ping esce con 1 se nessuno risponde: non è un errore da mostrare.
	return res, nil
}

var (
	rePingCount = regexp.MustCompile(`(\d+) packets transmitted, (\d+) (?:packets )?received`)
	rePingAvg   = regexp.MustCompile(`= [\d.]+/([\d.]+)/`)
)

// parsePing legge il riepilogo del comando ping di iputils o busybox.
func parsePing(out string) (PingResult, error) {
	m := rePingCount.FindStringSubmatch(out)
	if m == nil {
		return PingResult{}, errors.New(tr("risposta di ping non riconosciuta"))
	}
	var r PingResult
	r.Sent, _ = strconv.Atoi(m[1])
	r.Received, _ = strconv.Atoi(m[2])
	if a := rePingAvg.FindStringSubmatch(out); a != nil && r.Received > 0 {
		r.AvgMs, _ = strconv.ParseFloat(a[1], 64)
	}
	return r, nil
}

// WakeOnLAN invia il "magic packet" che accende un dispositivo spento con
// il Wake-on-LAN attivo. subnet (es. 192.168.1.0/24) dà l'indirizzo di
// broadcast della rete; il pacchetto va anche a 255.255.255.255.
func WakeOnLAN(mac, subnet string) error {
	packet, err := magicPacket(mac)
	if err != nil {
		return err
	}
	targets := []string{"255.255.255.255"}
	if b, ok := broadcastAddr(subnet); ok {
		targets = append(targets, b)
	}
	var sent bool
	var lastErr error
	for _, t := range targets {
		conn, err := net.Dial("udp4", net.JoinHostPort(t, "9"))
		if err != nil {
			lastErr = err
			continue
		}
		if _, err := conn.Write(packet); err != nil {
			lastErr = err
		} else {
			sent = true
		}
		conn.Close()
	}
	if !sent {
		return fmt.Errorf(tr("invio non riuscito: %w"), lastErr)
	}
	return nil
}

// magicPacket: 6 byte 0xFF seguiti da 16 ripetizioni del MAC.
func magicPacket(mac string) ([]byte, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(mac))
	if err != nil || len(hw) != 6 {
		return nil, fmt.Errorf(tr("MAC non valido: %q"), mac)
	}
	p := make([]byte, 0, 102)
	for range 6 {
		p = append(p, 0xff)
	}
	for range 16 {
		p = append(p, hw...)
	}
	return p, nil
}

// broadcastAddr restituisce l'ultimo indirizzo di una subnet IPv4.
func broadcastAddr(subnet string) (string, bool) {
	pfx, err := netip.ParsePrefix(strings.TrimSpace(subnet))
	if err != nil || !pfx.Addr().Is4() || pfx.Bits() >= 31 {
		return "", false
	}
	a := pfx.Masked().Addr().As4()
	host := uint32(1)<<(32-pfx.Bits()) - 1
	v := uint32(a[0])<<24 | uint32(a[1])<<16 | uint32(a[2])<<8 | uint32(a[3])
	v |= host
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}).String(), true
}
