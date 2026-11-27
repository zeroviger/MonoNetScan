/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package scanner

// Nomi NetBIOS: i PC Windows (e i NAS con Samba) rispondono a una
// richiesta "node status" sulla porta UDP 137 con l'elenco dei loro nomi,
// anche quando non hanno un nome nel DNS né in mDNS. Non servono
// privilegi né programmi esterni.

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"time"
)

// Tempo massimo di attesa della risposta NetBIOS.
const netbiosTimeout = 1500 * time.Millisecond

// NetBIOSName chiede il nome NetBIOS del dispositivo; "" se non risponde.
func NetBIOSName(ctx context.Context, ip string) string {
	addr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(ip, "137"))
	if err != nil {
		return ""
	}
	conn, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		return ""
	}
	defer conn.Close()

	deadline := time.Now().Add(netbiosTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	if _, err := conn.Write(nbstatRequest(uint16(time.Now().UnixNano()))); err != nil {
		return ""
	}
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil {
		return ""
	}
	name, _ := parseNBSTAT(buf[:n])
	return name
}

// nbstatRequest costruisce una richiesta NBSTAT per il nome jolly "*".
func nbstatRequest(id uint16) []byte {
	p := make([]byte, 0, 50)
	p = binary.BigEndian.AppendUint16(p, id)
	p = append(p, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0) // flag 0, una domanda
	// Nome "*" completato con zeri a 16 byte, in "first-level encoding":
	// ogni byte diventa due lettere 'A' + mezzo byte.
	name := make([]byte, 16)
	name[0] = '*'
	p = append(p, 0x20)
	for _, b := range name {
		p = append(p, 'A'+b>>4, 'A'+b&0x0f)
	}
	p = append(p, 0)
	p = append(p, 0, 0x21, 0, 1) // tipo NBSTAT, classe IN
	return p
}

var errNBSTAT = errors.New("risposta NBSTAT non valida")

// parseNBSTAT restituisce il nome del computer da una risposta NBSTAT: il
// primo nome unico (non di gruppo) con suffisso 0x00, cioè "workstation".
func parseNBSTAT(p []byte) (string, error) {
	if len(p) < 12 || binary.BigEndian.Uint16(p[6:8]) == 0 {
		return "", errNBSTAT
	}
	i := 12
	// Nome nella risposta: per esteso (lunghezza 0x20) o puntatore.
	switch {
	case i < len(p) && p[i]&0xc0 == 0xc0:
		i += 2
	default:
		for i < len(p) && p[i] != 0 {
			i += int(p[i]) + 1
		}
		i++
	}
	i += 10 // tipo, classe, TTL, lunghezza dei dati
	if i >= len(p) {
		return "", errNBSTAT
	}
	count := int(p[i])
	i++
	for k := 0; k < count && i+18 <= len(p); k, i = k+1, i+18 {
		suffix := p[i+15]
		group := binary.BigEndian.Uint16(p[i+16:i+18])&0x8000 != 0
		if suffix == 0x00 && !group {
			name := strings.TrimRight(string(p[i:i+15]), " \x00")
			if name != "" {
				return name, nil
			}
		}
	}
	return "", errNBSTAT
}
