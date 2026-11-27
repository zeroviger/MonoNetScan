/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package lang

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Ogni scritta passata a tr o trf nei sorgenti deve avere la traduzione
// inglese, con gli stessi segnaposto; e non devono restare traduzioni che
// il codice non usa più.
func TestTranslations(t *testing.T) {
	call := regexp.MustCompile(`\btrf?\(("(?:[^"\\]|\\.)*")`)
	used := map[string]bool{}

	files, _ := filepath.Glob("../../*.go")
	more, _ := filepath.Glob("../*/*.go")
	for _, f := range append(files, more...) {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range call.FindAllStringSubmatch(string(data), -1) {
			s, err := strconv.Unquote(m[1])
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			used[s] = true
			en, ok := english[s]
			if !ok {
				t.Errorf("%s: manca la traduzione di %q", f, s)
				continue
			}
			if strings.Count(en, "%") != strings.Count(s, "%") {
				t.Errorf("segnaposto diversi: %q → %q", s, en)
			}
		}
	}
	for s := range english {
		if !used[s] {
			t.Errorf("traduzione non usata: %q", s)
		}
	}
}

func TestFromSystem(t *testing.T) {
	for _, c := range []struct {
		language, lcAll, lang string
		italian               bool
	}{
		{"", "", "it_IT.UTF-8", true},
		{"", "", "en_US.UTF-8", false},
		{"", "it_IT.UTF-8", "en_US.UTF-8", true}, // LC_ALL vince su LANG
		{"en_GB:it", "", "it_IT.UTF-8", false},   // LANGUAGE vince su tutto
		{"", "", "C", false},
		{"", "", "", false},
	} {
		t.Setenv("LANGUAGE", c.language)
		t.Setenv("LC_ALL", c.lcAll)
		t.Setenv("LC_MESSAGES", "")
		t.Setenv("LANG", c.lang)
		if got := FromSystem(); got != c.italian {
			t.Errorf("%+v: italiano = %v", c, got)
		}
	}
}

func TestDateTime(t *testing.T) {
	defer SetItalian(italian)
	when := time.Date(2026, 11, 27, 18, 30, 0, 0, time.Local)
	SetItalian(true)
	if got := DateTime(when); got != "27/11/2026 18:30" {
		t.Errorf("italiano: %q", got)
	}
	SetItalian(false)
	if got := DateTime(when); got != "2026-11-27 18:30" {
		t.Errorf("inglese: %q", got)
	}
}

func TestDecimal(t *testing.T) {
	defer SetItalian(italian)
	SetItalian(true)
	if got := Decimal(3.732, 1); got != "3,7" {
		t.Errorf("italiano: %q", got)
	}
	SetItalian(false)
	if got := Decimal(3.732, 1); got != "3.7" {
		t.Errorf("inglese: %q", got)
	}
}
