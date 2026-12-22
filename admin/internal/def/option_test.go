package def

import (
	"slices"
	"testing"
)

// Choices given as a map stand as a dictionary of the language has them.
func TestSortOptionsByLanguage(t *testing.T) {
	for locale, want := range map[string][]string{
		"":      {"apple", "Banana", "Çankırı", "Iğdır", "İzmir", "ılık", "Öküz", "Ordu", "Şırnak", "Zonguldak"},
		"xx_YY": {"apple", "Banana", "Çankırı", "Iğdır", "İzmir", "ılık", "Öküz", "Ordu", "Şırnak", "Zonguldak"},
		"tr":    {"apple", "Banana", "Çankırı", "Iğdır", "ılık", "İzmir", "Ordu", "Öküz", "Şırnak", "Zonguldak"},
		"tr_TR": {"apple", "Banana", "Çankırı", "Iğdır", "ılık", "İzmir", "Ordu", "Öküz", "Şırnak", "Zonguldak"},
		"sv":    {"apple", "Banana", "Çankırı", "Iğdır", "İzmir", "ılık", "Ordu", "Şırnak", "Zonguldak", "Öküz"},
	} {
		var opts []Option
		for _, label := range want {
			opts = append(opts, Option{Value: label, Label: label})
		}
		slices.Reverse(opts)
		SortOptions(opts, locale)
		var got []string
		for _, o := range opts {
			got = append(got, o.Label)
		}
		if !slices.Equal(got, want) {
			t.Errorf("in %q: %q, want %q", locale, got, want)
		}
	}

	same := []Option{{Value: "b", Label: "One"}, {Value: "a", Label: "One"}}
	if SortOptions(same, "en"); same[0].Value != "a" {
		t.Errorf("equal labels stand by value, not %v", same)
	}
}
