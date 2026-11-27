// Package ui contiene l'interfaccia GTK 4 di MonoNetScan, con la grafica di
// MonoISO e i colori del tema Omarchy: barra con percorso, pannello dei
// filtri, elenco dei dispositivi, dettagli e barra di stato.
package ui

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/diamondburned/gotk4/pkg/pango"

	"mononetscan/internal/aliases"
	"mononetscan/internal/fileutil"
	"mononetscan/internal/history"
	"mononetscan/internal/lang"
	"mononetscan/internal/scanner"
)

// Ordinamenti dell'elenco, nell'ordine del menu.
const (
	sortByIP = iota
	sortByName
	sortByPorts
)

// filterAll è il primo filtro del pannello: tutti i dispositivi.
const filterAll = 0

// filter è un filtro del pannello laterale: icona, nome, nome breve nel
// percorso in alto e la condizione che un dispositivo deve rispettare,
// anche in base allo storico (mark). absent dice se il filtro mostra i
// dispositivi assenti, che gli altri filtri escludono.
type filter struct {
	icon, label, crumb string
	match              func(scanner.Host, mark) bool
	absent             bool
}

// newFilters elenca i filtri, nell'ordine del pannello. È una funzione e
// non una variabile perché le scritte vanno tradotte quando la lingua è
// già scelta.
func newFilters() []filter {
	return []filter{
		{"network", tr("Tutti"), "", func(scanner.Host, mark) bool { return true }, false},
		{"ethernet-port", tr("Con porte aperte"), tr("con porte"),
			func(h scanner.Host, _ mark) bool { return len(h.Ports) > 0 }, false},
		{"shield", tr("Senza porte aperte"), tr("senza porte"),
			func(h scanner.Host, _ mark) bool { return h.Scanned && len(h.Ports) == 0 }, false},
		{"circle-help", tr("Nome sconosciuto"), tr("senza nome"),
			func(h scanner.Host, _ mark) bool { return h.Hostname == "" && h.Alias == "" }, false},
		{"sparkles", tr("Novità"), tr("novità"),
			func(_ scanner.Host, m mark) bool { return m.changed() }, false},
		{"history", tr("Assenti"), tr("assenti"),
			func(scanner.Host, mark) bool { return true }, true},
	}
}

type hostRow struct {
	row     *gtk.ListBoxRow
	name    *gtk.Label
	flag    *gtk.Label // «nuovo» o «cambiato», dallo storico
	badge   *gtk.Label
	icon    *icon
	spinner *gtk.Spinner
}

// setBusy mostra la rotella al posto dell'icona mentre il dispositivo è in
// analisi, e l'icona quando ha finito.
func (hr *hostRow) setBusy(busy bool) {
	hr.icon.img.SetVisible(!busy)
	hr.spinner.SetVisible(busy)
	if busy {
		hr.spinner.Start()
	} else {
		hr.spinner.Stop()
	}
}

// Window è la finestra principale.
type Window struct {
	app *gtk.Application
	win *gtk.ApplicationWindow

	crumbs      *gtk.Label
	scanBtn     *gtk.Button
	scanIcon    *icon
	settingsWin *gtk.Window
	sidebar     *gtk.Box
	filterBar   *gtk.Box
	searchEntry *gtk.SearchEntry

	subnetEntry *gtk.Entry
	portsSpin   *gtk.SpinButton
	allPorts    *gtk.CheckButton
	versions    *gtk.CheckButton
	parallel    *gtk.SpinButton

	filters      []filter
	filterList   *gtk.ListBox
	filterCounts []*gtk.Label // numero di dispositivi accanto a ogni filtro
	ifaceLabel   *gtk.Label
	subnetLabel  *gtk.Label
	privLabel    *gtk.Label

	hostList   *gtk.ListBox
	colTitle   *gtk.Label
	colCount   *gtk.Label
	previewBox *gtk.Box

	progress *gtk.ProgressBar
	status   *gtk.Label

	hosts      []scanner.Host
	rows       []*hostRow
	filterMode int
	sortMode   int // sortByIP, sortByName o sortByPorts
	selected   int

	cancel     context.CancelFunc
	generation int
	done       int

	// Icone Lucide da ridisegnare quando cambia il tema: quelle fisse della
	// finestra, quelle delle righe (svuotate con le righe) e quelle del
	// pannello dettagli (svuotate con il pannello).
	icons        []*icon
	rowIcons     []*icon
	previewIcons []*icon

	// Nomi dati dall'utente ai dispositivi, e riscansioni di singoli
	// dispositivi in corso (per IP), da annullare con una scansione nuova.
	aliases *aliases.Store
	rescans map[string]context.CancelFunc

	// Storico delle scansioni: dove salvarle, le opzioni dell'ultima
	// scansione, i segni di ogni host (allineati a hosts) e l'eventuale
	// errore di lettura o salvataggio.
	history    *history.Store
	scanOpts   scanner.Options
	marks      []mark
	historyErr error
}

// New crea la finestra principale.
func New(app *gtk.Application) *Window {
	w := &Window{app: app, selected: -1, rescans: map[string]context.CancelFunc{}}
	w.loadAliases()
	w.history = history.NewStore(history.DefaultDir())

	// Cliccando la notifica di fine scansione la finestra torna davanti.
	show := gio.NewSimpleAction("show", nil)
	show.ConnectActivate(func(*glib.Variant) { w.Present() })
	app.AddAction(show)

	// Colori e dimensione del testo seguono il tema Omarchy attivo e si
	// aggiornano da soli quando cambia.
	loadCSS(w.themeChanged)

	w.win = gtk.NewApplicationWindow(app)
	w.win.SetTitle("MonoNetScan")
	w.win.SetIconName(AppID)
	w.win.SetDefaultSize(1280, 760)

	w.win.SetTitlebar(w.buildHeader())

	body := gtk.NewBox(gtk.OrientationHorizontal, 0)
	body.SetVExpand(true)
	body.Append(w.buildSidebar())
	body.Append(w.buildHostColumn())
	body.Append(w.buildPreview())

	root := gtk.NewBox(gtk.OrientationVertical, 0)
	root.Append(body)
	root.Append(w.buildFooter())
	w.win.SetChild(root)

	// Chiudendo la finestra si fermano scansione e riscansioni: i loro nmap
	// non devono restare a girare dopo l'uscita del programma.
	w.win.ConnectCloseRequest(func() bool {
		w.stopScan()
		w.cancelRescans()
		return false
	})

	w.setupKeys()
	w.initNetwork()
	w.showEmptyPreview()
	if demoHook != nil {
		demoHook(w)
	}
	return w
}

