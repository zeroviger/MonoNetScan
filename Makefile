BIN    := mononetscan
APP_ID := it.solla.mononetscan
PREFIX ?= $(HOME)/.local

.PHONY: build run scan test deps clean install uninstall manuali

build:
	go build -o $(BIN) .

run: build
	./$(BIN)

# Scansione da terminale della rete rilevata, senza finestra.
scan: build
	./$(BIN) --scan

test:
	go test ./...

# Dipendenze di sistema per Arch/Omarchy, Debian/Ubuntu/Mint, Fedora e openSUSE.
deps:
	./dipendenze.sh

# Installa binario, voce nel menu delle app e icona (in ~/.local salvo PREFIX).
install: build
	install -Dm755 $(BIN) $(PREFIX)/bin/$(BIN)
	install -Dm644 $(APP_ID).desktop $(PREFIX)/share/applications/$(APP_ID).desktop
	install -Dm644 $(APP_ID).svg $(PREFIX)/share/icons/hicolor/scalable/apps/$(APP_ID).svg
	-update-desktop-database -q $(PREFIX)/share/applications 2>/dev/null
	-gtk-update-icon-cache -q -t $(PREFIX)/share/icons/hicolor 2>/dev/null

uninstall:
	rm -f $(PREFIX)/bin/$(BIN) \
		$(PREFIX)/share/applications/$(APP_ID).desktop \
		$(PREFIX)/share/icons/hicolor/scalable/apps/$(APP_ID).svg
	-update-desktop-database -q $(PREFIX)/share/applications 2>/dev/null

# Manuali utente e tecnico in PDF, in italiano (docs/it) e in inglese (docs/en), con il
# generatore dei manuali (docs/pdf, un modulo Go a parte con goldmark e Chromium, fuori da
# git). VERSIONE va in copertina e viene da main.go (const version); DATA_MANUALI cambia
# la data, in italiano (es. "dicembre 2026"): per i manuali inglesi viene tradotta.
VERSIONE ?= $(shell sed -n 's/^const version = "\(.*\)"$$/\1/p' main.go)
CHROMIUM ?= $(firstword $(foreach c,chromium chromium-browser google-chrome-stable google-chrome,$(shell command -v $(c))))
MESI := gennaio febbraio marzo aprile maggio giugno luglio agosto settembre ottobre novembre dicembre
DATA_MANUALI ?= $(word $(shell date +%-m),$(MESI)) $(shell date +%Y)
DATA_EN = $(shell echo '$(DATA_MANUALI)' | sed 's/gennaio/January/;s/febbraio/February/;s/marzo/March/;\
	s/aprile/April/;s/maggio/May/;s/giugno/June/;s/luglio/July/;s/agosto/August/;s/settembre/September/;\
	s/ottobre/October/;s/novembre/November/;s/dicembre/December/')

PDF_OPZIONI = -chromium "$(CHROMIUM)" -nome MonoNetScan -logo ../../$(APP_ID).svg -versione "$(VERSIONE)"

manuali:
	@test -d docs/pdf || { echo "Manca docs/pdf: copialo da ~/.claude/templates/manuale-software/pdf."; exit 1; }
	@test -n "$(CHROMIUM)" || { echo "Per i manuali serve Chromium (sudo pacman -S chromium)."; exit 1; }
	cd docs/pdf && go run . $(PDF_OPZIONI) -data "$(DATA_MANUALI)" -md ../it/manuale-utente.md \
		-descrizione "Chi c'è nella tua rete:\ndispositivi, nomi, porte aperte e servizi"
	cd docs/pdf && go run . $(PDF_OPZIONI) -data "$(DATA_MANUALI)" -md ../it/manuale-tecnico.md \
		-sottotitolo "Manuale tecnico" \
		-descrizione 'Struttura del codice, scansione,\nnomi dei dispositivi e interfaccia'
	cd docs/pdf && go run . $(PDF_OPZIONI) -data "$(DATA_EN)" -lingua en -md ../en/user-manual.md \
		-sottotitolo "User manual" \
		-descrizione "Who is on your network:\ndevices, names, open ports and services"
	cd docs/pdf && go run . $(PDF_OPZIONI) -data "$(DATA_EN)" -lingua en -md ../en/technical-manual.md \
		-sottotitolo "Technical manual" \
		-descrizione 'Code structure, scanning,\ndevice names and interface'

clean:
	rm -f $(BIN)
