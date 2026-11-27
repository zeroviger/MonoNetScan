/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

// Tema come in MonoISO: i colori vengono letti dal tema Omarchy attivo
// (colors.toml, Tokyo Night se manca), la dimensione del testo da Strata,
// e il CSS viene ricaricato da solo quando l'utente cambia tema.

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// Colori di riserva (Tokyo Night) se il tema Omarchy non è leggibile.
var defaultColors = map[string]string{
	"background":         "#1a1b26",
	"dark_background":    "#16161e",
	"lighter_background": "#292e42",
	"selection":          "#283457",
	"foreground":         "#c0caf5",
	"muted":              "#565f89",
	"accent":             "#7aa2f7",
	"red":                "#f7768e",
	"orange":             "#ff9e64",
	"yellow":             "#e0af68",
	"green":              "#9ece6a",
	"cyan":               "#7dcfff",
	"blue":               "#2ac3de",
	"magenta":            "#bb9af7",
}

// Lo stile usa solo colori con nome: i valori vengono definiti con
// @define-color dal tema attivo (cssWithTheme).
//
//go:embed style.css
var styleCSS string

// themeDir è la cartella del tema Omarchy attivo. omarchy-theme-set scrive
// theme.name per ultimo, dopo aver sostituito la cartella del tema.
func themeDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "omarchy", "current")
}

// Tenuti in una variabile globale perché il garbage collector non li
// distrugga: finché esistono, GTK continua a segnalare le modifiche.
var monitors []*gio.FileMonitor

// loadCSS applica lo stile e lo ricarica quando cambiano tema o dimensione
// del testo; poi chiama changed per ciò che il CSS non copre (le icone).
func loadCSS(changed func()) {
	provider := gtk.NewCSSProvider()
	current := cssWithTheme()
	provider.LoadFromString(current)
	gtk.StyleContextAddProviderForDisplay(
		gdk.DisplayGetDefault(), provider,
		gtk.STYLE_PROVIDER_PRIORITY_APPLICATION,
	)

	// Ricarica solo se il CSS è cambiato davvero: Strata riscrive
	// settings.toml anche per impostazioni che qui non contano.
	reload := func() {
		activeColors = readThemeColors()
		if css := cssWithTheme(); css != current {
			current = css
			provider.LoadFromString(css)
			changed()
		}
	}
	watch(filepath.Join(themeDir(), "theme.name"), reload)
	config, _ := os.UserConfigDir()
	watch(filepath.Join(config, "strata", "settings.toml"), reload)
}

// watch chiama f ogni volta che il file viene scritto o sostituito.
func watch(path string, f func()) {
	m, err := gio.NewFileForPath(path).MonitorFile(context.Background(), gio.FileMonitorNone)
	if err != nil {
		return
	}
	fm := gio.BaseFileMonitor(m)
	fm.ConnectChanged(func(_, _ gio.Filer, ev gio.FileMonitorEvent) {
		if ev == gio.FileMonitorEventChangesDoneHint || ev == gio.FileMonitorEventCreated {
			f()
		}
	})
	monitors = append(monitors, fm)
}

// Dimensione del testo in pixel se Strata non è configurato.
const defaultTextSize = 14

// cssWithTheme antepone al CSS le definizioni dei colori del tema attivo e
// la dimensione del testo scelta in Strata.
func cssWithTheme() string {
	colors := themeColors()
	names := make([]string, 0, len(colors))
	for n := range colors {
		names = append(names, n)
	}
	// Ordine fisso: lo stesso tema produce sempre lo stesso CSS.
	sort.Strings(names)

	var sb strings.Builder
	for _, n := range names {
		fmt.Fprintf(&sb, "@define-color %s %s;\n", n, colors[n])
	}
	fmt.Fprintf(&sb, "window { font-size: %dpx; }\n", textSize())
	sb.WriteString(styleCSS)
	return sb.String()
}

// Colori del tema attivo, riletti solo quando loadCSS nota un cambio di tema.
var activeColors map[string]string

// themeColors restituisce i colori del tema attivo. La mappa è condivisa:
// va solo letta.
func themeColors() map[string]string {
	if activeColors == nil {
		activeColors = readThemeColors()
	}
	return activeColors
}