// demoHook, se impostato, riempie la finestra con dati di esempio. Lo
// imposta solo demo.go, compilato con -tags demo per le immagini del
// manuale: il programma normale non lo contiene.
var demoHook func(w *Window)

// Present mostra la finestra.
func (w *Window) Present() { w.win.Present() }

// SetSubnet imposta la subnet da scansionare.
func (w *Window) SetSubnet(s string) {
	w.subnetEntry.SetText(s)
	w.subnetLabel.SetText(s)
	w.updateCrumbs()
}

// StartScan avvia la scansione se non è già in corso.
func (w *Window) StartScan() {
	if w.cancel == nil && w.scanBtn.Sensitive() {
		w.startScan()
	}
}

// ---------------------------------------------------------------- header

func (w *Window) buildHeader() gtk.Widgetter {
	hb := gtk.NewHeaderBar()
	hb.SetShowTitleButtons(false) // "chiudi" è un pulsante nostro, con l'icona Lucide

	// Come in MonoISO: logo a sinistra nel colore d'accento, titolo al
	// centro, pulsanti d'azione a destra.
	logo := w.addIcon(&w.icons, logoIcon, "accent").img
	logo.AddCSSClass("app-logo")
	logo.SetTooltipText("MonoNetScan")
	hb.PackStart(logo)
	hb.PackStart(w.iconButton(&w.icons, "panel-left", tr("Mostra/nascondi sidebar (Ctrl+B)"), w.toggleSidebar))

	w.crumbs = gtk.NewLabel("")
	w.crumbs.AddCSSClass("crumbs")
	w.crumbs.SetEllipsize(pango.EllipsizeMiddle)
	hb.PackStart(w.crumbs)

	title := gtk.NewLabel("MonoNetScan")
	title.AddCSSClass("app-title")
	hb.SetTitleWidget(title)

	// I widget PackEnd vengono disposti da destra verso sinistra.
	hb.PackEnd(w.iconButton(&w.icons, "x", tr("Chiudi"), func() { w.win.Close() }))

	// Le opzioni stanno in una finestra modale al centro del programma,
	// come le finestre di MonoISO, non in un popover attaccato al pulsante.
	w.settingsWin = w.buildSettingsWindow()
	hb.PackEnd(w.iconButton(&w.icons, "settings", tr("Opzioni di scansione"), w.showSettings))

	hb.PackEnd(w.iconButton(&w.icons, "save", tr("Esporta report (Ctrl+E)"), w.export))

	// L'icona di questo pulsante cambia (avvia/interrompi): la si tiene a parte.
	w.scanIcon = w.addIcon(&w.icons, "play", "accent")
	w.scanBtn = buttonWithIcon(w.scanIcon, tr("Avvia scansione (Ctrl+R)"), w.toggleScan)
	hb.PackEnd(w.scanBtn)

	hb.PackEnd(w.iconButton(&w.icons, "search", tr("Filtra dispositivi (Ctrl+F)"), w.toggleSearch))
	return hb
}

func (w *Window) buildSettings() gtk.Widgetter {
	g := gtk.NewGrid()
	g.AddCSSClass("settings")
	g.SetRowSpacing(4)
	g.SetColumnSpacing(10)

	w.subnetEntry = gtk.NewEntry()
	w.subnetEntry.SetPlaceholderText(tr("es. 192.168.1.0/24"))
	w.subnetEntry.SetWidthChars(20)
	// Invio nella subnet chiude le opzioni e avvia la scansione.
	w.subnetEntry.ConnectActivate(func() {
		w.settingsWin.SetVisible(false)
		w.toggleScan()
	})

	w.portsSpin = gtk.NewSpinButtonWithRange(1, 65535, 10)
	w.portsSpin.SetValue(100)

	w.parallel = gtk.NewSpinButtonWithRange(1, 64, 1)
	w.parallel.SetValue(8)

	w.allPorts = gtk.NewCheckButtonWithLabel(tr("Tutte le 65535 porte (lento)"))
	w.allPorts.ConnectToggled(func() { w.portsSpin.SetSensitive(!w.allPorts.Active()) })
	w.versions = gtk.NewCheckButtonWithLabel(tr("Rileva versione dei servizi"))
	w.versions.SetActive(true)

	row := 0
	add := func(key string, wd gtk.Widgetter) {
		k := gtk.NewLabel(key)
		k.AddCSSClass("meta-key")
		k.SetXAlign(0)
		g.Attach(k, 0, row, 1, 1)
		g.Attach(wd, 0, row+1, 1, 1)
		row += 2
	}
	add("SUBNET", w.subnetEntry)
	add(tr("PORTE PIÙ COMUNI"), w.portsSpin)
	add(tr("HOST IN PARALLELO"), w.parallel)
	g.Attach(w.allPorts, 0, row, 1, 1)
	g.Attach(w.versions, 0, row+1, 1, 1)
	return g
}

// buildSettingsWindow crea la finestra delle opzioni. Viene creata una
// volta sola e nascosta alla chiusura, perché i suoi campi servono alla
// scansione.
func (w *Window) buildSettingsWindow() *gtk.Window {
	d, box, closeDialog := w.newDialog(tr("Opzioni di scansione"), true)
	box.Append(w.buildSettings())
	appendDialogButtons(box, dialogButton(tr("Chiudi"), "primary", closeDialog))
	return d
}

// showSettings mostra le opzioni con il fuoco sulla subnet.
func (w *Window) showSettings() {
	w.settingsWin.SetVisible(true)
	w.subnetEntry.GrabFocus()
}

// ---------------------------------------------------------------- sidebar

