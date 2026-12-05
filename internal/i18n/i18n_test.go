package i18n

import (
	"os"
	"regexp"
	"testing"
)

func TestCatalogsAreComplete(t *testing.T) {
	verbs := regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)
	for key, en := range catalog["en"] {
		fr, ok := catalog["fr"][key]
		if !ok {
			t.Errorf("missing French message for %q", key)
			continue
		}
		a, b := verbs.FindAllString(en, -1), verbs.FindAllString(fr, -1)
		if len(a) != len(b) {
			t.Errorf("%q: verbs differ: en %v fr %v", key, a, b)
		}
	}
	for key := range catalog["fr"] {
		if _, ok := catalog["en"][key]; !ok {
			t.Errorf("missing English message for %q", key)
		}
	}
	// Néerlandais : tout sauf les messages du nettoyage (qui quitte Cadastre
	// pour Purge) ; mêmes verbes fmt que l'anglais.
	src, err := os.ReadFile("messages_clean.go")
	if err != nil {
		t.Fatal(err)
	}
	clean := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*"([^"]+)":`).FindAllStringSubmatch(string(src), -1) {
		clean[m[1]] = true
	}
	for key, en := range catalog["en"] {
		nl, ok := catalog["nl"][key]
		if !ok {
			if !clean[key] {
				t.Errorf("missing Dutch message for %q", key)
			}
			continue
		}
		a, b := verbs.FindAllString(en, -1), verbs.FindAllString(nl, -1)
		if len(a) != len(b) {
			t.Errorf("%q: verbs differ: en %v nl %v", key, a, b)
		}
	}
}

func TestT(t *testing.T) {
	if got := T("fr", "test.hello", "Max"); got != "Bonjour Max" {
		t.Error(got)
	}
	if got := T("xx", "test.hello", "Max"); got != "Hello Max" {
		t.Error(got)
	}
	if got := T("fr", "no.such.key"); got != "no.such.key" {
		t.Error(got)
	}
	if Normalize("fr_FR.UTF-8") != "fr" || Normalize("en-GB") != "en" || Normalize("es") != "" || Normalize("de_AT") != "de" {
		t.Error("Normalize")
	}
}

// TestGerman : l'allemand couvre exactement les clés néerlandaises (le
// nettoyage, en partance pour Purge, reste en anglais), mêmes verbes.
func TestGerman(t *testing.T) {
	verbs := regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)
	for key := range catalog["nl"] {
		de, ok := catalog["de"][key]
		if !ok {
			t.Errorf("missing German message for %q", key)
			continue
		}
		if a, b := verbs.FindAllString(catalog["en"][key], -1), verbs.FindAllString(de, -1); len(a) != len(b) {
			t.Errorf("%q: verbs differ: en %v de %v", key, a, b)
		}
	}
	for key := range catalog["de"] {
		if _, ok := catalog["en"][key]; !ok {
			t.Errorf("unknown German key %q", key)
		}
	}
	if T("de", "test.hello", "Max") != "Hallo Max" {
		t.Error(T("de", "test.hello", "Max"))
	}
}
