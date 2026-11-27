// MonoNetScan: elenca i dispositivi della rete locale con nome host,
// porte aperte e servizi attivi. Interfaccia GTK 4 con la grafica di MonoISO. Una sola
// istanza: rilanciarlo riporta in primo piano la finestra già aperta.
//
// Uso:
//
//	mononetscan                        # apre la finestra
//	mononetscan --scan [subnet]        # scansiona e stampa il riepilogo nel terminale
//	mononetscan --scan --gui [subnet]  # apre la finestra e avvia la scansione
//	mononetscan --version
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"mononetscan/internal/cli"
	"mononetscan/internal/lang"
	"mononetscan/internal/ui"
)

// Scritte tradotte: vedi il pacchetto lang.
var (
	tr  = lang.Tr
	trf = lang.Trf
)

// version è la versione del programma, l'unico posto in cui è scritta: la
// stampa --version e il Makefile la mette in copertina ai manuali. Va
// aggiornata a ogni rilascio, insieme al CHANGELOG.
const version = "1.1.0"

// Icona dell'app: la usa la barra del titolo (ricolorata col tema) e
// l'installazione la copia nel tema delle icone.
//
//go:embed it.solla.mononetscan.svg
var appIcon []byte

func main() {
	// Le opzioni si leggono qui per --help e per gli errori, che vanno sul
	// terminale di chi ha lanciato il comando; la finestra le rilegge in
	// commandLine, che riceve anche quelle di un secondo avvio.
	fs := newFlags(flag.ExitOnError)
	_ = fs.set.Parse(os.Args[1:])
	if *fs.version {
		fmt.Println("MonoNetScan " + version)
		return
	}
	// --scan senza --gui: scansione da terminale, senza finestra né GTK.
	// Ctrl+C la interrompe e ferma nmap.
	if *fs.scan && !*fs.gui {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		boxed := isTerminal(os.Stdout)
		code := cli.Scan(ctx, fs.set.Arg(0), os.Stdout, os.Stderr, cli.Terminal{
			Progress: isTerminal(os.Stderr),
			Boxed:    boxed,
			// Colori solo in un terminale vero, e mai con NO_COLOR (no-color.org).
			Color: boxed && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb",
		})
		stop()
		os.Exit(code)
	}

	// Niente messaggi informativi di GTK sul terminale: solo avvisi ed errori.
	ui.SetupLog()

	// Una sola istanza: rilanciare il programma riporta in primo piano la
	// finestra aperta e le passa --scan e la subnet.
	app := gtk.NewApplication(ui.AppID, gio.ApplicationHandlesCommandLine)
	var w *ui.Window
	app.ConnectCommandLine(func(cl *gio.ApplicationCommandLine) int {
		opts := newFlags(flag.ContinueOnError)
		opts.set.SetOutput(io.Discard)
		args := cl.Arguments()
		if len(args) > 0 {
			args = args[1:]
		}
		// In Go l'oggetto viene liberato dal garbage collector, chissà
		// quando: senza Done il secondo avvio resterebbe in attesa.
		defer cl.Done()
		if err := opts.set.Parse(args); err != nil {
			cl.SetExitStatus(2)
			return 2
		}
		if w == nil {
			ui.SetAppIcon(appIcon)
			w = ui.New(app)
		}
		w.Present()
		if s := opts.set.Arg(0); s != "" {
			w.SetSubnet(s)
		}
		if *opts.scan {
			w.StartScan()
		}
		return 0
	})
	os.Exit(app.Run(os.Args))
}

// flags sono le opzioni della riga di comando.
type flags struct {
	set     *flag.FlagSet
	scan    *bool
	gui     *bool
	version *bool
}

func newFlags(onError flag.ErrorHandling) flags {
	fs := flag.NewFlagSet("mononetscan", onError)
	f := flags{
		set:     fs,
		scan:    fs.Bool("scan", false, tr("scansiona la rete e stampa il riepilogo nel terminale")),
		gui:     fs.Bool("gui", false, tr("con --scan: apre la finestra e vi avvia la scansione")),
		version: fs.Bool("version", false, tr("mostra la versione ed esce")),
	}
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, trf("Uso: %s [--scan [--gui]] [subnet] | --version\n", os.Args[0]))
		fs.PrintDefaults()
	}
	return f
}

// isTerminal dice se f è un terminale: solo lì ha senso l'avanzamento che si
// riscrive sulla stessa riga.
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