func (w *Window) buildSidebar() gtk.Widgetter {
	w.sidebar = gtk.NewBox(gtk.OrientationVertical, 0)
	w.sidebar.AddCSSClass("sidebar")
	w.sidebar.SetSizeRequest(220, -1)

	list := gtk.NewListBox()
	list.SetSelectionMode(gtk.SelectionBrowse)
	w.filterList = list
	w.filters = newFilters()
	for _, f := range w.filters {
		box := gtk.NewBox(gtk.OrientationHorizontal, 10)
		box.Append(w.addIcon(&w.icons, f.icon, "accent").img)
		l := gtk.NewLabel(f.label)
		l.AddCSSClass("item-title")
		l.SetHExpand(true)
		l.SetXAlign(0)
		box.Append(l)
		c := gtk.NewLabel("")
		c.AddCSSClass("count")
		box.Append(c)
		r := gtk.NewListBoxRow()
		r.SetChild(box)
		list.Append(r)
		w.filterCounts = append(w.filterCounts, c)
	}
	list.SelectRow(list.RowAtIndex(0))
	list.ConnectRowSelected(func(r *gtk.ListBoxRow) {
		if r == nil {
			return
		}
		w.filterMode = r.Index()
		w.hostList.InvalidateFilter()
		w.updateCrumbs()
		w.updateCounts()
		// La colonna dice cosa sta mostrando: tutti i dispositivi o solo
		// quelli del filtro scelto.
		if w.filterMode == filterAll {
			w.colTitle.SetText(tr("Dispositivi"))
		} else {
			w.colTitle.SetText(w.filters[w.filterMode].label)
		}
	})

	w.sidebar.Append(sectionTitle(tr("FILTRI")))
	w.sidebar.Append(list)

	w.sidebar.Append(sectionTitle(tr("RETE")))
	w.ifaceLabel = w.infoRow("cable", "—")
	w.subnetLabel = w.infoRow("network", "—")

	w.sidebar.Append(sectionTitle(tr("PRIVILEGI")))
	// MAC e produttore ci sono in ogni caso (dalla tabella ARP): root
	// cambia solo il modo di scoprire i dispositivi.
	if scanner.IsRoot() {
		w.privLabel = w.infoRow("lock-open", tr("root · scoperta ARP"))
		w.privLabel.SetTooltipText(tr("La scoperta usa ARP e trova anche i dispositivi che non rispondono al ping"))
	} else {
		w.privLabel = w.infoRow("lock", tr("utente"))
		w.privLabel.SetTooltipText(tr("MAC e produttore vengono dalla tabella ARP del sistema: non serve sudo"))
	}
	return w.sidebar
}

func (w *Window) infoRow(icon, text string) *gtk.Label {
	box := gtk.NewBox(gtk.OrientationHorizontal, 10)
	box.AddCSSClass("info-row")
	box.Append(w.addIcon(&w.icons, icon, "accent").img)
	l := gtk.NewLabel(text)
	l.AddCSSClass("value")
	l.SetXAlign(0)
	l.SetEllipsize(pango.EllipsizeEnd)
	box.Append(l)
	w.sidebar.Append(box)
	return l
}

// ---------------------------------------------------------------- colonna host

func (w *Window) buildHostColumn() gtk.Widgetter {
	col := gtk.NewBox(gtk.OrientationVertical, 0)
	col.AddCSSClass("column")
	col.SetSizeRequest(340, -1)
	col.SetHExpand(false)

	head := gtk.NewBox(gtk.OrientationHorizontal, 8)
	head.AddCSSClass("column-header")
	w.colTitle = gtk.NewLabel(tr("Dispositivi"))
	w.colTitle.AddCSSClass("title")
	w.colTitle.SetHExpand(true)
	w.colTitle.SetXAlign(0)
	head.Append(w.colTitle)
	w.colCount = gtk.NewLabel("")
	w.colCount.AddCSSClass("count")
	head.Append(w.colCount)

	// Ordinamento dell'elenco: per IP, per nome o per numero di porte.
	sortBy := gtk.NewDropDownFromStrings([]string{"IP", tr("Nome"), tr("Porte")})
	sortBy.SetTooltipText(tr("Ordina per"))
	sortBy.SetVAlign(gtk.AlignCenter)
	sortBy.NotifyProperty("selected", func() {
		w.sortMode = int(sortBy.Selected())
		w.hostList.InvalidateSort()
	})
	head.Append(sortBy)
	col.Append(head)

	w.filterBar = gtk.NewBox(gtk.OrientationHorizontal, 0)
	w.filterBar.AddCSSClass("filter-bar")
	w.searchEntry = gtk.NewSearchEntry()
	w.searchEntry.SetHExpand(true)
	w.searchEntry.ConnectSearchChanged(func() { w.hostList.InvalidateFilter() })
	w.filterBar.Append(w.searchEntry)
	w.filterBar.SetVisible(false)
	col.Append(w.filterBar)

	w.hostList = gtk.NewListBox()
	w.hostList.SetSelectionMode(gtk.SelectionBrowse)
	w.hostList.SetFilterFunc(w.filterRow)
	w.hostList.SetSortFunc(w.compareRows)
	ph := gtk.NewLabel(tr("Premi Ctrl+R per scansionare la rete"))
	ph.AddCSSClass("empty")
	ph.SetMarginTop(40)
	w.hostList.SetPlaceholder(ph)
	w.hostList.ConnectRowSelected(func(r *gtk.ListBoxRow) {
		if r == nil {
			w.selected = -1
			w.showEmptyPreview()
		} else {
			w.selected = rowHost(r)
			w.showHost(w.selected)
		}
		w.updateCrumbs()
	})

	sw := gtk.NewScrolledWindow()
	sw.SetVExpand(true)
	sw.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	sw.SetChild(w.hostList)
	col.Append(sw)
	return col
}

func (w *Window) filterRow(r *gtk.ListBoxRow) bool {
	i := rowHost(r)
	if i < 0 || i >= len(w.hosts) {
		return true
	}
	h := w.hosts[i]
	if !w.matches(w.filterMode, i) {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(w.searchEntry.Text()))
	if q == "" {
		return true
	}
	hay := strings.ToLower(h.IP + " " + h.Alias + " " + h.Hostname + " " + h.MAC + " " + h.Vendor + " " + h.Model)
	for _, p := range h.Ports {
		hay += fmt.Sprintf(" %d %s %s", p.Number, p.Service, strings.ToLower(p.Version))
	}
	return strings.Contains(hay, q)
}

