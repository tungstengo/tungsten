package admin

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// floatPrice keeps a price in a float, where cents would read as euros.
type floatPrice struct {
	ID    int64
	Name  string
	Price float64
}

type floatProducts struct{ Base[floatPrice] }

func (floatProducts) Meta() Meta             { return Meta{Slug: "products"} }
func (floatProducts) Table() []column.Column { return []column.Column{column.Text("name")} }
func (floatProducts) Form() []field.Field    { return []field.Field{field.Money("price")} }

// pricedProducts shows the float in its list, shownProducts on its page.
type (
	pricedProducts struct{ Base[floatPrice] }
	shownProducts  struct{ Base[floatPrice] }
)

func (pricedProducts) Meta() Meta             { return Meta{Slug: "priced"} }
func (pricedProducts) Table() []column.Column { return []column.Column{column.Money("price")} }
func (shownProducts) Meta() Meta              { return Meta{Slug: "shown"} }
func (shownProducts) Table() []column.Column  { return []column.Column{column.Text("name")} }
func (shownProducts) Detail() []column.Column { return []column.Column{column.Money("price")} }

func TestMoneyColumnNeedsAnIntegerField(t *testing.T) {
	for _, res := range []Resource{pricedProducts{}, shownProducts{}} {
		err := (&Panel{cfg: Config{Resources: []Resource{res}}}).checkForms()
		if err == nil || !strings.Contains(err.Error(), "Money column price") {
			t.Errorf("%s: a Money column on a float passed: %v", res.Meta().Slug, err)
		}
	}
}

func TestMoneyNeedsAnIntegerField(t *testing.T) {
	err := (&Panel{cfg: Config{Resources: []Resource{floatProducts{}}}}).checkForms()
	if err == nil || !strings.Contains(err.Error(), "Money field price") {
		t.Fatalf("a Money field on a float passed: %v", err)
	}
}

func TestParseAmount(t *testing.T) {
	cases := []struct {
		in     string
		digits int
		want   minorUnits
		ok     bool
	}{
		{"12", 2, 1200, true},
		{"12.5", 2, 1250, true},
		{"-0.05", 2, -5, true},
		{"1 234,50", 2, 123450, true},
		{"1'234.50", 2, 123450, true},
		{"1,234", 2, 123400, true}, // three digits after one comma: thousands
		{"1,234", 3, 1234, true},   // ...unless the currency has three decimals
		{"1.234.567", 2, 123456700, true},
		{"500", 0, 500, true},
		{"5.5", 0, 0, false},
		{"12.345", 2, 1234500, true}, // "2.000" is two thousand in Turkish and German
		{"12.3456", 2, 0, false},
		{"1e3", 2, 0, false},
		{"0.125", 2, 0, false},    // not a thousands group: a leading zero
		{",500", 2, 0, false},     // no digits before the separator
		{"12.50.00", 2, 0, false}, // two separators that do not group in threes
		{"1,23.45", 2, 0, false},  // a group of two
		{"0,5", 2, 50, true},
		{"12,345,678", 2, 1234567800, true},
		{".", 2, 0, false},
		{"", 2, 0, false},
	}
	for _, c := range cases {
		got, ok := parseAmount(c.in, c.digits)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseAmount(%q, %d) = %d, %v; want %d, %v", c.in, c.digits, got, ok, c.want, c.ok)
		}
	}
}
