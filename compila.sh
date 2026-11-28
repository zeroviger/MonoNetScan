#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Copyright (C) 2026 Giuseppe Solla
#
# Compila mononetscan e, se richiesto, esegue i test e lo installa per
# l'utente corrente (~/.local).
#
#   ./compila.sh              compila ./mononetscan
#   ./compila.sh --dipendenze installa prima i pacchetti di sistema (dipendenze.sh)
#   ./compila.sh --test       esegue vet e test, poi compila
#   ./compila.sh --installa   compila e installa binario, .desktop e icona
#   ./compila.sh --disinstalla
#   ./compila.sh --manuali    rigenera i manuali in PDF da docs/it/*.md e docs/en/*.md
#
# Le opzioni si possono combinare: ./compila.sh --dipendenze --test --installa
# PREFISSO=/usr/local cambia la cartella d'installazione (predefinita ~/.local).
# DATA_MANUALI="dicembre 2026" e VERSIONE=1.2.0 cambiano data e versione in copertina.

set -euo pipefail

cd "$(dirname "$(readlink -f "$0")")"

APP_ID=it.solla.mononetscan
BINARIO=mononetscan
PREFISSO="${PREFISSO:-$HOME/.local}"

dipendenze=0
test_=0
manuali=0
compila=1
installa=0
disinstalla=0
for arg in "$@"; do
	case "$arg" in
	--dipendenze | --deps | -d) dipendenze=1 ;;
	--test | -t) test_=1 ;;
	--installa | --install | -i) installa=1 ;;
	--manuali | --manuals | -m) manuali=1 ;;
	--disinstalla | --uninstall) disinstalla=1 ;;
	-h | --help | --aiuto)
		sed -n '5,17p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	*)
		echo "compila.sh: opzione sconosciuta: $arg (vedi --aiuto)" >&2
		exit 2
		;;
	esac
done
# Solo --manuali: niente compilazione (e niente GTK o gcc da controllare).
if ((manuali && !test_ && !installa && !dipendenze)); then compila=0; fi

aggiorna_cache() {
	command -v update-desktop-database >/dev/null &&
		update-desktop-database -q "$PREFISSO/share/applications" || true
	command -v gtk-update-icon-cache >/dev/null &&
		gtk-update-icon-cache -q -t "$PREFISSO/share/icons/hicolor" 2>/dev/null || true
}

fallito() {
	echo "$1" >&2
	exit 1
}

if ((disinstalla)); then
	rm -fv "$PREFISSO/bin/$BINARIO" \
		"$PREFISSO/share/applications/$APP_ID.desktop" \
		"$PREFISSO/share/icons/hicolor/scalable/apps/$APP_ID.svg"
	aggiorna_cache
	echo "MonoNetScan disinstallato."
	exit 0
fi

if ((dipendenze)); then
	echo "→ Pacchetti di sistema…"
	./dipendenze.sh || fallito "Installazione dei pacchetti non riuscita."
fi

# Requisiti: Go sempre; per compilare anche un compilatore C (gotk4 usa cgo)
# e GTK 4.
go_minimo=$(sed -n 's/^go \([0-9.]*\)$/\1/p' go.mod)
command -v go >/dev/null || fallito "Go non trovato: installalo (Go ≥ $go_minimo)."
if ((compila)); then
	command -v cc >/dev/null || command -v gcc >/dev/null ||
		fallito "Compilatore C non trovato: installa gcc (serve a cgo) o usa --dipendenze."
	if command -v pkg-config >/dev/null && ! pkg-config --atleast-version=4.10 gtk4; then
		fallito "GTK 4.10 o successivo non trovato: installalo con --dipendenze."
	fi
fi

# Gli avvisi "conflicting types for built-in function 'free'" vengono da
# gotk4 e sono innocui: li nascondiamo, il resto dell'uscita resta.
filtra() {
	grep -v -E "conflicting types for built-in function|cgo-generated-wrappers|^# github.com/diamondburned|note: .free. is declared|^ +\||^ +[0-9]+ \|" || true
}

if ((test_)); then
	echo "→ Test…"
	# pipefail fa arrivare qui l'errore di go anche attraverso filtra.
	{ go vet ./... 2>&1 | filtra && go vet -tags demo ./internal/ui 2>&1 | filtra &&
		go test ./... 2>&1 | filtra; } || fallito "Test falliti."