func (w *Window) newHostRow(h scanner.Host) *hostRow {
	hr := &hostRow{row: gtk.NewListBoxRow()}
	box := gtk.NewBox(gtk.OrientationHorizontal, 10)

	hr.spinner = gtk.NewSpinner()
	hr.spinner.Start()
	box.Append(hr.spinner)
	hr.icon = w.addIcon(&w.rowIcons, deviceIcon(h), "accent")
	hr.icon.img.AddCSSClass("dev-icon")
	hr.icon.img.SetVisible(false)
	box.Append(hr.icon.img)

	txt := gtk.NewBox(gtk.OrientationVertical, 0)
	txt.SetHExpand(true)
	ip := gtk.NewLabel(h.IP)
	ip.AddCSSClass("host-ip")
	ip.SetXAlign(0)
	txt.Append(ip)
	hr.name = gtk.NewLabel(nameOr(h))
	hr.name.AddCSSClass("host-name")
	hr.name.SetXAlign(0)
	hr.name.SetEllipsize(pango.EllipsizeEnd)
	txt.Append(hr.name)
	box.Append(txt)

	hr.flag = gtk.NewLabel("")
	hr.flag.AddCSSClass("badge")
	hr.flag.AddCSSClass("flag")
	hr.flag.SetVAlign(gtk.AlignCenter)
	hr.flag.SetVisible(false)
	box.Append(hr.flag)

	hr.badge = gtk.NewLabel("…")
	hr.badge.AddCSSClass("badge")
	hr.badge.SetVAlign(gtk.AlignCenter)
	box.Append(hr.badge)

	chev := w.addIcon(&w.rowIcons, "chevron-right", "dim").img
	chev.AddCSSClass("chevron")
	box.Append(chev)

	hr.row.SetChild(box)
	return hr
}

func (w *Window) refreshRow(i int) {
	h, hr := w.hosts[i], w.rows[i]
	hr.name.SetText(nameOr(h))
	hr.badge.RemoveCSSClass("has-ports")
	hr.badge.RemoveCSSClass("error")
	// In analisi (anche una riscansione): rotella al posto dell'icona.
	hr.setBusy(!h.Scanned)
	if !h.Scanned {
		hr.badge.SetText("…")
		return
	}
	hr.icon.set(deviceIcon(h))

	// Segni dello storico.
	m := w.markOf(i)
	switch {
	case m.isNew:
		hr.flag.SetText(tr("nuovo"))
	case m.changed():
		hr.flag.SetText(tr("cambiato"))
	}
	hr.flag.SetVisible(m.changed())
	if m.absent {
		hr.row.AddCSSClass("absent")
		hr.badge.SetText(tr("assente"))
		hr.badge.SetTooltipText(trf("Visto l'ultima volta il %s", lang.DateTime(m.lastSeen)))
		return
	}
	hr.row.RemoveCSSClass("absent")
	switch {
	case h.Err != nil:
		hr.badge.SetText(tr("errore"))
		hr.badge.AddCSSClass("error")
		hr.badge.SetTooltipText(h.Err.Error())
	case len(h.Ports) == 0:
		hr.badge.SetText("0")
	default:
		hr.badge.SetText(portsLabel(len(h.Ports)))
		hr.badge.AddCSSClass("has-ports")
	}
}

// appendRow crea la riga dell'host i e la aggiunge all'elenco.
func (w *Window) appendRow(i int) {
	hr := w.newHostRow(w.hosts[i])
	hr.row.SetName(strconv.Itoa(i)) // l'ordinamento sposta le righe: vedi rowHost
	w.rows = append(w.rows, hr)
	w.hostList.Append(hr.row)
	if w.hosts[i].Scanned {
		w.refreshRow(i)
	}
}

// matches dice se l'host i rientra nel filtro mode. Gli assenti stanno solo
// nel filtro «Assenti», e lì solo loro.
func (w *Window) matches(mode, i int) bool {
	f, m := w.filters[mode], w.markOf(i)
	return m.absent == f.absent && f.match(w.hosts[i], m)
}

// ---------------------------------------------------------------- anteprima

func (w *Window) buildPreview() gtk.Widgetter {
	w.previewBox = gtk.NewBox(gtk.OrientationVertical, 0)
	w.previewBox.AddCSSClass("preview")
	w.previewBox.SetHExpand(true)
	return w.previewBox
}

func (w *Window) clearPreview() {
	for c := w.previewBox.FirstChild(); c != nil; c = w.previewBox.FirstChild() {
		w.previewBox.Remove(c)
	}
	w.previewIcons = nil
}

func (w *Window) showEmptyPreview() {
	w.clearPreview()
	head := gtk.NewBox(gtk.OrientationHorizontal, 8)
	head.AddCSSClass("preview-header")
	t := gtk.NewLabel(tr("Dettagli"))
	t.AddCSSClass("title")
	t.SetXAlign(0)
	head.Append(t)
	w.previewBox.Append(head)

	box := gtk.NewBox(gtk.OrientationVertical, 6)
	box.SetVExpand(true)
	box.SetVAlign(gtk.AlignCenter)
	logo := w.addIcon(&w.previewIcons, logoIcon, "accent").img
	logo.AddCSSClass("empty-logo")
	box.Append(logo)
	big := gtk.NewLabel("MonoNetScan")
	big.AddCSSClass("empty-big")
	box.Append(big)
	msg := tr("Seleziona un dispositivo per vederne porte e servizi")
	switch {
	case len(w.hosts) == 0 && w.cancel != nil:
		msg = tr("Ricerca dei dispositivi in corso…")
	case len(w.hosts) == 0:
		msg = tr("Nessun dispositivo · Ctrl+R per scansionare")
	}
	l := gtk.NewLabel(msg)
	l.AddCSSClass("empty")
	box.Append(l)
	w.previewBox.Append(box)
}

