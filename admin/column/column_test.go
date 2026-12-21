package column_test

import (
	"testing"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// specOf reads a column's definition as the panel does.
func specOf(c column.Column) def.Column {
	return def.Bridges.Column.(func(column.Column) def.Column)(c)
}

// Every builder lands in the spec the panel sends.
func TestColumnSpecs(t *testing.T) {
	checks := []struct {
		col  column.Column
		ok   func(def.Column) bool
		what string
	}{
		{column.Image("logo").Disk("s3"), func(s def.Column) bool { return s.Type == "image" && s.Disk == "s3" }, "image disk"},
		{column.Image("logo"), func(s def.Column) bool { return s.Disk == "public" }, "image default disk"},
		{column.Color("brand"), func(s def.Column) bool { return s.Type == "color" && s.Label == "Brand" }, "color"},
		{column.Markdown("body"), func(s def.Column) bool { return s.Type == "markdown" }, "markdown"},
		{column.Toggle("live"), func(s def.Column) bool { return s.Type == "toggle" }, "toggle"},
		{column.Boolean("live"), func(s def.Column) bool { return s.Type == "boolean" }, "boolean"},
		{column.Date("seen_at").Since(), func(s def.Column) bool { return s.Type == "date" && s.Since }, "since"},
		{column.Text("cost").HiddenByDefault(), func(s def.Column) bool { return s.Hidden }, "hidden"},
		{column.Money("price").Currency("eur"), func(s def.Column) bool { return s.Currency == "EUR" }, "currency upper-cased"},
		{column.Badge("live").Map(map[any]string{true: "Live", 0: "Off"}), func(s def.Column) bool {
			return s.Map["true"] == "Live" && s.Map["0"] == "Off"
		}, "map keys as text"},
		{column.Text("name").Label("Title").Sortable().Searchable(), func(s def.Column) bool {
			return s.Label == "Title" && s.Sortable && s.Searchable
		}, "label, sortable, searchable"},
	}
	for _, c := range checks {
		if !c.ok(specOf(c.col)) {
			t.Errorf("%s: %+v", c.what, specOf(c.col))
		}
	}
}
