package def_test

import (
	"testing"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

func TestHumanize(t *testing.T) {
	for name, want := range map[string]string{
		"name":         "Name",
		"category_id":  "Category",
		"created_at":   "Created at",
		"ürün_adı":     "Ürün adı",
		"_id":          "_id",
		"":             "",
		"çalışma_saat": "Çalışma saat",
	} {
		if got := def.Humanize(name); got != want {
			t.Errorf("Humanize(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMinorDigits(t *testing.T) {
	for code, want := range map[string]int{"EUR": 2, "try": 2, "JPY": 0, "krw": 0, "KWD": 3, "bhd": 3, "": 2} {
		if got := def.MinorDigits(code); got != want {
			t.Errorf("MinorDigits(%q) = %d, want %d", code, got, want)
		}
	}
}
