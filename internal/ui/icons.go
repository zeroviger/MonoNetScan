/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

import (
	"embed"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"mononetscan/internal/fileutil"
)

// Icone Lucide (https://lucide.dev, licenza ISC in icons/LICENSE), le stesse
// di Strata e MonoISO. Sono disegnate a contorno: GTK, ricolorandole come
// simboliche, le riempirebbe. Il colore del tema viene quindi scritto
// nell'SVG al posto di currentColor e GTK le disegna così come sono.
//
//go:embed icons/*.svg
var iconFiles embed.FS

// icon è un'immagine Lucide con il nome del colore del tema che usa;
// redraw la ridisegna quando il tema cambia.
type icon struct {
	img   *gtk.Image
	name  string
	color string
}

// newIcon crea un'icona e la disegna con i colori del tema attivo.
func newIcon(name, color string) *icon {
	i := &icon{img: gtk.NewImage(), name: name, color: color}
	i.redraw(themeColors())
	return i
}

// set cambia disegno all'icona, mantenendone il colore.
func (i *icon) set(name string) {
	if name != i.name {
		i.name = name
		i.redraw(themeColors())
	}
}

func (i *icon) redraw(colors map[string]string) {
	p, err := iconFile(i.name, colors[i.color])
	if err != nil {
		i.img.SetFromIconName("image-missing-symbolic")
		return
	}
	i.img.SetFromGIcon(gio.NewFileIcon(gio.NewFileForPath(p)))
}

// iconPaths ricorda il file già pronto per ogni icona e colore: senza,
// ogni icona disegnata (ogni riga, ogni pannello dei dettagli) rileggerebbe
// l'SVG, ne ricalcolerebbe l'impronta e controllerebbe il file su disco.
// Le icone si disegnano solo dal thread di GTK, ma il lucchetto rende la
// mappa sicura anche se un giorno non fosse più così.
var (
	iconPathsMu sync.Mutex
	iconPaths   = map[[2]string]string{}
)

// iconFile restituisce il percorso dell'icona colorata, scrivendola nella
// cache la prima volta.
func iconFile(name, color string) (string, error) {
	k := [2]string{name, color}
	iconPathsMu.Lock()
	defer iconPathsMu.Unlock()
	if p, ok := iconPaths[k]; ok {
		return p, nil
	}
	p, err := writeIconFile(name, color)
	if err == nil {
		iconPaths[k] = p
	}
	return p, err
}

// writeIconFile scrive (una volta sola per disegno e colore) l'icona
// colorata nella cache su disco e ne restituisce il percorso.
func writeIconFile(name, color string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	svg, key, err := iconSource(name)
	if err != nil {
		return "", err
	}
	tag := strings.TrimPrefix(color, "#")
	p := filepath.Join(cache, "mononetscan", "icons", key+"-"+tag+".svg")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	return p, fileutil.WriteAtomic(p, []byte(strings.ReplaceAll(string(svg), "currentColor", color)), 0o644)
}

// AppID identifica l'app per GTK, il file .desktop e il tema delle icone.
const AppID = "it.solla.mononetscan"

// logoIcon è il nome con cui si chiede a newIcon il logo dell'app,
// ricolorato col tema come le icone Lucide.
const logoIcon = "logo"

// logoColor è il colore del tratto in it.solla.mononetscan.svg: nella barra
// del titolo viene sostituito con quello del tema (vedi TestLogoColor).
const logoColor = "#ff9e64"

// appSVG è l'icona dell'app, la stessa che l'installazione copia nel tema
// hicolor. Il file è nella radice del progetto, dove go:embed di questo
// pacchetto non arriva: lo incorpora main.go e lo passa a SetAppIcon.
var appSVG []byte

// SetAppIcon imposta l'icona dell'app e la rende disponibile a GTK anche
// quando non è installata (lanciando il programma dalla cartella del
// progetto). Va chiamata dopo l'avvio di GTK, prima di creare la finestra.
func SetAppIcon(svg []byte) {
	appSVG = svg
	cache, err := os.UserCacheDir()
	if err != nil || len(svg) == 0 {
		return
	}
	dir := filepath.Join(cache, "mononetscan", "app")
	p := filepath.Join(dir, AppID+".svg")
	if cur, err := os.ReadFile(p); err != nil || string(cur) != string(svg) {
		if os.MkdirAll(dir, 0o755) != nil || fileutil.WriteAtomic(p, svg, 0o644) != nil {
			return
		}
	}
	gtk.IconThemeGetForDisplay(gdk.DisplayGetDefault()).AddSearchPath(dir)
}

// iconSource restituisce l'SVG di un'icona, con currentColor al posto del
// colore, e la chiave del file nella cache, che contiene un riassunto
// dell'SVG: cambiando il disegno, la cache si rinnova.
func iconSource(name string) ([]byte, string, error) {
	if name != logoIcon {
		svg, err := iconFiles.ReadFile("icons/" + name + ".svg")
		// Un riassunto del disegno nella chiave: aggiornando le icone
		// Lucide, la cache non mostra più quelle vecchie.
		return svg, fmt.Sprintf("%s-%08x", name, crc32.ChecksumIEEE(svg)), err
	}
	if len(appSVG) == 0 {
		return nil, "", errors.New("icona dell'app mancante")
	}
	svg := strings.ReplaceAll(string(appSVG), logoColor, "currentColor")
	return []byte(svg), fmt.Sprintf("logo-%08x", crc32.ChecksumIEEE(appSVG)), nil
}