fi

if ((compila)); then
	[[ -e "$BINARIO" ]] ||
		echo "La prima compilazione richiede alcuni minuti (binding GTK di gotk4); le successive pochi secondi."
	echo "→ Compilazione…"
	CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o "$BINARIO" . 2>&1 | filtra ||
		fallito "Compilazione fallita."
	echo "Creato ./$BINARIO ($(du -h "$BINARIO" | cut -f1))"
fi

# Manuali: docs/pdf (modulo Go a parte, fuori da git) converte il Markdown e
# fa stampare il PDF a Chromium, senza interfaccia e con un profilo temporaneo.
if ((manuali)); then
	[[ -d docs/pdf ]] || fallito "Manca docs/pdf: copialo da ~/.claude/templates/manuale-software/pdf."
	chromium=""
	for c in chromium chromium-browser google-chrome-stable google-chrome; do
		command -v "$c" >/dev/null && { chromium=$c; break; }
	done
	[[ -n $chromium ]] || fallito "Per i manuali serve Chromium (sudo pacman -S chromium)."
	versione=${VERSIONE:-$(sed -n 's/^const version = "\(.*\)"$/\1/p' main.go)}
	mesi=(gennaio febbraio marzo aprile maggio giugno luglio agosto settembre ottobre novembre dicembre)
	months=(January February March April May June July August September October November December)
	if [[ -z ${DATA_MANUALI:-} ]]; then
		DATA_MANUALI="${mesi[$(($(date +%-m) - 1))]} $(date +%Y)"
	fi
	# La stessa data in inglese, per i manuali in docs/en.
	data_en=$DATA_MANUALI
	for i in "${!mesi[@]}"; do data_en=${data_en/${mesi[$i]}/${months[$i]}}; done
	echo "→ Manuali (versione $versione, $DATA_MANUALI)…"
	(
		cd docs/pdf
		comuni=(-chromium "$chromium" -nome MonoNetScan -logo "../../$APP_ID.svg" -versione "$versione")
		go run . "${comuni[@]}" -data "$DATA_MANUALI" -md ../it/manuale-utente.md \
			-descrizione "Chi c'è nella tua rete:\ndispositivi, nomi, porte aperte e servizi" &&
			go run . "${comuni[@]}" -data "$DATA_MANUALI" -md ../it/manuale-tecnico.md \
				-sottotitolo "Manuale tecnico" \
				-descrizione 'Struttura del codice, scansione,\nnomi dei dispositivi e interfaccia' &&
			go run . "${comuni[@]}" -data "$data_en" -lingua en -md ../en/user-manual.md \
				-sottotitolo "User manual" \
				-descrizione 'Who is on your network:\ndevices, names, open ports and services' &&
			go run . "${comuni[@]}" -data "$data_en" -lingua en -md ../en/technical-manual.md \
				-sottotitolo "Technical manual" \
				-descrizione 'Code structure, scanning,\ndevice names and interface'
	) | sed 's#\.\./#docs/#' || fallito "Generazione dei manuali fallita."
fi

if ((installa)); then
	echo "→ Installazione in $PREFISSO…"
	install -Dm755 "$BINARIO" "$PREFISSO/bin/$BINARIO"
	install -Dm644 "$APP_ID.desktop" "$PREFISSO/share/applications/$APP_ID.desktop"
	install -Dm644 "$APP_ID.svg" "$PREFISSO/share/icons/hicolor/scalable/apps/$APP_ID.svg"
	aggiorna_cache
	echo "Installato: $PREFISSO/bin/$BINARIO"
	case ":$PATH:" in
	*":$PREFISSO/bin:"*) ;;
	*) echo "Attenzione: $PREFISSO/bin non è nel PATH." ;;
	esac
	# Senza nmap il programma si apre ma non scansiona; senza avahi mancano
	# solo i nomi .local.
	command -v nmap >/dev/null ||
		echo "Attenzione: nmap non è installato; installalo con ./compila.sh --dipendenze."
	command -v avahi-resolve >/dev/null ||
		echo "Nota: avahi non è installato; i nomi .local dei dispositivi non compariranno."
fi