func (w *Window) showHost(i int) {
	if i < 0 || i >= len(w.hosts) {
		w.showEmptyPreview()
		return
	}
	h := w.hosts[i]
	w.clearPreview()

	// Intestazione
	head := gtk.NewBox(gtk.OrientationHorizontal, 8)
	head.AddCSSClass("preview-header")
	devIcon := w.addIcon(&w.previewIcons, deviceIcon(h), "accent").img
	devIcon.AddCSSClass("dev-icon")
	head.Append(devIcon)
	t := gtk.NewLabel(nameOr(h))
	t.AddCSSClass("title")
	t.SetHExpand(true)
	t.SetXAlign(0)
	t.SetSelectable(true)
	t.SetEllipsize(pango.EllipsizeEnd)
	head.Append(t)
	m := w.markOf(i)
	if url := webURL(h); url != "" && !m.absent {
		b := gtk.NewButton()
		bb := gtk.NewBox(gtk.OrientationHorizontal, 6)
		bb.Append(w.addIcon(&w.previewIcons, "external-link", "accent").img)
		bb.Append(gtk.NewLabel(tr("Apri nel browser")))
		b.SetChild(bb)
		b.AddCSSClass("flat")
		b.ConnectClicked(func() { w.openURL(url) })
		head.Append(b)
	}
	w.appendHostActions(head, i)
	w.previewBox.Append(head)
	if note := historyNote(m); note != "" {
		l := gtk.NewLabel(note)
		l.AddCSSClass("history-note")
		if m.absent {
			l.AddCSSClass("absent")
		}
		l.SetXAlign(0)
		l.SetWrap(true)
		w.previewBox.Append(l)
	}

	// Metadati
	meta := gtk.NewGrid()
	meta.AddCSSClass("meta")
	meta.SetColumnHomogeneous(true)
	meta.SetRowSpacing(2)
	meta.SetColumnSpacing(16)
	// Con un nome dato dall'utente, il titolo mostra quello: il nome di
	// rete resta visibile qui.
	netName := orDash(h.Hostname)
	fields := [][2]string{
		{tr("INDIRIZZO IP"), h.IP},
		{"MAC", orDash(h.MAC)},
		{tr("PRODUTTORE"), orDash(h.Vendor)},
		{tr("TIPO"), kindLabel(deviceKind(h))},
		{tr("MODELLO"), orDash(h.Model)},
		{tr("NOME DI RETE"), netName},
	}
	// Tre colonne su due righe; i valori lunghi vanno a capo invece di
	// essere tagliati.
	const cols = 3
	for n, f := range fields {
		c, r := n%cols, (n/cols)*2
		k := gtk.NewLabel(f[0])
		k.AddCSSClass("meta-key")
		k.SetXAlign(0)
		if r > 0 {
			k.SetMarginTop(8)
		}
		v := gtk.NewLabel(f[1])
		v.AddCSSClass("meta-value")
		v.SetXAlign(0)
		v.SetYAlign(0)
		v.SetSelectable(true)
		v.SetWrap(true)
		v.SetWrapMode(pango.WrapWordChar)
		v.SetMaxWidthChars(28)
		meta.Attach(k, c, r, 1, 1)
		meta.Attach(v, c, r+1, 1, 1)
	}
	w.previewBox.Append(meta)

	// Tabella porte, nello stile dell'anteprima codice di Strata
	g := gtk.NewGrid()
	g.AddCSSClass("ports-table")
	g.SetColumnSpacing(24)
	g.SetRowSpacing(3)
	switch {
	case !h.Scanned:
		g.Attach(emptyLabel(tr("Scansione delle porte in corso…")), 0, 0, 1, 1)
	case h.Err != nil:
		g.Attach(emptyLabel(trf("Errore: %s", h.Err)), 0, 0, 1, 1)
	case len(h.Ports) == 0:
		g.Attach(emptyLabel(tr("Nessuna porta aperta tra quelle scansionate")), 0, 0, 1, 1)
	default:
		opened := map[string]bool{}
		for _, p := range m.opened {
			opened[p] = true
		}
		for c, title := range []string{"#", tr("PORTA"), "PROTO", tr("SERVIZIO"), tr("VERSIONE")} {
			l := gtk.NewLabel(title)
			l.AddCSSClass("ports-head")
			l.SetXAlign(0)
			if c == 0 {
				l.SetXAlign(1) // il progressivo è allineato a destra, come i numeri
			}
			g.Attach(l, c, 0, 1, 1)
		}
		for r, p := range h.Ports {
			cells := []struct{ text, class string }{
				{strconv.Itoa(r + 1), "lineno"},
				{fmt.Sprint(p.Number), "port"},
				{p.Proto, "proto"},
				{orDash(p.Service), "service"},
				{p.Version, "version"},
			}
			for c, cell := range cells {
				l := gtk.NewLabel(cell.text)
				l.AddCSSClass(cell.class)
				l.SetXAlign(0)
				if c == 0 {
					l.SetXAlign(1)
				}
				l.SetSelectable(c > 0)
				if c == 4 {
					l.SetHExpand(true)
					l.SetEllipsize(pango.EllipsizeEnd)
					l.SetTooltipText(cell.text)
				}
				g.Attach(l, c, r+1, 1, 1)
			}
			// Una porta aperta dopo la scansione precedente.
			if opened[history.PortName(p)] {
				l := gtk.NewLabel(tr("nuova"))
				l.AddCSSClass("badge")
				l.AddCSSClass("flag")
				g.Attach(l, 5, r+1, 1, 1)
			}
		}
	}
	// Le porte chiuse non sono più nella tabella: si elencano sotto.
	if len(m.closed) > 0 && h.Scanned && h.Err == nil {
		l := emptyLabel(trf("Chiuse rispetto alla scansione precedente: %s", strings.Join(m.closed, ", ")))
		l.SetWrap(true)
		g.Attach(l, 0, len(h.Ports)+2, 6, 1)
	}
	sw := gtk.NewScrolledWindow()
	sw.SetVExpand(true)
	sw.SetChild(g)
	w.previewBox.Append(sw)
}

// ---------------------------------------------------------------- footer

func (w *Window) buildFooter() gtk.Widgetter {
	f := gtk.NewBox(gtk.OrientationHorizontal, 0)
	f.AddCSSClass("footer")
	hints := [][2]string{
		{"Ctrl+R", tr("Scansiona")},
		{"Esc", tr("Interrompi")},
		{"↑↓", tr("Naviga")},
		{"Ctrl+F", tr("Filtra")},
		{"Ctrl+E", tr("Esporta")},
		{"Ctrl+B", "Sidebar"},
	}
	for _, h := range hints {
		k := gtk.NewLabel(h[0] + " ")
		k.AddCSSClass("key")
		f.Append(k)
		d := gtk.NewLabel(h[1])
		d.AddCSSClass("hint")
		f.Append(d)
	}
	spacer := gtk.NewBox(gtk.OrientationHorizontal, 0)
	spacer.SetHExpand(true)
	f.Append(spacer)

	w.status = gtk.NewLabel(tr("Pronto"))
	w.status.AddCSSClass("status")
	// Un messaggio lungo si accorcia invece di allargare la finestra; per
	// intero resta nel suggerimento.
	w.status.SetEllipsize(pango.EllipsizeEnd)
	w.status.SetMarginEnd(10)
	f.Append(w.status)

	w.progress = gtk.NewProgressBar()
	w.progress.SetSizeRequest(160, -1)
	w.progress.SetVAlign(gtk.AlignCenter)
	w.progress.SetVisible(false)
	f.Append(w.progress)
	return f
}

