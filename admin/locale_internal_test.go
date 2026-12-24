package admin

import (
	"strings"
	"testing"
)

// The same cases as ui/test/language.test.mjs: both sides match alike.
func TestMatchLocale(t *testing.T) {
	for tag, want := range map[string]string{
		"de": "de", "pt-BR": "pt-BR", "pt-br": "pt-BR", "TR": "tr",
		"de-AT": "de", "pt-PT": "pt-BR", "pt": "pt-BR", "en-US": "en", "es-419": "es",
		"nl": "", "": "", "*": "",
		// As Laravel for Go writes a region.
		"pt_BR": "pt-BR", "de_AT": "de",
	} {
		if got := matchLocale(tag); got != want {
			t.Errorf("matchLocale(%q) = %q, want %q", tag, got, want)
		}
	}
}

func TestPreferredLocale(t *testing.T) {
	for header, want := range map[string]string{
		"":                           "",
		"tr":                         "tr",
		"tr-TR,tr;q=0.9,en-US;q=0.8": "tr",
		"en;q=0.3, de;q=0.7":         "de",
		"nl, fr;q=0.4":               "fr",
		"nl":                         "",
		"*":                          "",
		"tr;q=0, de;q=0.1":           "de",
		"tr;q=oops, es":              "es",
		"pt-PT , en;q=0.5":           "pt-BR",
		"de, tr":                     "de",
		// Only the first 20 are read: anyone can send a million.
		strings.Repeat("nl,", 19) + "tr": "tr",
		strings.Repeat("nl,", 20) + "tr": "",
	} {
		if got := preferredLocale(header); got != want {
			t.Errorf("preferredLocale(%q) = %q, want %q", header, got, want)
		}
	}
}
