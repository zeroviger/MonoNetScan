/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package scanner

import (
	"os"
	"strings"
)

// InstallHint restituisce il comando che installa i pacchetti sulla
// distribuzione in uso (letta da /etc/os-release), per i messaggi d'errore.
// I nomi dei pacchetti dati qui coincidono sulle distribuzioni gestite.
func InstallHint(pkgs ...string) string {
	data, _ := os.ReadFile("/etc/os-release")
	return installHint(string(data), pkgs)
}

func installHint(osRelease string, pkgs []string) string {
	list := strings.Join(pkgs, " ")
	family := distroFamily(osRelease)
	switch family {
	case "arch":
		return "sudo pacman -S " + list
	case "fedora":
		return "sudo dnf install " + list
	case "suse":
		return "sudo zypper install " + list
	case "debian":
		return "sudo apt install " + list
	}
	return trf("installa %s con il gestore di pacchetti del sistema", list)
}

// distroFamily riconosce la famiglia della distribuzione da ID e ID_LIKE:
// Omarchy e Manjaro sono "arch", Ubuntu e Mint sono "debian"…
func distroFamily(osRelease string) string {
	var ids []string
	for _, line := range strings.Split(osRelease, "\n") {
		key, val, ok := strings.Cut(line, "=")
		if ok && (key == "ID" || key == "ID_LIKE") {
			ids = append(ids, strings.Fields(strings.Trim(val, `"'`))...)
		}
	}
	for _, id := range ids {
		switch {
		case id == "arch":
			return "arch"
		case id == "debian" || id == "ubuntu":
			return "debian"
		case id == "fedora" || id == "rhel":
			return "fedora"
		case strings.Contains(id, "suse"):
			return "suse"
		}
	}
	return ""
}