func (w *Window) setStatus(msg string, warn bool) {
	w.status.SetText(msg)
	w.status.SetTooltipText(msg)
	if warn {
		w.status.AddCSSClass("warn")
	} else {
		w.status.RemoveCSSClass("warn")
	}
}

// ---------------------------------------------------------------- tastiera

func (w *Window) setupKeys() {
	kc := gtk.NewEventControllerKey()
	kc.SetPropagationPhase(gtk.PhaseCapture)
	kc.ConnectKeyPressed(func(keyval, _ uint, state gdk.ModifierType) bool {
		ctrl := state&gdk.ControlMask != 0
		switch {
		case ctrl && (keyval == gdk.KEY_r || keyval == gdk.KEY_R):
			w.toggleScan()
		case ctrl && (keyval == gdk.KEY_f || keyval == gdk.KEY_F):
			w.toggleSearch()
		case ctrl && (keyval == gdk.KEY_e || keyval == gdk.KEY_E):
			w.export()
		case ctrl && (keyval == gdk.KEY_b || keyval == gdk.KEY_B):
			w.toggleSidebar()
		case keyval == gdk.KEY_Escape:
			if w.cancel != nil {
				w.stopScan()
			} else if w.filterBar.Visible() {
				w.toggleSearch()
			} else {
				return false
			}
		default:
			return false
		}
		return true
	})
	w.win.AddController(kc)
}

func (w *Window) toggleSidebar() { w.sidebar.SetVisible(!w.sidebar.Visible()) }

func (w *Window) toggleSearch() {
	show := !w.filterBar.Visible()
	w.filterBar.SetVisible(show)
	if show {
		w.searchEntry.GrabFocus()
	} else {
		w.searchEntry.SetText("")
		w.hostList.InvalidateFilter()
	}
}

// ---------------------------------------------------------------- scansione

func (w *Window) initNetwork() {
	subnet, iface, err := scanner.DetectSubnet()
	if err != nil {
		w.setStatus(trf("Rete non rilevata: %s", err), true)
	}
	w.subnetEntry.SetText(subnet)
	w.ifaceLabel.SetText(orDash(iface))
	w.subnetLabel.SetText(orDash(subnet))
	if !scanner.NmapAvailable() {
		w.setStatus(trf("nmap non installato: %s", scanner.InstallHint("nmap")), true)
		w.scanBtn.SetSensitive(false)
	}
	w.updateCrumbs()
}

func (w *Window) updateCrumbs() {
	parts := []string{"~", tr("rete"), glib.MarkupEscapeText(orDash(strings.TrimSpace(w.subnetEntry.Text())))}
	if w.filterMode != filterAll {
		parts = append(parts, w.filters[w.filterMode].crumb)
	}
	if w.selected >= 0 && w.selected < len(w.hosts) {
		parts = append(parts, glib.MarkupEscapeText(w.hosts[w.selected].IP))
	}
	last := len(parts) - 1
	parts[last] = fmt.Sprintf(`<span foreground="%s" weight="bold">%s</span>`, themeColors()["text_accent"], parts[last])
	w.crumbs.SetMarkup(strings.Join(parts, "  /  "))
}

func (w *Window) toggleScan() {
	if w.cancel != nil {
		w.stopScan()
		return
	}
	w.startScan()
}

func (w *Window) startScan() {
	opts := w.currentOptions()
	subnet := opts.Subnet
	if subnet == "" {
		w.setStatus(tr("Indica una subnet nelle opzioni"), true)
		return
	}
	w.cancelRescans()

	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.generation++
	gen := w.generation

	w.hostList.RemoveAll()
	w.hosts, w.rows, w.rowIcons, w.done, w.selected = nil, nil, nil, 0, -1
	w.marks, w.scanOpts, w.historyErr = nil, opts, nil
	w.showEmptyPreview()
	w.updateCounts()
	w.subnetLabel.SetText(subnet)
	w.updateCrumbs()
	w.setScanning(true)
	w.setStatus(trf("Ricerca dispositivi in %s…", subnet), false)
	w.progress.SetVisible(true)
	w.progress.Pulse()
	glib.TimeoutAdd(120, func() bool {
		if gen != w.generation || len(w.hosts) > 0 || w.cancel == nil {
			return false
		}
		w.progress.Pulse()
		return true
	})

	cb := scanner.Callbacks{
		OnDiscovered: func(hosts []scanner.Host) {
			glib.IdleAdd(func() {
				if gen == w.generation {
					w.onDiscovered(hosts)
				}
			})
		},
		OnHost: func(i int, h scanner.Host) {
			glib.IdleAdd(func() {
				if gen == w.generation {
					w.onHost(i, h)
				}
			})
		},
	}
	go func() {
		_, err := scanner.Run(ctx, opts, cb)
		glib.IdleAdd(func() {
			if gen == w.generation {
				w.onFinished(err)
			}
		})
	}()
}

func (w *Window) stopScan() {
	if w.cancel != nil {
		w.cancel()
	}
}

func (w *Window) setScanning(on bool) {
	if on {
		w.scanIcon.name, w.scanIcon.color = "square", "red"
		w.scanBtn.SetTooltipText(tr("Interrompi scansione (Esc)"))
		w.scanBtn.AddCSSClass("danger")
	} else {
		w.scanIcon.name, w.scanIcon.color = "play", "accent"
		w.scanBtn.SetTooltipText(tr("Avvia scansione (Ctrl+R)"))
		w.scanBtn.RemoveCSSClass("danger")
	}
	w.scanIcon.redraw(themeColors())
}

func (w *Window) onDiscovered(hosts []scanner.Host) {
	for i := range hosts {
		w.applyAlias(&hosts[i])
	}
	w.hosts = hosts
	for i := range hosts {
		w.appendRow(i)
	}
	w.updateCounts()
	w.updateProgress()
	if len(w.rows) > 0 {
		w.hostList.SelectRow(w.hostList.RowAtIndex(0)) // la prima nell'ordine scelto
	} else {
		w.showEmptyPreview()
	}
}

