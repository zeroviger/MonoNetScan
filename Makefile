BIN    := mononetscan
APP_ID := it.solla.mononetscan
PREFIX ?= $(HOME)/.local

.PHONY: build run scan test deps clean install uninstall manuale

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

# Manuali utente e tecnico in PDF, con il generatore di MonoISO (docs/pdf, un modulo Go
# a parte che usa goldmark e Chromium). VERSIONE va in copertina e viene da
# main.go (const version); DATA_MANUALE cambia la data (es. "dicembre 2026").
VERSIONE ?= $(shell sed -n 's/^const version = "\(.*\)"$$/\1/p' main.go)
CHROMIUM ?= $(firstword $(foreach c,chromium chromium-browser google-chrome-stable google-chrome,$(shell command -v $(c))))

PDF_OPZIONI = -chromium "$(CHROMIUM)" -versione "$(VERSIONE)" $(if $(DATA_MANUALE),-data "$(DATA_MANUALE)")

manuale:
	@test -n "$(CHROMIUM)" || { echo "Per i manuali serve Chromium (sudo pacman -S chromium)."; exit 1; }
	cd docs/pdf && go run . $(PDF_OPZIONI) -md ../manuale-utente.md -pdf ../manuale-utente.pdf
	cd docs/pdf && go run . $(PDF_OPZIONI) -md ../manuale-tecnico.md -pdf ../manuale-tecnico.pdf \
		-sottotitolo "Manuale tecnico" \
		-descrizione 'Struttura del codice, scansione,\nnomi dei dispositivi e interfaccia'

clean:
	rm -f $(BIN)
