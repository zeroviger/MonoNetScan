# MonoNetScan

[English](README.md) · **Italiano**

Elenca i dispositivi della rete locale con **nome, MAC e produttore, porte aperte e servizi attivi**.
Applicazione Go + GTK 4 con la stessa grafica di MonoISO: colori del **tema Omarchy attivo** (Tokyo Night se non
c'è), icone Lucide e dimensione del testo di [Strata](https://github.com/lgse/strata). Cambiando tema con Omarchy,
la finestra si aggiorna da sola, anche con i temi chiari. L'interfaccia è in italiano o in inglese, secondo la
lingua del sistema.

![La finestra di MonoNetScan](docs/it/immagini/principale.png)

Il [manuale utente](docs/it/manuale-utente.md) ([PDF](docs/it/manuale-utente.pdf)) spiega tutto nel dettaglio; il
[manuale tecnico](docs/it/manuale-tecnico.md) ([PDF](docs/it/manuale-tecnico.pdf)) descrive il codice per chi lo
modifica. La versione inglese dei manuali è in [`docs/en/`](docs/en/).

## Requisiti

- Go ≥ 1.25 (la versione indicata in `go.mod`)
- `nmap`, GTK 4.14 con i file di sviluppo, gobject-introspection (per gotk4), `pkg-config` e `gcc`;
  opzionale avahi per i nomi `.local`

```bash
./compila.sh --dipendenze   # pacchetti di sistema: Arch/Omarchy, Debian/Ubuntu/Mint, Fedora, openSUSE
./compila.sh                # compila; la prima compilazione di gotk4 richiede ~5 minuti
./compila.sh --installa     # binario, voce nel menu delle app e icona in ~/.local (PREFISSO=... per cambiare)
./compila.sh --test         # go vet e test, poi compila
./compila.sh --manuali      # rigenera i manuali in PDF
```

`./compila.sh --disinstalla` toglie quello che `--installa` ha copiato; le opzioni si combinano e `--aiuto` le
elenca. Chi preferisce `make` trova le stesse cose nel `Makefile` (`make`, `make install`, `make manuali`…).

## Uso

```bash
./mononetscan                      # apre la finestra (subnet rilevata in automatico)
./mononetscan --scan               # scansiona e stampa un riepilogo compatto nel terminale, senza finestra
./mononetscan --scan 10.0.0.0/24   # lo stesso, per una subnet precisa
./mononetscan --scan --gui         # apre la finestra e vi avvia la scansione
./mononetscan --version            # stampa la versione
```

`--scan` da solo non ha bisogno di un display, quindi funziona anche via SSH o in uno script. In un terminale il
riepilogo è in riquadri, con i segni «nuovo» e «cambiato» colorati (niente colori con `NO_COLOR`); rediretto in un
file o in una pipe è una tabella semplice. L'avanzamento va su stderr, Ctrl+C interrompe e lo storico si aggiorna
come dalla finestra.

Il programma ha una sola finestra: rilanciarlo la riporta in primo piano e, con `--scan --gui`, vi avvia la
scansione. A fine scansione, se la finestra non è in primo piano, arriva una notifica.

MAC e produttore compaiono senza `sudo`: vengono dalla tabella ARP del sistema, che la scoperta degli host riempie,
e dall'elenco dei produttori di nmap. I MAC scelti dal sistema invece che dal costruttore (telefoni con il MAC
privato, schede virtuali) sono indicati come «MAC locale». Lanciato come root, nmap scopre gli host con ARP e trova
anche quelli che non rispondono al ping.

| Tasto    | Azione                               |
|----------|--------------------------------------|
| Ctrl+R   | Avvia / interrompi scansione         |
| Esc      | Interrompi scansione, chiudi filtro  |
| Ctrl+F   | Filtra per IP, nome, porta, servizio |
| Ctrl+E   | Esporta report (`.csv` o `.txt`)     |
| Ctrl+B   | Mostra/nascondi sidebar              |

L'elenco si ordina per IP, nome o numero di porte con il menu sopra l'elenco. Le opzioni (subnet, numero di porte,
tutte le porte, versioni dei servizi, host in parallelo) sono nell'icona ⚙.

### Nomi dei dispositivi

Il nome di ogni dispositivo si cerca, in quest'ordine, con mDNS (avahi, nomi `.local`), DNS inverso e NetBIOS (PC
Windows e NAS con Samba). I dispositivi UPnP (TV, router, stampanti, NAS, lettori multimediali) dichiarano anche
nome, produttore e modello, che compaiono nei dettagli e aiutano a riconoscerne il tipo. La ricerca UPnP passa anche
con il firewall di Omarchy (ufw) attivo, perché la richiesta va a ogni dispositivo trovato.