func (w *Window) onHost(i int, h scanner.Host) {
	if i < 0 || i >= len(w.hosts) {
		return
	}
	w.applyAlias(&h)
	w.hosts[i] = h
	w.done++
	w.refreshRow(i)
	w.rows[i].row.Changed() // rivaluta il filtro
	if i == w.selected {
		w.showHost(i)
	}
	w.updateCounts()
	w.updateProgress()
}

func (w *Window) onFinished(err error) {
	w.cancel = nil
	w.setScanning(false)
	w.progress.SetVisible(false)
	for i := range w.rows {
		if !w.hosts[i].Scanned {
			w.rows[i].setBusy(false)
			w.rows[i].badge.SetText("—")
		}
	}
	switch {
	case err == context.Canceled:
		w.setStatus(trf("Interrotta · %d/%d dispositivi analizzati", w.done, len(w.hosts)), true)
	case err != nil:
		w.setStatus(err.Error(), true)
		w.notify(tr("Scansione non riuscita"), err.Error())
	default:
		summary, diff := w.recordScan()
		msg := trf("Completata · %d dispositivi · %d porte aperte", len(w.hosts), w.totalPorts()) + summary
		for i := range w.rows {
			w.refreshRow(i) // i segni «nuovo» e «cambiato»
			w.rows[i].row.Changed()
		}
		w.addAbsentRows(diff)
		if w.historyErr != nil {
			w.setStatus(msg+" · "+trf("storico non aggiornato: %s", w.historyErr), true)
		} else {
			w.setStatus(msg, false)
		}
		w.notify(tr("Scansione completata"), msg)
	}
	// Ridisegna i dettagli: la riscansione del singolo dispositivo, spenta
	// durante la scansione, ora è disponibile.
	if w.selected < 0 {
		w.showEmptyPreview()
	} else {
		w.showHost(w.selected)
	}
}

func (w *Window) updateProgress() {
	if len(w.hosts) == 0 {
		return
	}
	w.progress.SetFraction(float64(w.done) / float64(len(w.hosts)))
	w.setStatus(trf("Scansione porte · %d/%d", w.done, len(w.hosts)), false)
}

func (w *Window) totalPorts() int {
	n := 0
	for _, h := range w.presentHosts() {
		n += len(h.Ports)
	}
	return n
}

func (w *Window) updateCounts() {
	for mode, count := range w.filterCounts {
		n := 0
		for i := range w.hosts {
			if w.matches(mode, i) {
				n++
			}
		}
		if len(w.hosts) == 0 {
			count.SetText("")
		} else {
			count.SetText(strconv.Itoa(n))
		}
		// In cima all'elenco: quanti dispositivi mostra il filtro scelto.
		if mode == w.filterMode {
			if len(w.hosts) == 0 {
				w.colCount.SetText("")
			} else {
				w.colCount.SetText(fmt.Sprintf("%d host", n))
			}
		}
	}
}

// ---------------------------------------------------------------- export

func (w *Window) export() {
	if len(w.hosts) == 0 {
		w.setStatus(tr("Niente da esportare: esegui prima una scansione"), true)
		return
	}
	// Il report descrive questa scansione: senza i dispositivi assenti.
	hosts := append([]scanner.Host(nil), w.presentHosts()...)
	dlg := gtk.NewFileDialog()
	dlg.SetTitle(tr("Esporta report (.csv oppure .txt)"))
	dlg.SetInitialName(tr("scansione-rete.csv"))
	dlg.Save(context.Background(), &w.win.Window, func(res gio.AsyncResulter) {
		f, err := dlg.SaveFinish(res)
		if err != nil || f == nil {
			return // annullato
		}
		path := f.Path()
		var buf bytes.Buffer
		if strings.HasSuffix(strings.ToLower(path), ".csv") {
			err = scanner.WriteCSV(&buf, hosts)
		} else {
			err = scanner.WriteText(&buf, hosts)
		}
		if err == nil {
			// Scrittura sicura: un report esistente non resta mai a metà.
			err = fileutil.WriteAtomic(path, buf.Bytes(), 0o644)
		}
		if err != nil {
			w.setStatus(trf("Errore esportazione: %s", err), true)
			return
		}
		w.setStatus(trf("Report salvato in %s", path), false)
	})
}

// ---------------------------------------------------------------- utilità

// iconButton crea un pulsante d'azione con un'icona Lucide nel colore
// d'accento, come nella barra di MonoISO; l'icona va in list (vedi addIcon).
func (w *Window) iconButton(list *[]*icon, name, tooltip string, onClick func()) *gtk.Button {
	return buttonWithIcon(w.addIcon(list, name, "accent"), tooltip, onClick)
}

// buttonWithIcon crea un pulsante d'azione con un'icona già creata.
func buttonWithIcon(i *icon, tooltip string, onClick func()) *gtk.Button {
	b := gtk.NewButton()
	b.SetChild(i.img)
	b.SetTooltipText(tooltip)
	b.AddCSSClass("azione")
	b.ConnectClicked(onClick)
	return b
}

// addIcon crea un'icona e la registra in list, perché themeChanged la
// ridisegni: w.icons per quelle permanenti (barra, pannello), w.rowIcons
// per quelle delle righe e w.previewIcons per quelle dei dettagli, che
// vengono svuotati insieme alle righe e al pannello.
func (w *Window) addIcon(list *[]*icon, name, color string) *icon {
	i := newIcon(name, color)
	*list = append(*list, i)
	return i
}

// themeChanged ridisegna ciò che il CSS non copre: le icone Lucide e il
// colore dell'ultimo elemento del percorso.
func (w *Window) themeChanged() {
	colors := themeColors()
	for _, list := range [][]*icon{w.icons, w.rowIcons, w.previewIcons} {
		for _, i := range list {
			i.redraw(colors)
		}
	}
	w.updateCrumbs()
}

func sectionTitle(t string) *gtk.Label {
	l := gtk.NewLabel(t)
	l.AddCSSClass("section-title")
	l.SetXAlign(0)
	return l
}

func emptyLabel(t string) *gtk.Label {
	l := gtk.NewLabel(t)
	l.AddCSSClass("empty")
	l.SetXAlign(0)
	return l
}

