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
