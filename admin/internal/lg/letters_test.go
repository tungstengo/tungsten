package lg

import (
	"regexp"
	"strings"
	"testing"
)

func TestFoldRegexNamesEveryCaseOfALetter(t *testing.T) {
	for pattern, want := range map[string]string{
		"%istanbul%":  "[iIİ][sS][tT][aA][nN][bB][uU][lL]",
		"%IŞIK%":      "[Iiıİ][Şş][Iiıİ][Kk]",
		"%ısı%":       "[ıI][sS][ıI]",
		"İzmir":       "^[İiI][zZ][mM][iIİ][rR]$",
		"%é!%!_!!.*%": `[éÉ]%_!\.\*`,
		"%中%文_":       "中.*文.$",
	} {
		got, ok := foldRegex(pattern)
		if !ok || got != want {
			t.Errorf("foldRegex(%q) = %q, %v; want %q", pattern, got, ok, want)
		}
	}
	if _, ok := foldRegex("ş!"); ok {
		t.Error("a pattern that ends in a lone escape matches nothing")
	}
}

// Whatever a user types is looked for as written, never read as an
// expression.
func TestFoldRegexTakesSignsLiterally(t *testing.T) {
	const signs = `İ.*+?^$|()[]{}\/-&~"'%_!#: (?i)***=`
	re, ok := foldRegex("%" + EscapeLike(signs) + "%")
	if !ok {
		t.Fatal("no expression")
	}
	if compiled := regexp.MustCompile(re); !compiled.MatchString("x"+signs+"y") || compiled.MatchString(strings.Replace(signs, ".", "x", 1)) {
		t.Errorf("%q does not match exactly what was typed", re)
	}
}

func TestSameText(t *testing.T) {
	for _, tc := range []struct {
		typed, text string
		want        bool
	}{
		{"HAYIR", "hayır", true}, {"KAPALI", "Kapalı", true}, {"AKTİF", "Aktif", true}, {"AKTIF", "Aktif", true}, {"ŞEHİR", "Şehir", true},
		{"info", "INFO", true}, {"KIR", "kır", true}, {"KIR", "kir", true}, {"", "", true}, {"300 k", "300 \u212a", true},
		{"kır", "kir", false}, {"kir", "kır", false}, {"KİR", "kır", false}, {"ab", "a", false}, {"a", "ab", false}, {"cafe", "Café", false},
	} {
		if got := SameText(tc.typed, tc.text); got != tc.want {
			t.Errorf("SameText(%q, %q) = %v", tc.typed, tc.text, got)
		}
	}
}

func TestLettersThatNeedNaming(t *testing.T) {
	for pattern, want := range map[string]bool{
		"%guest%": false, "%50!%%": false, "%中文%": false, "": false,
		"%info%": true, "%IT%": true, "%ışık%": true, "%é%": true,
		"%" + strings.Repeat("i", maxNamed) + "%": false,
	} {
		if got := needsLetters(pattern); got != want {
			t.Errorf("needsLetters(%.20q) = %v, want %v", pattern, got, want)
		}
	}
}
