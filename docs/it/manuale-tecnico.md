# MonoNetScan — Manuale tecnico

<!-- solo-md -->
Questo manuale descrive come è fatto MonoNetScan dentro: la struttura del codice, la scansione, i nomi dei
dispositivi, l'interfaccia, le regole da seguire per modificarlo. È rivolto a chi sviluppa o verifica il programma;
per l'uso vedi il [manuale utente](manuale-utente.md).

Descrive la versione 1.1.0: circa 5.700 righe di Go, test compresi, e 22 test.

È disponibile anche in PDF: [`manuale-tecnico.pdf`](manuale-tecnico.pdf). La versione inglese è in
[`../en/technical-manual.md`](../en/technical-manual.md).

## Indice

1. [Principi](#principi)
2. [Struttura del codice](#struttura-del-codice)
3. [Compilazione e test](#compilazione-e-test)
4. [La scansione](#la-scansione)
5. [Nomi, MAC e tipo dei dispositivi](#nomi-mac-e-tipo-dei-dispositivi)
6. [Lo storico delle scansioni](#lo-storico-delle-scansioni)
7. [Azioni sul dispositivo](#azioni-sul-dispositivo)
8. [Interfaccia grafica](#interfaccia-grafica)
9. [Avvio, istanza unica e log](#avvio-istanza-unica-e-log)
10. [Lingua e traduzioni](#lingua-e-traduzioni)
11. [Convenzioni](#convenzioni)
12. [Limiti noti](#limiti-noti)
<!-- /solo-md -->

## Principi

Alcune scelte attraversano tutto il codice e spiegano molte delle sue parti.

- **nmap fa la scansione, il resto è Go.** La scoperta degli host e l'analisi delle porte usano `nmap` con l'uscita
  XML (`-oX -`), che il programma legge da sé. Nomi NetBIOS, ricerca UPnP, tabella ARP, ping (tramite il comando
  `ping`) e Wake-on-LAN sono scritti in Go, senza librerie esterne.
- **Niente root.** Tutto funziona da utente normale: MAC e produttore vengono dalla tabella ARP del sistema, le
  richieste NetBIOS e UPnP sono normali pacchetti UDP. Con root cambia solo il modo in cui nmap scopre gli host.
- **Il thread di GTK non si blocca mai.** Ogni scansione, riscansione e ping gira in una goroutine; i risultati
  tornano alla finestra con `glib.IdleAdd`, e una scansione nuova scarta quelli della precedente.
- **Mai un file a metà.** Icone in cache, nomi dei dispositivi e report esportati si scrivono in un file
  temporaneo, rinominato solo alla fine (`fileutil.WriteAtomic`).
- **La grafica segue il desktop.** Colori dal tema Omarchy attivo, dimensione del testo da Strata, icone Lucide
  ricolorate: tutto si aggiorna da solo quando l'utente cambia tema. Lo stile è quello di MonoISO.

## Struttura del codice

Il programma segue lo schema che la documentazione di Go consiglia per un comando con pacchetti di supporto:
`main.go` nella radice e i pacchetti in `internal/`, che nessun altro modulo può importare.

| Percorso | Contenuto |
| --- | --- |
| `main.go` | Opzioni della riga di comando, versione (`const version`), istanza unica, icona dell'app incorporata |
| `internal/ui` | Finestra GTK 4: elenco, dettagli, azioni, finestre di dialogo, tema, icone, log |
| `internal/scanner` | nmap, nomi (mDNS, DNS, NetBIOS, UPnP), MAC e produttore, ping, Wake-on-LAN, export |
| `internal/cli` | Scansione da terminale (`--scan`): riepilogo compatto su stdout, avanzamento su stderr |
| `internal/history` | Scansioni salvate e confronto: dispositivi nuovi, assenti, porte aperte o chiuse |
| `internal/aliases` | Nomi dati dall'utente ai dispositivi, per MAC |
| `internal/lang` | Lingua del sistema, traduzioni inglesi, numeri decimali |
| `internal/fileutil` | Scrittura sicura dei file |
| `compila.sh`, `dipendenze.sh` | Compilazione, test, installazione, manuali; pacchetti di sistema per distribuzione. Il `Makefile` rimanda a `compila.sh` |
| `docs/` | Manuali in italiano (`docs/it`) e in inglese (`docs/en`) con le loro immagini; generatore dei PDF (`docs/pdf`, modulo separato, fuori da git) |

![Livelli dei pacchetti](immagini/pacchetti.svg "Le dipendenze vanno in una sola direzione: ogni pacchetto usa solo quelli più in basso, e solo ui usa GTK.")

## Compilazione e test

### Comandi

```bash
./compila.sh                 # compila ./mononetscan
./compila.sh --dipendenze    # prima installa i pacchetti di sistema
./compila.sh --test          # go vet (anche della demo) e go test, poi compila
./compila.sh --installa      # programma, .desktop e icona in ~/.local (PREFISSO=…)
./compila.sh --disinstalla
./compila.sh --manuali       # solo i quattro manuali in PDF
LANG=C LANGUAGE= go test ./...   # test con il sistema in inglese
```

Le opzioni si combinano (`--dipendenze --test --installa`); il `Makefile` chiama `compila.sh`.

`dipendenze.sh` riconosce la distribuzione da `/etc/os-release` (`ID` e `ID_LIKE`) e installa nmap, GTK 4 con i
file di sviluppo, gobject-introspection, avahi, pkg-config e gcc con `pacman`, `apt`, `dnf` o `zypper`. Servono
Go 1.25 o successivo e GTK 4.10 o successivo (per `UriLauncher`).

La prima compilazione dura alcuni minuti perché i binding GTK (gotk4) sono grandi. Solo `ui` li richiede: gli altri
pacchetti si compilano e si testano in pochi secondi, anche senza GTK installato. Gli avvisi `conflicting types for
built-in function 'free'` vengono da gotk4 e sono innocui.

### I test

| Pacchetto | Che cosa verificano |
| --- | --- |
| `scanner` | Lettura dell'XML di nmap e ordinamento per IP; export CSV e testo; tabella ARP; produttore dal MAC (blocchi da 9, 7 e 6 cifre, MAC locali); comando d'installazione per distribuzione; richiesta e risposta NetBIOS; risposta SSDP e descrizione UPnP; un finto dispositivo UPnP su `127.0.0.1` per tutto il percorso di `DiscoverUPnP`; riepilogo di `ping`; pacchetto Wake-on-LAN e indirizzo di broadcast |
| `ui` | Ordinamento dell'elenco per IP, nome e porte; colore del logo ricolorabile |
| `cli` | Tabella del riepilogo (nomi, porte, segni, totale, assenti); avanzamento solo in un terminale |
| `lang` | Ogni scritta ha la traduzione inglese, nessuna traduzione è inutilizzata; ordine delle variabili di lingua; virgola decimale; data e ora |
| `history` | Salvataggio, rilettura dalla più recente, limite di 50 scansioni, file rovinati o di un altro formato saltati; confronto: dispositivi nuovi (anche con IP cambiato), assenti con la data, porte aperte e chiuse, nessun confronto delle porte tra analisi diverse, prima scansione |
| `aliases` | Salvataggio e rilettura dei nomi, nome tolto, file rovinato |
| `fileutil` | Scrittura e sovrascrittura, permessi, nessun file temporaneo rimasto |

Nessun test usa la rete vera; quelli di `scanner` fissano l'italiano in `TestMain`.

## La scansione

![Fasi della scansione](immagini/scansione.svg "Le fasi di scanner.Run. La ricerca UPnP corre in parallelo e ogni host la aspetta solo alla fine della propria analisi.")

`scanner.Run` riceve le opzioni (`Options`: subnet, porte più comuni o tutte, versioni dei servizi, host in
parallelo) e due funzioni, `OnDiscovered` e `OnHost`, chiamate da altre goroutine: chi le riceve deve tornare al
thread di GTK con `glib.IdleAdd`.

1. **Scoperta.** `Discover` lancia `nmap -sn` sulla subnet e ordina gli host per IP (`CompareIP`, che confronta gli
   indirizzi come numeri). La subnet viene controllata prima: un prefisso o un indirizzo valido.
2. **MAC.** `FillMACs` legge `/proc/net/arp` e i MAC delle schede del computer (che nella propria tabella ARP non
   compare) e ne ricava il produttore. Poi `OnDiscovered` mostra l'elenco.
3. **UPnP**, in parallelo: `DiscoverUPnP` parte con l'elenco degli IP trovati e dura circa 3 secondi.
4. **Per ogni host**, al massimo `Parallel` alla volta, `scanHost` cerca il nome, lancia
   `nmap -Pn -T4 --open --top-ports N` (o `-p-`, più `-sV --version-light` se richiesto) e solo alla fine aspetta
   la ricerca UPnP (`sync.OnceValue`) e ne applica i risultati. `OnHost` aggiorna la riga.

L'annullamento passa dal `context`: `exec.CommandContext` ferma nmap, le attese UDP vengono interrotte con
`context.AfterFunc`, e chiudere la finestra annulla tutto. I programmi esterni partono da `command`: una sessione
nuova senza terminale (`Setsid`) e `Pdeathsig`, che li ferma se MonoNetScan termina in qualunque modo. Con
`--noninteractive`, in più, nmap non apre `/dev/tty`: prima, lanciando il programma da terminale, gli nmap rimasti
lo lasciavano senza eco. `ScanHost` fa le stesse cose per un solo dispositivo (la riscansione dai dettagli) e conserva
il nome dato dall'utente.

## Nomi, MAC e tipo dei dispositivi

### Nomi

`ResolveName` prova, in ordine, tre fonti, ognuna con un tempo massimo:

| Fonte | Come | Tempo |
| --- | --- | --- |
| mDNS | `avahi-resolve -a`, cercato nel PATH una sola volta | 3 s |
| DNS inverso | `net.DefaultResolver.LookupAddr` | 2 s |
| NetBIOS | richiesta NBSTAT su UDP 137 (`netbios.go`), primo nome unico con suffisso 0x00 | 1,5 s |

UPnP viene dopo: il nome «amichevole» del dispositivo (per esempio «TV soggiorno») vale solo se le altre fonti non
ne hanno trovato uno. Produttore e modello UPnP finiscono in `Host.Model`, il tipo (`MediaRenderer`,
`InternetGatewayDevice`…) in `Host.UPnPType`.

### Ricerca UPnP

`ssdpLocations` invia `M-SEARCH` all'indirizzo multicast `239.255.255.250:1900` e anche a ogni IP trovato. Il
secondo invio serve con un firewall come ufw, attivo su Omarchy: le risposte a una richiesta multicast non
corrispondono a nessuna connessione uscita e vengono scartate, quelle a una richiesta inviata proprio a quel
dispositivo passano. Di ogni risposta si tiene `LOCATION`, preferendo quella del dispositivo principale
(`upnp:rootdevice`).

La descrizione si scarica solo se l'indirizzo è sullo stesso IP che ha risposto (`sameHost`), senza seguire
reindirizzamenti, con un limite di 2 secondi e 256 KB: un dispositivo non può far scaricare pagine da altri.

### MAC e produttore

Il produttore viene da `nmap-mac-prefixes` (in `/usr/share/nmap` o `/usr/local/share/nmap`), letto una volta sola.
Si provano prima i blocchi più piccoli (9 e 7 cifre), poi quelli da 6. Un MAC con il bit «amministrato
localmente», se nmap non lo conosce, è indicato come «MAC locale (casuale o virtuale)»: telefoni con il MAC privato,
Docker, bridge.

### Tipo

`deviceKind` (in `ui`) stima il tipo: prima il tipo dichiarato via UPnP, poi le porte aperte (53 con 80/443 è un
router, 631/9100 una stampante, 3389/135 un PC Windows, 445 con 22 un NAS…). `kindLabel` e `deviceIcon` ne danno il
nome e l'icona.

## Lo storico delle scansioni

A fine scansione (solo se completata) `recordScan` (`ui/history.go`) crea una `history.Snapshot`, legge le
precedenti della stessa subnet, le confronta con `history.Compare` e salva la nuova. Il confronto si fa prima del
salvataggio, così la scansione attuale non si confronta con se stessa.

- **File.** Uno per scansione, in `$XDG_DATA_HOME/mononetscan/scansioni/<subnet>/` (di solito
  `~/.local/share/…`), con la data UTC nel nome: l'ordine alfabetico è quello cronologico. `Save` scrive con
  `fileutil.WriteAtomic` e tiene le ultime `MaxSnapshots` (50). Il campo `formato` permette di cambiare struttura in
  futuro: `Load` salta i file illeggibili o di un formato sconosciuto invece di fallire.
- **Identità.** Un dispositivo è riconosciuto dal MAC, o dall'IP se il MAC manca (`history.Key`): un computer che
  cambia IP resta lo stesso.
- **Nuovi** sono i dispositivi mai visti in nessuna scansione salvata. Se non ce ne sono (`Diff.First`), niente è
  nuovo.
- **Porte.** Si confrontano con l'ultima scansione che conteneva il dispositivo *e* aveva analizzato le stesse porte
  (`PortScope`: tutte, o lo stesso numero di più comuni). Le porte di un host la cui analisi è fallita non vengono
  salvate, per non farle risultare chiuse.
- **Assenti** sono i dispositivi visti prima e non ora, con la data dell'ultima scansione in cui c'erano.

Nella finestra ogni host ha un `mark` (nuovo, assente, porte aperte e chiuse), in `w.marks`, allineato a `w.hosts`.
Gli assenti vengono aggiunti in fondo a `w.hosts` da `addAbsentRows`; `presentHosts` restituisce gli altri, ed è ciò
che usano export, totale delle porte e riepilogo. Il filtro `absent` di `filter` fa sì che gli assenti stiano solo
nel filtro «Assenti» (`matches`). La demo (`-tags demo`) spegne lo storico e ne inventa uno, per non leggere né
scrivere scansioni vere.

## Azioni sul dispositivo

I pulsanti nell'intestazione dei dettagli li crea `appendHostActions` (`actions.go`).

| Azione | Come |
| --- | --- |
| Apri nel browser | `gtk.UriLauncher`, che passa dal portale del desktop; l'indirizzo viene dalla prima porta web |
| Riscansiona | `scanner.ScanHost` in una goroutine, con un `context` annullato se parte una scansione completa (`rescans`) |
| Ping | comando `ping -n -c 4 -i 0.3 -W 1` con `LC_ALL=C`; `parsePing` legge il riepilogo |
| SSH | `xdg-terminal-exec ssh IP`, poi `$TERMINAL -e`, poi i terminali più diffusi; `cmd.Wait` in una goroutine evita i processi zombie |
| Wake-on-LAN | 6 byte `0xFF` e 16 volte il MAC, su UDP 9, a `255.255.255.255` e al broadcast della subnet |
| Nome | finestra di dialogo; `aliases.Store.Set` salva subito `~/.config/mononetscan/nomi.json` |

## Interfaccia grafica

### Struttura

`ui.New` monta la finestra da `buildHeader`, `buildSidebar`, `buildHostColumn`, `buildPreview` e `buildFooter`.

- **Filtri.** Sono una tabella (`newFilters`): icona, nome, nome breve nel percorso in alto e condizione. Il pannello,
  i conteggi, il titolo dell'elenco e il percorso leggono tutti da lì.
- **Elenco.** Un `GtkListBox` con funzione di filtro e di ordinamento. L'ordinamento sposta le righe, quindi la
  posizione non coincide più con l'indice in `w.hosts`: l'indice è scritto nel nome della riga e lo legge `rowHost`.
  `row.Changed()` rivaluta filtro e ordine quando un host cambia.
- **Dettagli.** `showHost` ricostruisce il pannello da zero a ogni cambio.
- **Finestre di dialogo.** `newDialog` (`dialog.go`) crea una finestra modale senza decorazioni, legata alla
  principale, che il compositor centra; Esc la chiude. Le opzioni di scansione restano in memoria e vengono solo
  nascoste, la finestra del nome viene distrutta.

### Regole

- **Non bloccare il thread di GTK.** Scansioni, riscansioni e ping girano in goroutine; GTK si tocca solo dentro
  `glib.IdleAdd`. `w.generation` aumenta a ogni scansione e scarta i risultati di quelle vecchie.
- **Icone.** Ogni icona Lucide si crea con `addIcon` in uno di tre elenchi: `w.icons` per quelle permanenti,
  `w.rowIcons` per le righe e `w.previewIcons` per i dettagli. Gli ultimi due si svuotano insieme alle righe e al
  pannello; altrimenti ogni aggiornamento ne accumulerebbe. `themeChanged` le ridisegna tutte.

### Tema

I colori vengono da `~/.local/state/omarchy/current/theme/colors.toml` (in mancanza, Tokyo Night), la dimensione
del testo da `~/.config/strata/settings.toml`. `style.css` usa solo colori con nome, definiti da `cssWithTheme`
con `@define-color`; due `GFileMonitor` lo ricaricano quando cambiano tema o impostazioni.

Per il testo non si usano direttamente `muted`, `yellow`, `red` e gli altri colori del tema, pensati anche per i
bordi: `addTextColors` ne ricava `dim`, `text_warn`, `text_error` e gli altri `text_*`, avvicinati al nero (o al
bianco, sui temi scuri) finché il contrasto con gli sfondi arriva a 4,5:1 (WCAG AA).

Le icone sono SVG di Lucide 1.35.0, la versione di Strata, ricolorati sostituendo `currentColor` e tenuti in
`~/.cache/mononetscan/icons/` con un'impronta del disegno nel nome; in memoria `iconPaths` ricorda il file di ogni
icona e colore. Il logo è l'icona dell'app ricolorata allo stesso modo (`logoColor`, `TestLogoColor`); sta nella
radice accanto al `.desktop`, quindi la incorpora `main.go` e la passa a `ui.SetAppIcon`.

## Avvio, istanza unica e log

`main.go` legge le opzioni (`--scan`, `--gui`, subnet, `--version`) per mostrare aiuto, versione ed errori sul
terminale di chi lancia il comando; `--version` stampa la costante `version` ed esce senza avviare GTK.

`--scan` senza `--gui` non avvia GTK: chiama `cli.Scan` (`internal/cli`), con un `context` annullato da Ctrl+C o
SIGTERM. La scansione è la stessa della finestra, con le opzioni predefinite; i nomi dati dall'utente e lo storico
(`history.Store.Record`, lo stesso della finestra) valgono anche qui. Se stdout è un terminale, `WriteBoxed`
(`box.go`) disegna i riquadri con i caratteri Unicode e i colori ANSI (non con `NO_COLOR` o `TERM=dumb`), calcolando
le larghezze sul testo senza i codici dei colori; altrimenti `WriteSummary` scrive una tabella semplice con
`text/tabwriter`. In entrambi i casi il totale viene da `Diff.Summary`; l'avanzamento va su stderr solo se è un terminale,
riscritto sulla stessa riga. Esce con 0, 1 per un errore o 130 se interrotta.

Altrimenti `main.go` avvia una `GtkApplication` `it.solla.mononetscan` con `HandlesCommandLine`. Rilanciare il
programma passa le opzioni alla finestra già aperta: il gestore `command-line` le rilegge, riporta la finestra in
primo piano ed eventualmente avvia la scansione (`--scan --gui`). `cl.Done()` va chiamato esplicitamente: in Go l'oggetto della riga di comando
viene liberato dal garbage collector, chissà quando, e senza `Done` il secondo avvio resterebbe in attesa.

A fine scansione, se la finestra non è in primo piano, `notify` manda una notifica con l'azione `app.show`, che la
riporta davanti.

gotk4 manda i messaggi di GLib e GTK a `slog`, che di suo stampa anche quelli informativi (decine di righe del loader
Vulkan a ogni avvio). `SetupLog` mostra solo avvisi ed errori e scarta quelli innocui noti; `G_MESSAGES_DEBUG`
riattiva tutto.

## Lingua e traduzioni

Le scritte sono in italiano nel codice e passano da `lang.Tr` e `lang.Trf`, che ogni pacchetto chiama con due alias
locali, `tr` e `trf` (file `tr.go`). La mappa `english` in `internal/lang/english.go` contiene le traduzioni.

`TestTranslations` cerca con un'espressione regolare tutte le chiamate `tr` e `trf` in `main.go` e nei pacchetti
di `internal/`, e fallisce se una scritta non ha la traduzione, se i segnaposto `%` non coincidono o se una
traduzione non è più usata. Per questo alle due funzioni si passano solo stringhe letterali, e nei commenti non si
scrivono esempi di chiamate. Le colonne del CSV esportato restano uguali in tutte e due le lingue.

La lingua segue l'ordine di gettext: `LANGUAGE`, poi `LC_ALL`, `LC_MESSAGES`, `LANG`. Solo l'italiano e l'inglese:
le altre lingue usano l'inglese. `lang.Decimal` scrive i numeri con la virgola in italiano.

## Convenzioni

- **Lingua del codice.** Commenti in italiano; nomi di tipi e funzioni in inglese, come nel resto dell'ecosistema
  Go.
- **Licenza.** GPL-3.0-or-later. Ogni file nuovo inizia con l'intestazione SPDX breve. Le icone di Lucide
  mantengono la licenza ISC (`internal/ui/icons/LICENSE`).
- **Documentazione.** Due README da tenere allineati, `README.md` (inglese) e `README.it.md` (italiano);
  `CHANGELOG.md` per le modifiche visibili, in italiano, nel formato Keep a Changelog.

### Come fare le modifiche più comuni

| Che cosa | Come |
| --- | --- |
| Una scritta | `tr("…")` o `trf("…", …)` con un letterale, più la traduzione nella mappa `english` |
| Un'icona | SVG da `lucide-static` 1.35.0 in `internal/ui/icons/`, creata con `addIcon` nell'elenco giusto |
| Un filtro | Una riga in `newFilters`: icona, nome, nome nel percorso, condizione |
| Un tipo di dispositivo | Una costante `kind`, una regola in `deviceKind`, nome in `kindLabel`, icona in `deviceIcon` |
| Una finestra di dialogo | `newDialog`, poi `appendDialogButtons` con `dialogButton` |
| Un manuale | Correggere il Markdown in italiano e in inglese, poi `./compila.sh --manuali` |

### I manuali

Sono in italiano (gli originali, in `docs/it/`) e in inglese (`docs/en/`), con gli stessi capitoli, e si
aggiornano insieme; in inglese le scritte dell'interfaccia sono quelle della mappa `english`.

```bash
./compila.sh --manuali                              # i quattro PDF
DATA_MANUALI="dicembre 2026" ./compila.sh --manuali # un'altra data (VERSIONE= un'altra versione)
```

Li genera `docs/pdf`, il generatore dei manuali di MonoISO: un modulo Go separato, fuori da git, che aggiunge
copertina, indice e didascalie e fa stampare il PDF a Chromium; `-lingua en` traduce le scritte fisse. Le parti
tra `solo-md` e `/solo-md` restano solo nel Markdown. Un PDF il cui testo non è cambiato si ripristina da git:
Chromium ne cambia comunque i metadati.

Le schermate si fanno in `Xvfb` (`GDK_SCALE=2`, poi ridotte a metà) con il tema Catppuccin Latte e la rete
inventata di `internal/ui/demo.go` (`-tags demo`; `MONONETSCAN_DEMO_DIALOG=opzioni|nome`,
`MONONETSCAN_DEMO_FILTER=novita|assenti`), che con `LANGUAGE=en` ha nomi inglesi (`demoText`).

## Limiti noti

- **Solo IPv4.** Subnet, tabella ARP, NetBIOS e Wake-on-LAN sono IPv4; i dispositivi raggiungibili solo in IPv6 non
  compaiono.
- **Solo porte TCP.** I servizi UDP (DNS, SNMP, mDNS…) non sono analizzati: la scansione UDP di nmap richiede root
  ed è molto lenta.
- **Dispositivi silenziosi.** Da utente normale nmap scopre gli host con richieste TCP; un dispositivo che le ignora
  tutte può mancare. Da root la scoperta usa ARP e li trova quasi sempre.
- **Lo storico è per subnet.** La stessa rete scansionata con due subnet diverse (per esempio `/24` e un solo IP) ha
  due storici separati. Una riscansione del singolo dispositivo non aggiorna lo storico.
- **Il tipo è una stima.** `deviceKind` deduce il tipo dalle porte e da UPnP; un dispositivo con porte insolite può
  finire in «Altro».
- Le schermate di prova non coprono i clic: le azioni che aprono browser e terminale vanno provate sul desktop.

---

MonoNetScan · Copyright © 2026 Giuseppe Solla (zeroviger) · software libero rilasciato con licenza GNU GPL
versione 3 o successiva.
