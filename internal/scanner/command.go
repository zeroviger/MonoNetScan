/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package scanner

import (
	"context"
	"os/exec"
	"syscall"
)

// command prepara un programma esterno (nmap, ping, avahi-resolve) in modo
// che non possa disturbare il terminale da cui è stato lanciato MonoNetScan:
//
//   - Setsid lo avvia in una sessione nuova, senza terminale di controllo.
//     nmap altrimenti apre /dev/tty e lo mette senza eco per leggere i tasti
//     durante la scansione; con più nmap in parallelo, o con uno fermato a
//     forza, il terminale restava in quello stato e sembrava bloccato.
//   - Pdeathsig lo ferma se MonoNetScan termina in qualunque modo, anche
//     senza passare dall'annullamento del context: niente nmap orfani che
//     continuano a girare dopo la chiusura della finestra.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Pdeathsig: syscall.SIGKILL}
	return cmd
}
