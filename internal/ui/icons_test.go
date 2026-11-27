/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

import (
	"os"
	"strings"
	"testing"
)

// Il logo nella barra del titolo prende il colore del tema solo se
// logoColor è davvero il colore del tratto nell'icona dell'app.
func TestLogoColor(t *testing.T) {
	svg, err := os.ReadFile("../../" + AppID + ".svg")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), `stroke="`+logoColor+`"`) {
		t.Fatalf("%s.svg non usa il colore %s", AppID, logoColor)
	}
	appSVG = svg
	t.Cleanup(func() { appSVG = nil })
	s, key, err := iconSource(logoIcon)
	if err != nil || strings.Contains(string(s), logoColor) || !strings.Contains(string(s), "currentColor") || !strings.HasPrefix(key, "logo-") {
		t.Errorf("logo non ricolorabile: chiave %q, errore %v", key, err)
	}
}
