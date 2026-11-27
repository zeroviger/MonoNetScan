// SPDX-License-Identifier: GPL-3.0-or-later
//
// MonoNetScan, elenca i dispositivi della rete locale con porte e servizi.
// Generatore del manuale ripreso da MonoISO, dello stesso autore.
// Copyright (C) 2026 Giuseppe Solla (zeroviger)
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

// Genera il manuale utente in PDF dal Markdown: goldmark lo converte in
// HTML, questo programma aggiunge copertina, indice, figure e stile di
// stampa, e Chromium (senza interfaccia) lo stampa in A4.
//
// È un modulo a parte per non aggiungere goldmark alle dipendenze di
// mononetscan. Uso, dalla cartella docs/pdf (o make manuale):
//
//	go run . -md ../manuale-utente.md -pdf ../manuale-utente.pdf
package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"html"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

//go:embed stampa.css
var stile string

//go:embed modello.html
var modello string

func main() {
	md := flag.String("md", "../manuale-utente.md", "manuale in Markdown")
	pdf := flag.String("pdf", "../manuale-utente.pdf", "PDF da scrivere")
	logo := flag.String("logo", "../../it.solla.mononetscan.svg", "logo per la copertina")
	versione := flag.String("versione", "", "versione descritta; vuota finché non c'è un rilascio")
	data := flag.String("data", meseCorrente(), "data in copertina (es. novembre 2026)")
	sottotitolo := flag.String("sottotitolo", "Manuale utente", "sottotitolo in copertina e nell'intestazione delle pagine")
	descrizione := flag.String("descrizione", "Chi c'è nella tua rete:\ndispositivi, nomi, porte aperte e servizi", "descrizione in copertina (\\n va a capo)")
	chromium := flag.String("chromium", "chromium", "eseguibile di Chromium")
	conservaHTML := flag.String("html", "", "se indicato, salva qui anche l'HTML generato")
	flag.Parse()

	sorgente, err := os.ReadFile(*md)
	if err != nil {
		log.Fatal(err)
	}
	svg, err := os.ReadFile(*logo)
	if err != nil {
		log.Fatal(err)
	}

	corpo, err := converti(sorgente)
	if err != nil {
		log.Fatal(err)
	}
	indice := costruisciIndice(corpo)
	// Quello che precede il primo capitolo va sulla pagina dell'indice:
	// da solo occuperebbe una pagina quasi vuota.
	// Se non c'è (il manuale tecnico la tiene solo nel Markdown), niente
	// riquadro.
	intro := ""
	if i := strings.Index(corpo, "<h2"); i > 0 {
		intro, corpo = corpo[:i], corpo[i:]
	}
	if strings.TrimSpace(intro) != "" {
		intro = "<div class=\"intro\">\n" + intro + "\n</div>"
	}

	cartellaMD, err := filepath.Abs(filepath.Dir(*md))
	if err != nil {
		log.Fatal(err)
	}
	pagina := strings.NewReplacer(
		"{{BASE}}", "file://"+filepath.ToSlash(cartellaMD)+"/",
		"{{STILE}}", stile,
		"{{LOGO}}", string(svg),
		"{{EDIZIONE}}", html.EscapeString(edizione(*versione, *data)),
		"{{SOTTOTITOLO}}", html.EscapeString(*sottotitolo),
		"{{DESCRIZIONE}}", strings.ReplaceAll(html.EscapeString(strings.ReplaceAll(*descrizione, `\n`, "\n")), "\n", "<br>"),
		"{{INTRO}}", intro,
		"{{INDICE}}", indice,
		"{{CORPO}}", corpo,
	).Replace(modello)

	if *conservaHTML != "" {
		if err := os.WriteFile(*conservaHTML, []byte(pagina), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if err := stampa(*chromium, pagina, *pdf); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Creato", *pdf)
}

var (
	// Parti solo per chi legge il Markdown (indice a mano, rimando al PDF).
	reSoloMD = regexp.MustCompile(`(?s)<!-- solo-md -->.*?<!-- /solo-md -->`)
	// Il titolo del documento: nel PDF è in copertina.
	reTitolo = regexp.MustCompile(`(?s)<h1[^>]*>.*?</h1>\s*`)
	// Un paragrafo con la sola immagine diventa una figura con didascalia
	// (il titolo dell'immagine nel Markdown).
	reFigura = regexp.MustCompile(`<p><img src="([^"]+)" alt="([^"]*)"(?: title="([^"]*)")?\s*/?></p>`)
	// Riquadri di avviso: la prima parola in grassetto ne sceglie il colore.
	reAvviso   = regexp.MustCompile(`<blockquote>\s*<p><strong>(Attenzione|Nota)\.?</strong>`)
	reCapitolo = regexp.MustCompile(`<h([23]) id="([^"]+)">(.*?)</h[23]>`)
)

// edizione è la riga in fondo alla copertina: «Versione 1.0.0 · novembre
// 2026», oppure solo la data finché il programma non ha una versione.
func edizione(versione, data string) string {
	switch {
	case versione == "":
		return data
	case data == "":
		return "Versione " + versione
	}
	return "Versione " + versione + " · " + data
}

// meseCorrente scrive il mese e l'anno di oggi in italiano, per la
// copertina: «novembre 2026».
func meseCorrente() string {
	mesi := [...]string{"gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno",
		"luglio", "agosto", "settembre", "ottobre", "novembre", "dicembre"}
	oggi := time.Now()
	return fmt.Sprintf("%s %d", mesi[oggi.Month()-1], oggi.Year())
}

// converti trasforma il Markdown nell'HTML del corpo del manuale.
func converti(sorgente []byte) (string, error) {
	sorgente = reSoloMD.ReplaceAll(sorgente, nil)
	gm := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(gmhtml.WithUnsafe()), // per <kbd>
	)
	var b bytes.Buffer
	if err := gm.Convert(sorgente, &b); err != nil {
		return "", err
	}
	h := reTitolo.ReplaceAllString(b.String(), "")
	h = reFigura.ReplaceAllString(h, `<figure><img src="$1" alt="$2"><figcaption>$3</figcaption></figure>`)
	h = strings.ReplaceAll(h, "<figcaption></figcaption>", "")
	h = reAvviso.ReplaceAllStringFunc(h, func(s string) string {
		classe := "nota"
		if strings.Contains(s, "Attenzione") {
			classe = "attenzione"
		}
		return strings.Replace(s, "<blockquote>", `<blockquote class="`+classe+`">`, 1)
	})
	return h, nil
}

// costruisciIndice elenca capitoli (h2, numerati come nel testo) e
// paragrafi (h3), con collegamenti che nel PDF restano cliccabili.
func costruisciIndice(corpo string) string {
	var b strings.Builder
	b.WriteString("<ol class=\"capitoli\">\n")
	aperto, sotto := false, false
	n := 0
	for _, m := range reCapitolo.FindAllStringSubmatch(corpo, -1) {
		livello, id, testo := m[1], m[2], m[3]
		if livello == "2" {
			if sotto {
				b.WriteString("</ol>")
				sotto = false
			}
			if aperto {
				b.WriteString("</li>\n")
			}
			n++
			fmt.Fprintf(&b, `<li><a href="#%s"><span class="numero">%d</span>%s</a>`, id, n, testo)
			aperto = true
			continue
		}
		if !sotto {
			b.WriteString(`<ol class="paragrafi">`)
			sotto = true
		}
		fmt.Fprintf(&b, `<li><a href="#%s">%s</a></li>`, id, testo)
	}
	if sotto {
		b.WriteString("</ol>")
	}
	if aperto {
		b.WriteString("</li>\n")
	}
	b.WriteString("</ol>\n")
	return b.String()
}

// stampa fa stampare la pagina a Chromium, con un profilo temporaneo:
// non tocca quello di chi usa il browser.
func stampa(chromium, pagina, pdf string) error {
	tmp, err := os.MkdirTemp("", "manuale-mononetscan-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "manuale.html")
	if err := os.WriteFile(file, []byte(pagina), 0o644); err != nil {
		return err
	}
	uscita, err := filepath.Abs(pdf)
	if err != nil {
		return err
	}
	cmd := exec.Command(chromium,
		"--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
		"--user-data-dir="+filepath.Join(tmp, "profilo"),
		"--allow-file-access-from-files",
		"--no-pdf-header-footer", "--virtual-time-budget=10000",
		"--print-to-pdf="+uscita, "file://"+file)
	var errori bytes.Buffer
	cmd.Stderr = &errori
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("chromium: %w\n%s", err, errori.String())
	}
	if info, err := os.Stat(uscita); err != nil || info.Size() == 0 {
		return fmt.Errorf("chromium non ha creato %s\n%s", uscita, errori.String())
	}
	return nil
}