### Storico delle scansioni

Ogni scansione completata viene salvata in `~/.local/share/mononetscan/scansioni/` (le ultime 50 per rete) e
confrontata con le precedenti della stessa rete: i dispositivi mai visti prima sono segnati «nuovo», quelli con porte
aperte o chiuse «cambiato», e quelli visti prima ma non ora compaiono con il filtro «Assenti», con la data in cui
c'erano l'ultima volta (e il Wake-on-LAN per accenderli). Il filtro «Novità» raccoglie nuovi e cambiati.

### Azioni sul dispositivo

I pulsanti nell'intestazione dei dettagli:

| Icona      | Azione                                                                                              |
|------------|-----------------------------------------------------------------------------------------------------|
| ⟳          | Riscansiona solo questo dispositivo, con le opzioni attuali                                         |
| 〜         | Ping: risposte e tempo medio nella barra di stato                                                   |
| terminale  | Apre `ssh` in un terminale (solo se la porta 22 è aperta); usa `xdg-terminal-exec`, poi `$TERMINAL` |
| accensione | Wake-on-LAN (solo se il MAC è noto)                                                                 |
| matita     | Dà un nome al dispositivo, legato al MAC: resta anche se l'IP cambia                                |
| copia      | Copia l'indirizzo IP                                                                                |

I nomi dati ai dispositivi sono in `~/.config/mononetscan/nomi.json`; compaiono nell'elenco, nella ricerca e nei
report esportati (colonne `nome` e `modello` in fondo al CSV).

## Sviluppo

- `it.solla.mononetscan.svg` e `.desktop` — icona dell'app (M e N, come MonoISO) e voce del menu; `main.go`
  incorpora l'icona, che nella barra del titolo prende il colore d'accento del tema.
- `internal/lang` — scelta della lingua (`LANGUAGE`, `LC_ALL`, `LC_MESSAGES`, `LANG`) e traduzioni inglesi. Le
  scritte sono in italiano nel codice e passano da `tr`/`trf`; `TestTranslations` controlla che ogni scritta abbia
  la traduzione, con gli stessi segnaposto, e che non ne restino di inutilizzate.
- `internal/scanner` — scoperta host, scansione porte (nmap `-oX`), nomi (mDNS, DNS, NetBIOS, UPnP), MAC dalla
  tabella ARP, ping, Wake-on-LAN, export CSV/testo. Non dipende da GTK ed è testato.
- `internal/cli` — scansione da terminale (`--scan`), senza GTK.
- `internal/history` — scansioni salvate e confronto (nuovi, assenti, porte aperte o chiuse). Non dipende da GTK ed è
  testato.
- `internal/aliases` — nomi dati dall'utente ai dispositivi, per MAC.
- `internal/fileutil` — scrittura sicura dei file (file temporaneo, poi rinomina), usata per le icone in cache, i
  nomi dei dispositivi e i report esportati.
- `internal/ui` — finestra GTK 4; `theme.go` legge `~/.local/state/omarchy/current/theme/colors.toml` e lo ricarica
  al cambio di tema, `style.css` usa solo colori con nome, `icons.go` ricolora le icone Lucide di `icons/`
  (licenza ISC in `icons/LICENSE`). `demo.go`, compilato solo con `-tags demo`, riempie la finestra con una rete
  inventata per le immagini dei manuali (con `LANGUAGE=en`, nomi inglesi).

I manuali sono in italiano (gli originali, in `docs/it/`) e in inglese (`docs/en/`) e si aggiornano insieme. I quattro
PDF si rigenerano con `./compila.sh --manuali` dopo ogni modifica ai file Markdown. Il generatore è quello di MonoISO, in
`docs/pdf` (un modulo Go a parte, con goldmark, fuori da git): converte il Markdown, aggiunge copertina, indice e
figure con didascalia e fa stampare il PDF a Chromium. La versione in copertina viene da `const version` in
`main.go`, da aggiornare a ogni rilascio insieme al `CHANGELOG.md`; `DATA_MANUALI=` cambia la data. I blocchi `<!-- solo-md -->…<!-- /solo-md -->` (l'indice scritto a mano) restano solo nel Markdown.

Usare solo su reti di cui si è proprietari o autorizzati ad analizzare.

## Licenza

Copyright (C) 2026 Giuseppe Solla.

Distribuito con licenza **[GNU GPL v3](https://www.gnu.org/licenses/gpl-3.0.html)** o, a tua scelta,
successiva (`GPL-3.0-or-later`). Il testo completo è nel file `LICENSE`.
