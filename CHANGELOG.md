# Changelog

Tutte le modifiche rilevanti a questo progetto sono documentate in questo file.

Il formato segue [Keep a Changelog](https://keepachangelog.com/it-IT/1.1.0/) e il progetto adotta il
[Versionamento Semantico](https://semver.org/lang/it/).

## [Non rilasciato]

### Aggiunto

- `compila.sh`, lo script di compilazione come in MonoISO: `--dipendenze` installa i pacchetti di sistema,
  `--test` esegue vet e test, `--installa` e `--disinstalla` (con `PREFISSO`), `--manuali` rigenera i quattro PDF;
  le opzioni si combinano e `--aiuto` le elenca. Dopo l'installazione avvisa se mancano nmap o avahi. Il `Makefile`
  resta e chiama `compila.sh`.
- Traduzione inglese del manuale utente e del manuale tecnico, in Markdown e in PDF, in `docs/en/`, con schermate
  dell'interfaccia in inglese e schemi tradotti; il README inglese rimanda a questa versione.

### Modificato

- I manuali italiani sono passati in `docs/it/`, con le loro immagini in `docs/it/immagini/`.
- `make manuale` è diventato `make manuali` e genera i quattro PDF; la data in copertina si cambia con
  `DATA_MANUALI` (prima `DATA_MANUALE`).

### Rimosso

- Il generatore dei PDF dei manuali (`docs/pdf`) non è più nel repository: i PDF restano, ma `make manuali`
  funziona solo dove il generatore è presente.

## [1.1.0] - 2026-11-27

### Aggiunto

- Opzione `--version`, che stampa la versione ed esce senza aprire la finestra.
- Opzione `--gui`: con `--scan` apre la finestra e vi avvia la scansione.

### Modificato

- **Non retrocompatibile:** `--scan [subnet]` non apre più la finestra: scansiona, stampa nel terminale un
  riepilogo compatto (una riga per dispositivo con nome, produttore, porte e segno «nuovo» o «cambiato», il totale e
  gli assenti) ed esce. Non serve un display, quindi funziona anche via SSH e negli script; Ctrl+C interrompe; lo
  storico si aggiorna come dalla finestra. In un terminale il riepilogo è in riquadri, con i segni colorati
  (`NO_COLOR` spegne i colori); rediretto in un file o in una pipe è una tabella semplice. Per il comportamento di
  prima usare `--scan --gui`.

## 1.0.0 - 2026-11-27

### Aggiunto

- La finestra usa i colori del tema Omarchy attivo e si aggiorna da sola quando si cambia tema; con i temi chiari
  i testi secondari vengono scuriti quanto serve per restare leggibili.
- La dimensione del testo segue quella impostata in Strata.
- Icona dell'app nello stile di MonoISO (M e N in un rettangolo arrotondato); nella barra del titolo prende il
  colore d'accento del tema.
- `make install` installa il programma in `~/.local` con la voce nel menu delle app e l'icona; `make uninstall`
  lo toglie.
- Nomi dei dispositivi da NetBIOS (PC Windows, NAS con Samba) e UPnP (TV, router, stampanti, NAS), oltre a mDNS e
  DNS. I dispositivi UPnP mostrano anche produttore e modello, e il tipo dichiarato (router, stampante, TV, server
  multimediale) prevale su quello dedotto dalle porte.
- Azioni sul dispositivo selezionato: riscansione del solo dispositivo, ping, SSH in un terminale (se la porta 22
  è aperta), Wake-on-LAN e copia dell'IP.
- Nome personalizzato per ogni dispositivo, legato al MAC e salvato in `~/.config/mononetscan/nomi.json`: compare
  nell'elenco, nella ricerca e nei report.
- Il report CSV ha due colonne in più in fondo, `nome` e `modello`; il report di testo riporta nome e modello.
- Interfaccia in inglese, oltre che in italiano: la lingua segue quella del sistema (`LANGUAGE`, `LC_ALL`,
  `LC_MESSAGES`, `LANG`). Anche il report di testo e i messaggi d'errore sono tradotti; le colonne del CSV restano
  uguali in tutte e due le lingue.
- Una sola istanza: rilanciare il programma riporta in primo piano la finestra aperta e, con `--scan` e una subnet,
  vi avvia la scansione.
- Notifica del desktop a fine scansione (o se la scansione fallisce) quando la finestra non è in primo piano;
  cliccandola la finestra torna davanti.
- Ordinamento dell'elenco per indirizzo IP, per nome o per numero di porte aperte.
- Il titolo dell'elenco dei dispositivi mostra il filtro scelto; nel pannello laterale la sezione dei filtri si
  chiama «Filtri» invece di «Dispositivi», che si ripeteva nell'elenco accanto.
- Manuale utente e manuale tecnico in italiano, in Markdown e in PDF (`docs/`), con la stessa impaginazione dei
  manuali di MonoISO; `make manuale` rigenera i due PDF.
- README in inglese (`README.md`) e in italiano (`README.it.md`).
- Storico delle scansioni: ogni scansione completata viene salvata in `~/.local/share/mononetscan/scansioni/` (le
  ultime 50 per rete) e confrontata con le precedenti. I dispositivi mai visti prima sono segnati «nuovo», quelli con
  porte aperte o chiuse «cambiato» (nei dettagli le porte nuove sono evidenziate e quelle chiuse elencate), e quelli
  visti prima ma non ora compaiono con il nuovo filtro «Assenti», con la data in cui c'erano l'ultima volta. Il nuovo
  filtro «Novità» raccoglie nuovi e cambiati; il messaggio di fine scansione li riassume.
- Il numero in cima all'elenco conta i dispositivi del filtro scelto.
- Licenza GNU GPL v3 o successiva.

### Modificato

- Icone Lucide aggiornate alla versione 1.35.0, la stessa di Strata 1.2.2; la cache delle icone colorate si rinnova
  da sola quando cambia un disegno.
- Grafica allineata a MonoISO: logo e titolo nella barra, icone Lucide nel colore d'accento, elenco dei dispositivi
  e dettagli in riquadri arrotondati.
- La finestra non forza più il tema scuro di GTK.
- MAC e produttore dei dispositivi compaiono anche senza `sudo`: vengono letti dalla tabella ARP del sistema e
  dall'elenco dei produttori di nmap. I MAC casuali o virtuali sono indicati come «MAC locale». `make scan` non
  usa più `sudo`.
- `make deps` installa le dipendenze con il gestore di pacchetti della distribuzione (Arch/Omarchy,
  Debian/Ubuntu/Mint, Fedora, openSUSE) invece di usare sempre `apt`; anche il messaggio «nmap non installato»
  indica il comando giusto per la distribuzione.
- Le opzioni di scansione si aprono in una finestra al centro del programma invece che in un menu attaccato
  all'icona; Esc o «Chiudi» la chiudono, Invio nella subnet avvia la scansione.
- Le intestazioni dei riquadri «Dispositivi» e dettagli hanno la stessa altezza; il riquadro dettagli ha
  l'intestazione anche quando nessun dispositivo è selezionato.

### Rimosso

- Lo script `scan_rete.sh`: le stesse funzioni sono in MonoNetScan, che esporta anche il report in testo (Ctrl+E,
  file `.txt`).

### Corretto

- Il README indicava Go ≥ 1.22, ma serve Go ≥ 1.25.
- «Apri nel browser» e «Apri SSH in un terminale» non lasciano più processi inattivi («zombie») finché il programma
  resta aperto; il browser si apre con il lanciatore di GTK, che passa dal portale del desktop.
- Lanciato da terminale, chiudere la finestra durante una scansione non lascia più processi nmap attivi, che
  tenevano il terminale senza eco e lo facevano sembrare bloccato. nmap ora non legge più i tasti dal terminale, e
  nmap, ping e avahi-resolve si fermano insieme a MonoNetScan, comunque termini.
- L'esportazione del report scrive prima in un file temporaneo: se si interrompe (per esempio a disco pieno), un
  report già esistente con lo stesso nome non resta troncato.
- Nella tabella delle porte il titolo «#» è allineato a destra come i numeri progressivi.
- Nei dettagli i valori lunghi (per esempio il tipo «Nessun servizio esposto») vanno a capo invece di essere
  tagliati.
- Lanciato da terminale, il programma non lo riempie più di messaggi informativi di GTK (decine di righe
  «Vulkan: Loader Message» a ogni avvio): mostra solo avvisi ed errori. Con `G_MESSAGES_DEBUG=all` si rivede tutto.
- Durante la scansione non compare più sul terminale l'avviso di GTK «GtkGizmo (progress) reported min width -2»,
  dovuto allo stile della barra di avanzamento.

[Non rilasciato]: https://github.com/zeroviger/MonoNetScan/compare/v1.1.0...HEAD
[1.1.0]: https://github.com/zeroviger/MonoNetScan/releases/tag/v1.1.0
