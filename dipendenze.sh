#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Copyright (C) 2026 Giuseppe Solla
#
# Installa le dipendenze di sistema per compilare e usare MonoNetScan, con il
# gestore di pacchetti della distribuzione (letta da /etc/os-release).
# Go non è incluso: va installato a parte (≥ la versione in go.mod).
set -euo pipefail

famiglia=""
if [[ -r /etc/os-release ]]; then
	# shellcheck disable=SC1091
	. /etc/os-release
	for id in ${ID:-} ${ID_LIKE:-}; do
		case "$id" in
			arch) famiglia=arch; break ;;
			debian|ubuntu) famiglia=debian; break ;;
			fedora|rhel) famiglia=fedora; break ;;
			*suse*) famiglia=suse; break ;;
		esac
	done
fi

case "$famiglia" in
	arch)   sudo pacman -S --needed nmap gtk4 gobject-introspection avahi pkgconf gcc ;;
	debian) sudo apt install -y nmap libgtk-4-dev libgirepository1.0-dev avahi-utils pkg-config gcc ;;
	fedora) sudo dnf install -y nmap gtk4-devel gobject-introspection-devel avahi-tools pkgconf gcc ;;
	suse)   sudo zypper install -y nmap gtk4-devel gobject-introspection-devel avahi-utils pkg-config gcc ;;
	*)
		echo "Distribuzione non riconosciuta (ID=${ID:-?})." >&2
		echo "Installa a mano: nmap, GTK 4 con i file di sviluppo, gobject-introspection, avahi, pkg-config e gcc." >&2
		exit 1
		;;
esac
