package lg

import (
	"strings"
	"unicode"
)

// sqliteFoldPatterns derives a cheap LIKE prefilter and an exact GLOB from
// the same escaped LIKE pattern. SQLite's native LIKE folds ASCII only.
// Widen a literal to "_" in the prefilter if any of its simple-fold variants
// is non-ASCII, so the prefilter never filters out a valid GLOB match.
func sqliteFoldPatterns(pattern string) (prefilter, glob string, ok bool) {
	if strings.IndexFunc(pattern, func(r rune) bool {
		return r > unicode.MaxASCII && unicode.SimpleFold(r) != r
	}) < 0 {
		return "", "", false
	}

	var like, exact strings.Builder
	escaped := false
	for _, r := range pattern {
		if !escaped {
			switch r {
			case '!':
				escaped = true
				continue
			case '%':
				like.WriteRune(r)
				exact.WriteByte('*')
				continue
			case '_':
				like.WriteRune(r)
				exact.WriteByte('?')
				continue
			}
		}

		next := unicode.SimpleFold(r)
		wide := r > unicode.MaxASCII && next != r
		if next != r {
			exact.WriteByte('[')
			exact.WriteRune(r)
			for f := next; f != r; f = unicode.SimpleFold(f) {
				wide = wide || f > unicode.MaxASCII
				exact.WriteRune(f)
			}
			exact.WriteByte(']')
		} else {
			switch r {
			case '*', '?', '[':
				exact.WriteByte('[')
				exact.WriteRune(r)
				exact.WriteByte(']')
			default:
				exact.WriteRune(r)
			}
		}

		if wide {
			like.WriteByte('_')
		} else {
			if escaped {
				like.WriteString(likeEscape)
			}
			like.WriteRune(r)
		}
		escaped = false
	}
	if escaped {
		// SQLite LIKE with a trailing unpaired escape matches nothing.
		return "", "", false
	}
	return like.String(), exact.String(), true
}