// readThemeColors legge i colori del tema Omarchy attivo, con la palette
// di riserva per quelli mancanti o non validi.
func readThemeColors() map[string]string {
	theme := readTOML(filepath.Join(themeDir(), "theme", "colors.toml"))
	colors := make(map[string]string, len(defaultColors)+8)
	for name, def := range defaultColors {
		colors[name] = def
		if v := theme[name]; strings.HasPrefix(v, "#") {
			colors[name] = v
		}
	}
	addTextColors(colors)
	return colors
}

// Contrasto minimo del testo con lo sfondo (WCAG AA per il testo normale).
const minContrast = 4.5

// addTextColors aggiunge le versioni leggibili dei colori usati per il
// testo: muted, yellow, red… sono pensati anche per bordi e decorazioni e,
// su un tema chiaro (Catppuccin Latte), si leggono a fatica. Se il
// contrasto con gli sfondi non basta, il colore viene scurito (o schiarito,
// sui temi scuri) quanto serve, senza cambiarne la tinta.
func addTextColors(colors map[string]string) {
	bgs := []string{colors["background"], colors["dark_background"]}
	for name, src := range map[string]string{
		"dim":          "muted",
		"text_warn":    "yellow",
		"text_error":   "red",
		"text_ok":      "green",
		"text_cyan":    "cyan",
		"text_magenta": "magenta",
		"text_accent":  "accent",
	} {
		colors[name] = readable(colors[src], bgs)
	}
}

// readable avvicina il colore al nero (fondo chiaro) o al bianco (fondo
// scuro) a piccoli passi, finché il contrasto con ogni fondo arriva a
// minContrast.
func readable(color string, bgs []string) string {
	c, ok := parseRGB(color)
	if !ok {
		return color
	}
	var lums []float64
	sum := 0.0
	for _, b := range bgs {
		if v, ok := parseRGB(b); ok {
			lums = append(lums, luminance(v))
			sum += luminance(v)
		}
	}
	if len(lums) == 0 {
		return color
	}
	target := [3]float64{255, 255, 255}
	if sum/float64(len(lums)) > 0.18 {
		target = [3]float64{}
	}
	// Il contrasto si misura sul colore arrotondato a #rrggbb, quello che
	// finisce davvero nel CSS.
	enough := func(c [3]float64) bool {
		for i := range c {
			c[i] = math.Round(c[i])
		}
		for _, l := range lums {
			if contrast(luminance(c), l) < minContrast {
				return false
			}
		}
		return true
	}
	for step := 0; step < 20 && !enough(c); step++ {
		for i := range c {
			c[i] += (target[i] - c[i]) * 0.1
		}
	}
	return fmt.Sprintf("#%02x%02x%02x", int(c[0]+0.5), int(c[1]+0.5), int(c[2]+0.5))
}

// parseRGB legge un colore #rrggbb.
func parseRGB(s string) ([3]float64, bool) {
	var r, g, b int
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, false
	}
	if _, err := fmt.Sscanf(s[1:], "%02x%02x%02x", &r, &g, &b); err != nil {
		return [3]float64{}, false
	}
	return [3]float64{float64(r), float64(g), float64(b)}, true
}

// luminance è la luminanza relativa secondo WCAG 2.
func luminance(c [3]float64) float64 {
	var l [3]float64
	for i, v := range c {
		v /= 255
		if v <= 0.03928 {
			l[i] = v / 12.92
		} else {
			l[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

func contrast(a, b float64) float64 {
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

// textSize usa lo stesso text_size di Strata (Settings → Appearance).
func textSize() int {
	config, _ := os.UserConfigDir()
	s := readTOML(filepath.Join(config, "strata", "settings.toml"))
	if n, err := strconv.Atoi(s["text_size"]); err == nil && n >= 8 && n <= 40 {
		return n
	}
	return defaultTextSize
}

// readTOML legge le righe `chiave = valore` di un file TOML semplice.
func readTOML(path string) map[string]string {
	values := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return values
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, val, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		values[strings.TrimSpace(key)] = tomlValue(val)
	}
	return values
}

// tomlValue estrae il valore di una riga, senza virgolette e senza commento
// finale: `"#c0caf5"  # blu` → "#c0caf5". Il # di un colore tra virgolette
// non è un commento.
func tomlValue(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, `"`) || strings.HasPrefix(v, "'") {
		if end := strings.IndexByte(v[1:], v[0]); end >= 0 {
			return v[1 : 1+end]
		}
		return strings.Trim(v, `"'`)
	}
	if i := strings.IndexByte(v, '#'); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}
