package lg

import (
	"strings"
	"unicode"
)

// sqliteFoldPatterns derives a cheap LIKE prefilter and an exact GLOB from
// the same escaped LIKE pattern. SQLite's native LIKE folds ASCII only.
// A letter with a case beyond ASCII is "_" in the prefilter, so the
// prefilter never filters out a valid GLOB match.
func sqliteFoldPatterns(pattern string) (prefilter, glob string, ok bool) {
	if !needsLetters(pattern) {
		return "", "", false
	}
	var like, exact strings.Builder
	// SQLite LIKE with a trailing unpaired escape matches nothing.
	if !eachRune(pattern, func(r rune, wild bool) {
		cases := letterCases(r)
		switch {
		case wild && r == '%':
			like.WriteByte('%')
			exact.WriteByte('*')
			return
		case wild:
			like.WriteByte('_')
			exact.WriteByte('?')
			return
		case len(cases) > len(string(r)):
			exact.WriteString("[" + cases + "]")
		case r == '*' || r == '?' || r == '[':
			exact.WriteString("[" + string(r) + "]")
		default:
			exact.WriteRune(r)
		}
		if len(cases) > len(string(r)) && strings.ContainsFunc(cases, func(c rune) bool { return c > unicode.MaxASCII }) {
			like.WriteByte('_')
		} else {
			like.WriteString(EscapeLike(string(r)))
		}
	}) {
		return "", "", false
	}
	return like.String(), exact.String(), true
}
