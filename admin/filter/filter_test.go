package filter_test

import (
	"testing"

	"github.com/tungstengo/tungsten/admin/filter"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// specOf reads a filter's definition as the panel does.
func specOf(f filter.Filter) def.Filter {
	return def.Bridges.Filter.(func(filter.Filter) def.Filter)(f)
}

func TestSelectOptions(t *testing.T) {
	for range 20 {
		opts := specOf(filter.Select("city").Options(map[string]string{"b": "Same", "a": "Same", "z": "Ankara"})).Options
		if len(opts) != 3 || opts[0].Value != "z" || opts[1].Value != "a" || opts[2].Value != "b" {
			t.Fatalf("options = %+v", opts)
		}
	}
	if opts := specOf(filter.Select("size").Options([]string{"S"})).Options; len(opts) != 1 || opts[0].Label != "S" {
		t.Fatalf("options = %+v", opts)
	}
	given := []filter.Option{{Value: "x", Label: "X"}}
	f := filter.Select("x").Options(given)
	given[0].Label = "Changed"
	if specOf(f).Options[0].Label != "X" {
		t.Fatal("the filter shares the caller's slice")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Options(42) did not panic")
		}
	}()
	filter.Select("x").Options(42)
}

func TestFilterSpecs(t *testing.T) {
	if s := specOf(filter.BelongsTo("category_id", "categories").Label("Type").Display("title")); s.Label != "Type" || s.Display != "title" || s.Resource != "categories" {
		t.Errorf("belongs to: %+v", s)
	}
	if s := specOf(filter.Boolean("live").Labels("Live", "Draft")); s.TrueLabel != "Live" || s.FalseLabel != "Draft" {
		t.Errorf("boolean labels: %+v", s)
	}
	if s := specOf(filter.Tags("tags")); s.Shared != "tags" {
		t.Errorf("tags pool: %+v", s)
	}
	if s := specOf(filter.Tags("tags", "amenities")); s.Shared != "amenities" {
		t.Errorf("tags named pool: %+v", s)
	}
}
