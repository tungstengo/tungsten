package lg

import "testing"

func TestSQLiteFoldPatterns(t *testing.T) {
	for _, tc := range []struct {
		name, pattern, prefilter, glob string
		ok                             bool
	}{
		{"ASCII", "%K!_%", "", "", false},
		{"uncased", "%中%", "", "", false},
		{"exact", "Ä!", "", "", false},
		{"escaped", "%ä!%!_!!*?[]^-_%%", "%_!%!_!!*?[]^-_%%", "*[äÄ]%_![*][?][[]]^-?**", true},
		{"mixed Kelvin", "ék", "__", "[éÉ][kKK]", true},
		{"exact with wildcard", "Ä_", "__", "[Ää]?", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pre, glob, ok := sqliteFoldPatterns(tc.pattern)
			if pre != tc.prefilter || glob != tc.glob || ok != tc.ok {
				t.Fatalf("sqliteFoldPatterns(%q) = %q, %q, %v; want %q, %q, %v", tc.pattern, pre, glob, ok, tc.prefilter, tc.glob, tc.ok)
			}
		})
	}
}
