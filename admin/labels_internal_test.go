package admin

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Every string a definition sends to the browser is either a text, which
// labels.go says in the user's language, or one of the names and codes here.
// A new one fails this test until it is put on its side.
func TestEveryTextOfADefinitionIsSaid(t *testing.T) {
	said := []string{
		"Field.Label", "Field.Help", "Field.Placeholder", "Field.KeyLabel", "Field.ValueLabel", "Field.AddLabel", "Field.Options", "Field.Fields",
		"Column.Label", "Column.Help", "Column.Map",
		"Filter.Label", "Filter.TrueLabel", "Filter.FalseLabel", "Filter.Options",
		"Action.Label", "Action.Confirm", "Action.Form",
		"Page.Label", "Page.Group", "Page.Description",
		"Block.Label", "Block.Description", "Block.Submit", "Block.Confirm", "Block.Empty",
		"Widget.Label", "Widget.Description",
		"Option.Label", "TabSpec.Label", "DemoAccount.Label", "RelationSpec.Label",
		"themeSpec.Label", "themeSpec.Description", "matrixRole.Label", "matrixResource.Label", "matrixResource.Group",
		"resourceSchema.Label", "resourceSchema.Singular", "resourceSchema.Group", "resourceSchema.Form",
	}
	names := []string{
		"Field.Type", "Field.Component", "Field.Name", "Field.Resource", "Field.Display", "Field.Disk", "Field.Keys", "Field.From",
		"Field.Shared", "Field.Currency", "Field.Width", "Field.ItemLabel", "Field.Only",
		"Column.Type", "Column.Component", "Column.Name", "Column.Resource", "Column.Display", "Column.Disk", "Column.Summary", "Column.Tones", "Column.Shared", "Column.Currency",
		"Filter.Type", "Filter.Name", "Filter.Resource", "Filter.Display", "Filter.Shared", "Filter.Currency",
		"Action.Name", "Action.Icon",
		"Page.Slug", "Page.Icon", "Block.Type", "Block.Name",
		"Widget.Type", "Widget.Resource", "Widget.Component", "Widget.Currency",
		"TabSpec.Name", "DemoAccount.Email", "DemoAccount.Password", "RelationSpec.Resource", "RelationSpec.ForeignKey",
		"themeSpec.Name", "themeSpec.Pack", "matrixRole.Name", "matrixRole.Grants", "matrixResource.Slug",
		"resourceSchema.Slug", "resourceSchema.Icon", "resourceSchema.DefaultSort",
	}
	var found []string
	for _, v := range []any{
		def.Field{}, def.Column{}, def.Filter{}, def.Action{}, def.Page{}, def.Block{}, def.Widget{}, def.Option{},
		TabSpec{}, RelationSpec{}, DemoAccount{}, themeSpec{}, matrixRole{}, matrixResource{}, resourceSchema{},
	} {
		typ := reflect.TypeOf(v)
		for i := range typ.NumField() {
			f := typ.Field(i)
			if f.Tag.Get("json") == "-" || f.Tag.Get("json") == "" || !holdsText(f.Type) {
				continue
			}
			name := typ.Name() + "." + f.Name
			found = append(found, name)
			if slices.Contains(said, name) == slices.Contains(names, name) {
				t.Errorf("%s: say it in labels.go, or list it here among the names", name)
			}
		}
	}
	for _, name := range append(said, names...) {
		if !slices.Contains(found, name) {
			t.Errorf("%s is listed here, and no definition has it", name)
		}
	}
}

// holdsText: a string, or a list or a map of them. Options, fields and other
// definitions within one have a line of their own above.
func holdsText(typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.String:
		return true
	case reflect.Slice, reflect.Map:
		elem := typ.Elem()
		return elem == reflect.TypeOf(def.Option{}) || elem == reflect.TypeOf(def.Field{}) || holdsText(elem)
	default:
		return false
	}
}

// The parts of a panel few apps have together are looked through for
// admin:lang too.
func TestLabelsOfTenantsAndRoles(t *testing.T) {
	p := &Panel{cfg: Config{
		Tenancy: &Tenancy{Label: "Team"},
		Roles:   &Roles{Super: "owner", List: []Role{{Name: "clerk"}, {Name: "vip", Label: "$$$"}}},
	}}
	got := p.labels(t.Context())
	for _, want := range []string{"Team", "owner", "clerk", "Classic"} {
		if !slices.Contains(got, want) {
			t.Errorf("%q is missing from %q", want, got)
		}
	}
	if slices.Contains(got, "$$$") {
		t.Error("a label without a letter in it is not a text to translate")
	}
	if !slices.IsSorted(got) {
		t.Errorf("the labels are not in order: %q", got)
	}
}
