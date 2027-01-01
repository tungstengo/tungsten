package lg

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

type setModel struct {
	ID        int64
	Name      string
	Note      *string
	Active    bool
	Stock     int32
	Rank      uint8
	Price     float64
	Ratio     float32
	Count     *int
	Total     numeric.Decimal
	Tax       *numeric.Decimal
	CreatedAt time.Time
}

func TestSet(t *testing.T) {
	cases := []struct {
		column string
		value  any
		check  func(m *setModel) bool
	}{
		{"name", "Ada", func(m *setModel) bool { return m.Name == "Ada" }},
		{"name", 42, func(m *setModel) bool { return m.Name == "42" }},
		{"note", "hi", func(m *setModel) bool { return m.Note != nil && *m.Note == "hi" }},
		{"note", nil, func(m *setModel) bool { return m.Note == nil }},
		{"active", true, func(m *setModel) bool { return m.Active }},
		{"stock", int64(7), func(m *setModel) bool { return m.Stock == 7 }},
		{"stock", float64(9), func(m *setModel) bool { return m.Stock == 9 }},
		{"stock", "12", func(m *setModel) bool { return m.Stock == 12 }},
		{"stock", uint16(3), func(m *setModel) bool { return m.Stock == 3 }},
		{"rank", int32(200), func(m *setModel) bool { return m.Rank == 200 }},
		{"price", int32(5), func(m *setModel) bool { return m.Price == 5 }},
		{"price", float32(1.5), func(m *setModel) bool { return m.Price == 1.5 }},
		{"price", "2.25", func(m *setModel) bool { return m.Price == 2.25 }},
		{"ratio", 0.5, func(m *setModel) bool { return m.Ratio == 0.5 }},
		{"count", int64(4), func(m *setModel) bool { return m.Count != nil && *m.Count == 4 }},
		{"total", "12.50", func(m *setModel) bool { return m.Total.String() == "12.50" }},
		{"total", 0.1, func(m *setModel) bool { return m.Total.String() == "0.1" }},
		{"total", float32(0.1), func(m *setModel) bool { return m.Total.String() == "0.1" }},
		{"total", int64(math.MaxInt64), func(m *setModel) bool { return m.Total.String() == "9223372036854775807" }},
		{"tax", numeric.MustParse("0.18"), func(m *setModel) bool { return m.Tax != nil && m.Tax.String() == "0.18" }},
		{"tax", nil, func(m *setModel) bool { return m.Tax == nil }},
		{"created_at", time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), func(m *setModel) bool { return m.CreatedAt.Year() == 2026 }},
		{"id", nil, func(m *setModel) bool { return m.ID == 0 }},
	}
	for _, c := range cases {
		m := setModel{ID: 1}
		if err := Set(&m, c.column, c.value); err != nil {
			t.Errorf("Set(%s, %#v): %v", c.column, c.value, err)
			continue
		}
		if !c.check(&m) {
			t.Errorf("Set(%s, %#v) left %+v", c.column, c.value, m)
		}
	}
}

func TestSetRefuses(t *testing.T) {
	cases := []struct {
		column string
		value  any
		want   string
	}{
		{"active", "yes", "bool"},
		{"stock", 1.5, "whole number"},
		{"stock", int64(math.MaxInt32) + 1, "does not fit"},
		{"rank", -1, "does not fit"},
		{"rank", 300, "does not fit"},
		{"stock", "seven", "invalid syntax"},
		{"price", []int{1}, "as a number"},
		{"total", "ten", "decimal number"},
		{"total", math.Inf(1), "decimal number"},
		{"created_at", "2026-12-13", "time.Time"},
		{"missing", 1, "no field"},
	}
	for _, c := range cases {
		m := setModel{}
		err := Set(&m, c.column, c.value)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Set(%s, %#v) = %v, want an error with %q", c.column, c.value, err, c.want)
		}
	}
	if err := Set(setModel{}, "name", "x"); err == nil {
		t.Error("Set on a struct value, not a pointer, did not fail")
	}
}

func TestToIntEdges(t *testing.T) {
	if _, err := toInt(uint64(math.MaxUint64)); err == nil {
		t.Error("toInt(MaxUint64) did not fail")
	}
	if _, err := toInt(math.Inf(1)); err == nil {
		t.Error("toInt(+Inf) did not fail")
	}
	if n, err := toInt(float32(-3)); err != nil || n != -3 {
		t.Errorf("toInt(float32(-3)) = %d, %v", n, err)
	}
}

type textKey [2]byte

func (k *textKey) UnmarshalText(b []byte) error {
	copy(k[:], b)
	return nil
}

func TestParseKey(t *testing.T) {
	type intID struct{ ID int64 }
	type stringID struct{ ID string }
	type uuidID struct{ ID textKey }
	type noID struct{ Name string }
	type floatID struct{ ID float64 }

	if k, err := ParseKey(reflect.TypeFor[intID](), "42"); err != nil || k != int64(42) {
		t.Errorf("int id: %#v, %v", k, err)
	}
	if _, err := ParseKey(reflect.TypeFor[intID](), "4x"); err == nil {
		t.Error("int id from 4x did not fail")
	}
	// One record, one spelling of its id.
	for _, raw := range []string{"042", "+42", " 42", "42 ", "4_2", "42.0", "-0"} {
		if k, err := ParseKey(reflect.TypeFor[intID](), raw); err == nil {
			t.Errorf("int id from %q: %#v", raw, k)
		}
	}
	if k, err := ParseKey(reflect.TypeFor[*stringID](), "abc"); err != nil || k != "abc" {
		t.Errorf("string id through a pointer: %#v, %v", k, err)
	}
	if k, err := ParseKey(reflect.TypeFor[uuidID](), "ab"); err != nil || k != (textKey{'a', 'b'}) {
		t.Errorf("text id: %#v, %v", k, err)
	}
	if _, err := ParseKey(reflect.TypeFor[noID](), "1"); err == nil {
		t.Error("model without id did not fail")
	}
	if _, err := ParseKey(reflect.TypeFor[floatID](), "1"); err == nil {
		t.Error("float id did not fail")
	}
}

func TestSetADay(t *testing.T) {
	var m struct {
		On    date.Date
		Until *date.Date
		At    time.Time
	}
	day := time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)
	for _, column := range []string{"on", "until", "at"} {
		if err := Set(&m, column, day); err != nil {
			t.Fatal(err)
		}
	}
	want := date.Date{Year: 2026, Month: 3, Day: 29}
	if m.On != want || m.Until == nil || *m.Until != want || !m.At.Equal(day) {
		t.Errorf("model = %+v", m)
	}
	if err := Set(&m, "until", nil); err != nil || m.Until != nil {
		t.Errorf("until = %v, %v", m.Until, err)
	}
	if err := Set(&m, "on", "2026-03-29"); err == nil {
		t.Error("text was stored in a date.Date")
	}
}

// Held is what the model would give back: the types of its fields, not those
// a form came with.
func TestHeld(t *testing.T) {
	for _, c := range []struct {
		column      string
		value, want any
	}{
		{"id", "7", int64(7)},
		{"stock", 7.0, int32(7)},
		{"name", nil, nil},
		{"stock", nil, nil},
		{"stock", "many", "many"},        // the field cannot take it
		{"features", "Garden", "Garden"}, // no field of the model
	} {
		if got := Held(reflect.TypeFor[setModel](), c.column, c.value); got != c.want {
			t.Errorf("%s from %#v = %#v, want %#v", c.column, c.value, got, c.want)
		}
	}
}
