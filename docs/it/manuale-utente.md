# MonoNetScan — Manuale utente

<!-- solo-md -->
MonoNetScan elenca i dispositivi collegati alla rete locale: router, computer, stampanti, televisori, NAS,
telefoni. Per ognuno mostra indirizzo IP, nome, MAC e produttore della scheda di rete, porte aperte e servizi
attivi. Serve a sapere chi c'è in rete, a riconoscere un dispositivo sconosciuto e a controllare quali servizi
espone.

Il programma usa `nmap` per la scansione e non richiede privilegi di amministratore. La grafica segue il tema
Omarchy attivo, chiaro o scuro, e la lingua del sistema (italiano o inglese).

Questo manuale descrive la versione 1.1.0.

È disponibile anche in PDF: [`manuale-utente.pdf`](manuale-utente.pdf). La versione inglese è in
[`../en/user-manual.md`](../en/user-manual.md).

## Indice

1. [Installazione](#installazione)
2. [La finestra](#la-finestra)
3. [Fare una scansione](#fare-una-scansione)
4. [I dispositivi](#i-dispositivi)
5. [Trovare un dispositivo](#trovare-un-dispositivo)
6. [Lo storico delle scansioni](#lo-storico-delle-scansioni)
7. [Le azioni sul dispositivo](#le-azioni-sul-dispositivo)
8. [Esportare un report](#esportare-un-report)
9. [Aspetto e lingua](#aspetto-e-lingua)
10. [Scorciatoie](#scorciatoie)
11. [Problemi comuni](#problemi-comuni)
<!-- /solo-md -->

## Installazione

Servono Go 1.25 o successivo e alcuni pacchetti di sistema. Dalla cartella del progetto:

```bash
./compila.sh --dipendenze --installa   # pacchetti, compilazione, installazione
```

`--dipendenze` installa nmap, GTK 4, gobject-introspection, avahi, pkg-config e gcc: riconosce la distribuzione e usa il suo gestore di pacchetti: `pacman` su Arch e Omarchy, `apt` su
Debian, Ubuntu e Mint, `dnf` su Fedora, `zypper` su openSUSE. La prima compilazione dura alcuni minuti; le
successive pochi secondi.

Dopo l'installazione MonoNetScan compare nel menu delle applicazioni. `./compila.sh --disinstalla` lo toglie;
`./compila.sh --aiuto` elenca le altre opzioni. Senza installarlo,
si avvia dalla cartella del progetto con `./mononetscan`.

## La finestra

La finestra ha quattro zone:

- **la barra in alto**, con il percorso (rete, filtro, dispositivo scelto) e i pulsanti per cercare, avviare la
  scansione, esportare il report, aprire le opzioni e chiudere;
- **il pannello a sinistra**, con i filtri e le informazioni sulla rete: interfaccia, subnet, privilegi;
- **l'elenco dei dispositivi** al centro;
- **i dettagli** del dispositivo scelto a destra: indirizzi, tipo, modello, porte aperte e azioni.

In fondo, la barra di stato ricorda le scorciatoie e dice cosa sta succedendo.

![La finestra principale di MonoNetScan dopo una scansione](immagini/principale.png "La finestra dopo una scansione: i filtri, l'elenco dei dispositivi e i dettagli di quello scelto.")

## Fare una scansione

> **Attenzione.** Usa MonoNetScan solo su reti tue o che sei autorizzato ad analizzare. Scansionare le porte
> di reti altrui può essere vietato.

Premi **Ctrl+R** o il pulsante ▷ nella barra. La subnet è rilevata in automatico dalla scheda di rete con la rotta
predefinita (per esempio `192.168.1.0/24`).

La scansione ha due fasi. Prima MonoNetScan cerca i dispositivi accesi: l'elenco si riempie in pochi secondi. Poi
analizza le porte di ognuno, alcuni alla volta: finché un dispositivo è in analisi, al posto dell'icona gira una
rotella. La barra di stato mostra l'avanzamento.

Per interromperla premi **Esc** o di nuovo il pulsante, che durante la scansione diventa un quadrato rosso.

Se la finestra non è in primo piano quando la scansione finisce, arriva una notifica del desktop; cliccandola la
finestra torna davanti.

### Opzioni di scansione

Il pulsante ⚙ apre le opzioni, al centro della finestra:

![La finestra delle opzioni di scansione](immagini/opzioni.png "Le opzioni di scansione.")

| Opzione | Cosa fa |
|---|---|
| Subnet | La rete da scansionare. Invio chiude la finestra e avvia la scansione. |
| Porte più comuni | Quante porte analizzare, scelte tra le più usate (predefinito 100). |
| Host in parallelo | Quanti dispositivi analizzare insieme (predefinito 8). |
| Tutte le 65535 porte | Analizza ogni porta. È molto più lento. |
| Rileva versione dei servizi | Chiede a ogni servizio nome e versione del programma. |

Esc o «Chiudi» chiudono la finestra; le opzioni restano fino alla chiusura del programma.

### Dalla riga di comando

```bash
mononetscan                       # apre la finestra
mononetscan --scan                # scansiona e stampa il riepilogo nel terminale
mononetscan --scan 10.0.0.0/24    # lo stesso, per una subnet precisa
mononetscan --scan --gui          # apre la finestra e vi avvia la scansione
mononetscan --version             # stampa la versione
```

Con `--scan` da solo non si apre nessuna finestra: a fine scansione il terminale mostra, in un riquadro, una riga
per dispositivo (indirizzo, nome, produttore, porte aperte, segno «nuovo» o «cambiato» colorato), il totale e gli
assenti. Rediretto in un file è una tabella semplice, senza riquadri né colori. Funziona anche via
SSH o in uno script; Ctrl+C interrompe. Il programma ha una sola finestra: rilanciarlo mentre è aperto la riporta in
primo piano e, con `--scan --gui`, vi avvia la scansione.

## I dispositivi

Ogni riga dell'elenco mostra l'indirizzo IP, il nome e il numero di porte aperte. L'icona indica il tipo stimato:
router, stampante, PC Windows, server o NAS, televisore, videocamera, dispositivo con interfaccia web.

### Nomi

Il nome si cerca in quest'ordine:

1. **mDNS**, i nomi `.local` di Linux, Mac, stampanti e molti dispositivi domestici;
2. **DNS inverso**, il nome che il router assegna al dispositivo;
3. **NetBIOS**, il nome dei PC Windows e dei NAS con condivisioni di file;
4. **UPnP**, il nome con cui si presentano televisori, router, stampanti e lettori multimediali (per esempio
   «TV soggiorno»).

I dispositivi UPnP dichiarano anche produttore e modello, che compaiono nei dettagli. Un dispositivo senza nome è
indicato come «(sconosciuto)».

### MAC e produttore

MAC e produttore compaiono senza bisogno di `sudo`: MonoNetScan li legge dalla tabella ARP del sistema e
dall'elenco dei produttori di nmap. Un MAC «locale (casuale o virtuale)» non indica il costruttore: è il caso dei
telefoni con il MAC privato attivo e delle schede di rete virtuali.

Avviato come amministratore, nmap trova anche i dispositivi che non rispondono al ping; per tutto il resto non
serve.

### Dare un nome a un dispositivo

Il pulsante con la matita nei dettagli apre questa finestra:

![La finestra per dare un nome al dispositivo](immagini/nome.png "Il nome del dispositivo, legato al suo MAC.")

Il nome resta legato al MAC, quindi vale anche quando l'IP cambia. Compare nell'elenco, nei dettagli, nella ricerca e
nei report; il nome trovato in rete resta alla voce «Nome di rete». Per toglierlo, svuota il campo e salva. I nomi
sono in `~/.config/mononetscan/nomi.json`.

## Trovare un dispositivo

**Filtri.** Il pannello a sinistra, alla voce «Filtri», filtra l'elenco: tutti i dispositivi, quelli con porte
aperte, quelli senza, quelli senza nome, le novità e gli assenti (vedi il capitolo seguente). Accanto a ogni filtro
c'è il numero di dispositivi; il titolo dell'elenco e il numero accanto mostrano il filtro scelto.

**Ricerca.** Ctrl+F apre il campo di ricerca sopra l'elenco. Cerca in indirizzo IP, nomi, MAC, produttore,
modello, numeri di porta, servizi e versioni: per esempio `ssh`, `445` o `samsung`. Esc lo chiude.

**Ordinamento.** Il menu accanto al numero di dispositivi ordina l'elenco per indirizzo IP, per nome (quelli senza
nome in fondo) o per numero di porte aperte (prima chi ne ha di più).

## Lo storico delle scansioni

MonoNetScan ricorda le scansioni completate, le ultime 50 per rete, in `~/.local/share/mononetscan/scansioni/`, e
confronta ognuna con le precedenti della stessa rete; quelle interrotte non vengono salvate. Il filtro **«Novità»**
raccoglie i dispositivi nuovi e quelli con porte cambiate; la barra di stato, a fine scansione, li riassume.

**Nuovi.** Un dispositivo mai visto nelle scansioni precedenti di quella rete ha il segno «nuovo» nell'elenco e,
nei dettagli, la nota «Nuovo: mai visto nelle scansioni precedenti». Alla prima scansione di una rete non c'è niente
con cui confrontare: la barra di stato dice «prima scansione di questa rete» e nessun dispositivo è segnato.

**Porte cambiate.** Se un dispositivo ha porte aperte o chiuse rispetto all'ultima scansione in cui c'era, nell'elenco
ha il segno «cambiato». Nei dettagli le porte aperte da poco hanno l'etichetta «nuova» e quelle chiuse sono elencate
sotto la tabella. Il confronto si fa solo tra scansioni con le stesse porte analizzate (stesso numero di porte più
comuni, o tutte): altrimenti una porta non analizzata sembrerebbe chiusa.

**Assenti.** I dispositivi visti nelle scansioni precedenti ma non in questa compaiono solo con il filtro «Assenti»,
attenuati, con la data in cui sono stati visti l'ultima volta. Restano le azioni che non richiedono che siano in
rete: ping, Wake-on-LAN (per accenderli), nome e copia dell'indirizzo.

![Il filtro Assenti](immagini/assenti.png "Un dispositivo assente: attenuato, con la data in cui è stato visto l'ultima volta.")


## Le azioni sul dispositivo

![I pulsanti d'azione nei dettagli](immagini/azioni.png "I pulsanti nell'intestazione dei dettagli.")

| Pulsante | Azione |
|---|---|
| Apri nel browser | Apre l'interfaccia web del dispositivo; c'è solo se ha una porta web aperta. |
| Frecce in cerchio | Analizza di nuovo solo questo dispositivo, con le opzioni attuali. |
| Battito | Ping: risposte e tempo medio compaiono nella barra di stato. |
| Terminale | Apre una sessione SSH in un terminale; c'è solo se la porta 22 è aperta. |
| Accensione | Invia il segnale Wake-on-LAN, che accende un computer spento predisposto; serve con gli assenti. |
| Matita | Dà un nome al dispositivo. |
| Copia | Copia l'indirizzo IP. |

I pulsanti sono nell'intestazione dei dettagli e agiscono sul dispositivo scelto. La nuova analisi del singolo
dispositivo non è disponibile mentre è in corso una scansione completa.

## Esportare un report

Ctrl+E (o il pulsante con il dischetto) salva i risultati. L'estensione scelta decide il formato:

- **`.csv`**, una riga per porta, da aprire con un foglio di calcolo. Le colonne sono `ip`, `hostname`, `mac`,
  `vendor`, `porta`, `protocollo`, `servizio`, `versione`, `nome`, `modello`;
- **`.txt`**, un report leggibile con una scheda per dispositivo e il totale in fondo.

Il report descrive la scansione appena fatta: i dispositivi assenti non ci sono.

## Aspetto e lingua

I colori seguono il tema Omarchy attivo. Cambiando tema, la finestra si aggiorna da sola, senza riavviare. Con i
temi chiari, i testi secondari vengono scuriti quanto basta per restare leggibili. La dimensione del testo è quella
impostata nel file manager Strata, se c'è.

La lingua è quella del sistema: italiano se la lingua è italiana, inglese altrimenti. Per provare l'altra lingua:

```bash
LANGUAGE=en mononetscan
```

## Scorciatoie

| Tasti | Azione |
|---|---|
| Ctrl+R | Avvia o interrompe la scansione |
| Esc | Interrompe la scansione, chiude la ricerca |
| ↑ ↓ | Scorre i dispositivi |
| Ctrl+F | Apre la ricerca |
| Ctrl+E | Esporta il report |
| Ctrl+B | Mostra o nasconde il pannello a sinistra |

## Problemi comuni

**«nmap non installato».** La barra di stato indica il comando per installarlo sulla tua distribuzione, per
esempio `sudo pacman -S nmap`.

**Mancano alcuni dispositivi.** Alcuni dispositivi non rispondono finché non vengono usati, altri bloccano il ping.
Ripeti la scansione o, se serve, avvia il programma come amministratore: la scoperta via ARP li trova quasi sempre.

**Nessun nome UPnP o NetBIOS.** Non tutti i dispositivi li annunciano, e su molti router UPnP è spento. Il firewall
di Omarchy non è un ostacolo: MonoNetScan invia la richiesta direttamente a ogni dispositivo trovato.

**Il secondo avvio non apre una finestra nuova.** È voluto: il programma ha una sola finestra, che torna in primo
piano.

**Il Wake-on-LAN non accende il computer.** La funzione va attivata nel BIOS e nella scheda di rete del computer da
accendere, che deve essere collegato via cavo nella stessa rete.
