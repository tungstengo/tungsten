package admin

import (
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

func TestCheckLayout(t *testing.T) {
	text := field.Text
	tests := []struct {
		name   string
		fields []field.Field
		err    string
	}{
		{"flat", []field.Field{text("a"), field.Section("S").Columns(3), text("b").Span(2)}, ""},
		{"tabs", []field.Field{field.Tab("One"), text("a"), field.Section("S"), text("b"), field.Tab("Two"), text("c")}, ""},
		{"steps", []field.Field{field.Step("One"), text("a"), field.Step("Two"), text("b")}, ""},
		{"mixed", []field.Field{field.Tab("One"), text("a"), field.Step("Two"), text("b")}, "not both"},
		{"field first", []field.Field{text("a"), field.Tab("One"), text("b")}, "before the first tab"},
		{"empty tab", []field.Field{field.Tab("One"), field.Tab("Two"), text("b")}, `tab "One" has no fields`},
		{"empty last step", []field.Field{field.Step("One"), text("a"), field.Step("Two"), field.Section("S")}, `step "Two" has no fields`},
		{"wide grid", []field.Field{field.Section("S").Columns(6), text("a")}, "1 to 4"},
	}
	for _, tt := range tests {
		err := checkLayout(tt.fields)
		switch {
		case tt.err == "" && err != nil:
			t.Errorf("%s: %v", tt.name, err)
		case tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)):
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.err)
		}
	}
}

func TestLayoutMarkersAreNotInputs(t *testing.T) {
	for _, f := range []field.Field{field.Section("S"), field.Tab("T"), field.Step("S")} {
		if fieldDef(f).IsInput() {
			t.Errorf("%s is an input", fieldDef(f).Type)
		}
	}
}

type tableWithSection struct{ Base[struct{ ID int64 }] }

func (tableWithSection) Meta() Meta { return Meta{Slug: "x"} }
func (tableWithSection) Table() []column.Column {
	return []column.Column{column.Section("Oops"), column.Text("id")}
}

func TestSectionsStayOutOfTables(t *testing.T) {
	p := &Panel{cfg: Config{Resources: []Resource{tableWithSection{}}}}
	if err := p.checkDetails(); err == nil || !strings.Contains(err.Error(), "sections belong in Detail()") {
		t.Fatalf("checkDetails = %v", err)
	}
}

func TestCheckRepeater(t *testing.T) {
	ok := field.Repeater("r").Schema(field.Text("a"), field.Toggle("b"))
	if err := checkRepeater("x", ok); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]field.Field{
		"no schema": field.Repeater("r"),
		"file":      field.Repeater("r").Schema(field.File("f")),
		"unique":    field.Repeater("r").Schema(field.Text("a").Unique("t", "a")),
		"twice":     field.Repeater("r").Schema(field.Text("a"), field.Text("a")),
	} {
		if err := checkRepeater("x", f); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRepeaterSubFieldsCannotBeHiddenOneByOne(t *testing.T) {
	f := field.Repeater("branches").Schema(field.Text("name"), field.Text("secret").VisibleTo(func(*web.Request) bool { return false }))
	if err := checkRepeater("companies", f); err == nil || !strings.Contains(err.Error(), "VisibleTo") {
		t.Fatalf("a hidden sub-field passed: %v", err)
	}
}
