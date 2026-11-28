# Scorciatoie per compila.sh, che fa tutto il lavoro (./compila.sh --aiuto).
# PREFIX=... cambia la cartella d'installazione, come PREFISSO per compila.sh.
BIN := mononetscan
export PREFISSO ?= $(or $(PREFIX),$(HOME)/.local)

.PHONY: build run scan test deps clean install uninstall manuali

build:
	./compila.sh

run: build
	./$(BIN)

# Scansione da terminale della rete rilevata, senza finestra.
scan: build
	./$(BIN) --scan

test:
	./compila.sh --test

# Dipendenze di sistema per Arch/Omarchy, Debian/Ubuntu/Mint, Fedora e openSUSE.
deps:
	./dipendenze.sh

install:
	./compila.sh --installa

uninstall:
	./compila.sh --disinstalla

# DATA_MANUALI="dicembre 2026" cambia la data in copertina.
manuali:
	./compila.sh --manuali

clean:
	rm -f $(BIN)
