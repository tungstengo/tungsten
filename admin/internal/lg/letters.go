package lg

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// dotted holds the four letters i and what each finds: any case of the
// small letter it stands for. The capital of i is İ in Turkish and I
// elsewhere, and I is the capital of ı too, so a typed I may mean either. ı
// and i stay two letters: "kır" is not "kir". No database pairs all four,
// whatever its locale. The browser's searches go by the same table
// (ui/src/letters.ts).
var dotted = map[rune]string{'i': "iIİ", 'ı': "ıI", 'I': "Iiıİ", 'İ': "İiI"}

// letterCases returns the letters a typed one stands for in a search, itself
// first. An English letter keeps to its two cases: Unicode also pairs k with
// the Kelvin sign and s with the long ſ, which nobody searches for and which
// would keep SQLite from narrowing the rows by them.
func letterCases(r rune) string {
	if all, ok := dotted[r]; ok {
		return all
	}
	var out strings.Builder
	out.WriteRune(r)
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if r > unicode.MaxASCII || f <= unicode.MaxASCII {
			out.WriteRune(f)
		}
	}
	return out.String()
}

// SameText tells whether text is what was typed, in any case of its letters,
// the four i among them: a file written in capitals says HAYIR for hayır.
func SameText(typed, text string) bool {
	for _, r := range text {
		t, size := utf8.DecodeRuneInString(typed)
		if size == 0 || !sameLetter(t, r) {
			return false
		}
		typed = typed[size:]
	}
	return typed == ""
}

func sameLetter(typed, r rune) bool {
	if typed == r || strings.ContainsRune(dotted[typed], r) {
		return true
	}
	for f := unicode.SimpleFold(typed); f != typed && dotted[typed] == ""; f = unicode.SimpleFold(f) {
		if f == r {
			return true
		}
	}
	return false
}

// maxNamed is the longest pattern, in bytes, whose letters are named: more
// than any search, and far below what a database refuses to compile. Only an
// import's cell looked up as a label can be longer.
const maxNamed = 4096

// needsLetters tells whether pattern holds a letter for which the database's
// own ignoring of case is not enough everywhere: one of the four i, or one
// beyond English.
func needsLetters(pattern string) bool {
	return len(pattern) <= maxNamed && strings.ContainsFunc(pattern, func(r rune) bool {
		return dotted[r] != "" || r > unicode.MaxASCII && unicode.SimpleFold(r) != r
	})
}

// eachRune goes through a LIKE pattern written with likeEscape: wild is
// true for a % or _ that stands for other text. It returns false when the
// pattern ends in a lone escape, which matches nothing.
func eachRune(pattern string, do func(r rune, wild bool)) bool {
	escaped := false
	for _, r := range pattern {
		if !escaped && r == '!' {
			escaped = true
			continue
		}
		do(r, !escaped && (r == '%' || r == '_'))
		escaped = false
	}
	return !escaped
}

// foldRegex writes a LIKE pattern as a regular expression that names every
// case of its letters, so it needs nothing of the database's locale.
func foldRegex(pattern string) (string, bool) {
	inner, start := strings.CutPrefix(pattern, "%")
	var re strings.Builder
	if !start {
		re.WriteByte('^')
	}
	ok := eachRune(inner, func(r rune, wild bool) {
		switch cases := letterCases(r); {
		case wild && r == '%':
			re.WriteString(".*")
		case wild:
			re.WriteByte('.')
		case len(cases) > len(string(r)):
			re.WriteString("[" + cases + "]")
		case strings.ContainsRune(`\.*+?^$|()[]{}`, r):
			re.WriteString(`\` + string(r))
		default:
			re.WriteRune(r)
		}
	})
	// A closing % needs no ".*": a match may end anywhere.
	if s, any := strings.CutSuffix(re.String(), ".*"); any {
		return s, ok
	}
	return re.String() + "$", ok
}
