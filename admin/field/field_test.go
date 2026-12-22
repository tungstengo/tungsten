package field_test

import (
	"regexp"
	"testing"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// specOf and patternOf read a field as the panel does.
func specOf(f field.Field) def.Field {
	return def.Bridges.Field.(func(field.Field) def.Field)(f)
}

func patternOf(f field.Field) *regexp.Regexp {
	return def.Bridges.FieldParts.(func(field.Field) def.FieldParts[field.Field])(f).Pattern
}

// A map's options come sorted by label, then value, so the form shows them
// in the same order on every load.
func TestOptionsFromAMap(t *testing.T) {
	for range 20 {
		opts := specOf(field.Select("city").Options(map[string]string{"b": "Same", "a": "Same", "z": "Ankara"})).Options
		if len(opts) != 3 || opts[0].Value != "z" || opts[1].Value != "a" || opts[2].Value != "b" {
			t.Fatalf("options = %+v", opts)
		}
	}
}

func TestOptionsFromASliceAndOptions(t *testing.T) {
	opts := specOf(field.Select("size").Options([]string{"S", "M"})).Options
	if len(opts) != 2 || opts[0] != (field.Option{Value: "S", Label: "S"}) {
		t.Fatalf("options = %+v", opts)
	}

	// The field keeps its own copy: changing the caller's slice later does
	// not change the form.
	given := []field.Option{{Value: 1, Label: "One"}}
	f := field.Select("n").Options(given)
	given[0].Label = "Changed"
	if specOf(f).Options[0].Label != "One" {
		t.Fatal("the field shares the caller's slice")
	}
}

func TestOptionsOfAnotherTypePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Options([]int) did not panic")
		}
	}()
	field.Select("n").Options([]int{1})
}

func TestFieldSpecs(t *testing.T) {
	checks := []struct {
		f    field.Field
		ok   func(def.Field) bool
		what string
	}{
		{field.DateTime("starts_at"), func(s def.Field) bool { return s.Type == "datetime" && s.Label == "Starts at" }, "datetime"},
		{field.Hidden("tenant"), func(s def.Field) bool { return s.Type == "hidden" }, "hidden"},
		{field.Repeater("branches").MinItems(1).MaxItems(5).AddLabel("Add branch").Schema(field.Text("name")),
			func(s def.Field) bool {
				return s.MinItems == 1 && s.MaxItems == 5 && s.AddLabel == "Add branch" && len(s.Fields) == 1
			}, "repeater"},
		{field.KeyValue("hours").Labels("Day", "Hours"), func(s def.Field) bool { return s.KeyLabel == "Day" && s.ValueLabel == "Hours" }, "key value labels"},
		{field.Text("name").Help("Shown on the site").Placeholder("Acme"), func(s def.Field) bool {
			return s.Help == "Shown on the site" && s.Placeholder == "Acme"
		}, "help, placeholder"},
		{field.Select("city").Searchable(), func(s def.Field) bool { return s.Searchable }, "searchable"},
		{field.BelongsTo("category_id", "categories").Display("title"), func(s def.Field) bool {
			return s.Resource == "categories" && s.Display == "title" && s.Searchable && s.Label == "Category"
		}, "belongs to"},
		{field.Text("code").Required().Min(2).Max(8).Unique("companies", "code"), func(s def.Field) bool {
			return s.Rules.Required && *s.Rules.Min == 2 && *s.Rules.Max == 8 && s.Rules.Unique == "companies.code"
		}, "rules"},
	}
	for _, c := range checks {
		if !c.ok(specOf(c.f)) {
			t.Errorf("%s: %+v", c.what, specOf(c.f))
		}
	}
	if patternOf(field.Text("code").Regex(`^[A-Z]+$`)).MatchString("abc") {
		t.Error("Regex pattern matched lower case")
	}
}