func nameOr(h scanner.Host) string {
	if h.Alias != "" {
		return h.Alias
	}
	if h.Hostname != "" {
		return h.Hostname
	}
	return tr("(sconosciuto)")
}

// orDash mostra una lineetta al posto di un valore mancante.
func orDash(s string) string { return cmp.Or(s, "—") }

func hasPort(h scanner.Host, ports ...int) bool {
	for _, p := range h.Ports {
		for _, n := range ports {
			if p.Number == n {
				return true
			}
		}
	}
	return false
}

// rowHost restituisce l'indice in w.hosts dell'host mostrato dalla riga:
// con l'ordinamento la posizione della riga non coincide più con l'indice,
// che è scritto nel nome della riga quando la si crea.
func rowHost(r *gtk.ListBoxRow) int {
	i, err := strconv.Atoi(r.Name())
	if err != nil {
		return -1
	}
	return i
}

// compareRows ordina le righe secondo w.sortMode; a parità, per IP.
func (w *Window) compareRows(a, b *gtk.ListBoxRow) int {
	i, j := rowHost(a), rowHost(b)
	if i < 0 || j < 0 || i >= len(w.hosts) || j >= len(w.hosts) {
		return 0
	}
	return compareHosts(w.hosts[i], w.hosts[j], w.sortMode)
}

// compareHosts confronta due host: per nome (quelli senza nome in fondo),
// per numero di porte (prima chi ne ha di più, in fondo chi è ancora in
// analisi) o per indirizzo IP.
func compareHosts(a, b scanner.Host, mode int) int {
	switch mode {
	case sortByName:
		// Il nome dato dall'utente prevale su quello di rete, come nell'elenco.
		na := strings.ToLower(cmp.Or(a.Alias, a.Hostname))
		nb := strings.ToLower(cmp.Or(b.Alias, b.Hostname))
		switch {
		case na == "" && nb != "":
			return 1
		case na != "" && nb == "":
			return -1
		case na != nb:
			return strings.Compare(na, nb)
		}
	case sortByPorts:
		pa, pb := len(a.Ports), len(b.Ports)
		if !a.Scanned {
			pa = -1
		}
		if !b.Scanned {
			pb = -1
		}
		if pa != pb {
			return pb - pa
		}
	}
	return scanner.CompareIP(a.IP, b.IP)
}

// notify avvisa con una notifica del desktop, solo se la finestra non è in
// primo piano: chi la sta guardando vede già la barra di stato.
func (w *Window) notify(title, body string) {
	if w.win.IsActive() {
		return
	}
	n := gio.NewNotification(title)
	n.SetBody(body)
	n.SetIcon(gio.NewThemedIcon(AppID))
	n.SetDefaultAction("app.show")
	w.app.SendNotification("scan", n)
}

// kind è il tipo di dispositivo stimato.
type kind int

const (
	kindUnknown kind = iota // non ancora analizzato
	kindRouter
	kindPrinter
	kindTV
	kindMediaServer
	kindWindows
	kindNAS
	kindFileShare
	kindServer
	kindCamera
	kindWeb
	kindNoServices
	kindOther
)

// deviceKind stima il tipo di dispositivo dalle porte aperte e da ciò che
// dichiara via UPnP.
func deviceKind(h scanner.Host) kind {
	switch {
	case !h.Scanned:
		return kindUnknown
	// Il tipo dichiarato via UPnP vale più di quello dedotto dalle porte.
	case h.UPnPType == "InternetGatewayDevice" || h.UPnPType == "WANDevice":
		return kindRouter
	case h.UPnPType == "Printer":
		return kindPrinter
	case h.UPnPType == "MediaRenderer":
		return kindTV
	case h.UPnPType == "MediaServer":
		return kindMediaServer
	case hasPort(h, 53) && hasPort(h, 80, 443):
		return kindRouter
	case hasPort(h, 631, 9100, 515):
		return kindPrinter
	case hasPort(h, 3389, 135):
		return kindWindows
	case hasPort(h, 445, 139) && hasPort(h, 22):
		return kindNAS
	case hasPort(h, 445, 139):
		return kindFileShare
	case hasPort(h, 22):
		return kindServer
	case hasPort(h, 554, 8554):
		return kindCamera
	case hasPort(h, 80, 443, 8080, 8443):
		return kindWeb
	case len(h.Ports) == 0:
		return kindNoServices
	}
	return kindOther
}

// kindLabel è il nome del tipo mostrato nei dettagli.
func kindLabel(k kind) string {
	switch k {
	case kindRouter:
		return tr("Router / gateway")
	case kindPrinter:
		return tr("Stampante")
	case kindTV:
		return tr("TV / lettore multimediale")
	case kindMediaServer:
		return tr("Server multimediale")
	case kindWindows:
		return tr("PC Windows")
	case kindNAS:
		return tr("NAS / server")
	case kindFileShare:
		return tr("Condivisione file")
	case kindServer:
		return tr("Server / Linux")
	case kindCamera:
		return tr("Videocamera")
	case kindWeb:
		return tr("Dispositivo web")
	case kindNoServices:
		return tr("Nessun servizio esposto")
	case kindOther:
		return tr("Altro")
	}
	return "—"
}

// deviceIcon restituisce il nome dell'icona Lucide adatta al dispositivo.
func deviceIcon(h scanner.Host) string {
	switch deviceKind(h) {
	case kindRouter:
		return "router"
	case kindPrinter:
		return "printer"
	case kindWindows:
		return "monitor"
	case kindNAS, kindServer, kindMediaServer:
		return "server"
	case kindTV:
		return "tv"
	case kindFileShare:
		return "folder-open"
	case kindCamera:
		return "cctv"
	case kindWeb:
		return "globe"
	}
	return "network"
}

// portsLabel: "1 porta", "3 porte".
func portsLabel(n int) string {
	if n == 1 {
		return tr("1 porta")
	}
	return trf("%d porte", n)
}

func webURL(h scanner.Host) string {
	for _, p := range h.Ports {
		switch {
		case p.Number == 443 || p.Number == 8443 || p.Service == "https" || strings.Contains(p.Service, "ssl/http"):
			return fmt.Sprintf("https://%s:%d", h.IP, p.Number)
		case p.Number == 80 || p.Number == 8080 || p.Service == "http" || p.Service == "http-proxy":
			return fmt.Sprintf("http://%s:%d", h.IP, p.Number)
		}
	}
	return ""
}
