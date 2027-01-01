package admin

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type editableItems struct {
	Base[item]
	table []column.Column
	form  []field.Field
}

func (editableItems) Meta() Meta               { return Meta{Slug: "items"} }
func (e editableItems) Table() []column.Column { return e.table }
func (e editableItems) Form() []field.Field    { return e.form }

// readOnlyItems has no form at all.
type readOnlyItems struct{ Base[item] }

func (readOnlyItems) Meta() Meta { return Meta{Slug: "items"} }
func (readOnlyItems) Table() []column.Column {
	return []column.Column{column.Text("name").Editable()}
}

func TestEditableColumnsNeedAField(t *testing.T) {
	name := []column.Column{column.Text("name").Editable()}
	cases := map[string]struct {
		res  Resource
		want string
	}{
		"text field":   {editableItems{table: name, form: []field.Field{field.Text("name")}}, ""},
		"select field": {editableItems{table: []column.Column{column.Text("city").Editable()}, form: []field.Field{field.Select("city").Options([]string{"A"})}}, ""},
		"no form":      {readOnlyItems{}, "no field name"},
		"other name":   {editableItems{table: name, form: []field.Field{field.Text("title")}}, "no field name"},
		"markdown":     {editableItems{table: name, form: []field.Field{field.Markdown("name")}}, "its field is a markdown"},
		"read-only":    {editableItems{table: name, form: []field.Field{field.Text("name").ReadOnly()}}, "read-only, conditional or create-only"},
		"conditional":  {editableItems{table: name, form: []field.Field{field.Toggle("on"), field.Text("name").VisibleWhen("on", true)}}, "read-only, conditional or create-only"},
		"create-only":  {editableItems{table: name, form: []field.Field{field.Text("name").OnlyOnCreate()}}, "read-only, conditional or create-only"},
		"not editable": {editableItems{table: []column.Column{column.Text("name")}}, ""},
	}
	for label, c := range cases {
		err := (&Panel{cfg: Config{Resources: []Resource{c.res}}}).checkForms()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", label, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", label, err, c.want)
		}
	}
}

// A form may show the columns the panel keeps (id, timestamps, deleted_at)
// but never write them: writing deleted_at would trash a record past
// Can(OpDelete), writing id would move it.
func TestFormsDoNotWriteKeptColumns(t *testing.T) {
	name := []column.Column{column.Text("name")}
	for _, col := range keptColumns {
		bad := editableItems{table: name, form: []field.Field{field.Text("name"), field.Text(col)}}
		if err := (&Panel{cfg: Config{Resources: []Resource{bad}}}).checkForms(); err == nil || !strings.Contains(err.Error(), "writes a column the panel keeps") {
			t.Errorf("%s: got %v", col, err)
		}
		shown := editableItems{table: name, form: []field.Field{field.Text("name"), field.Text(col).ReadOnly()}}
		if err := (&Panel{cfg: Config{Resources: []Resource{shown}}}).checkForms(); err != nil {
			t.Errorf("%s ReadOnly: %v", col, err)
		}
	}
}

// The profile page writes each user's own row, and an action's form cannot
// upload: both are held to the same rules at startup.
func TestProfileAndActionFormsAreChecked(t *testing.T) {
	for name, cfg := range map[string]Config{
		"kept column in Profile": {Profile: Profile[item](field.Text("name"), field.Text("deleted_at"))},
		"file in Profile":        {Profile: Profile[item](field.Text("name"), field.File("avatar"))},
	} {
		if err := (&Panel{cfg: cfg}).checkForms(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := (&Panel{cfg: Config{Profile: Profile[item](field.Text("name"), field.Text("created_at").ReadOnly())}}).checkForms(); err != nil {
		t.Errorf("a ReadOnly kept column: %v", err)
	}
}

// A profile's save writes the user's own row: a field it has no column for
// stops the app, as in a resource's form, rather than the user's save.
func TestProfileFieldsMustBeStorable(t *testing.T) {
	for want, f := range map[string]field.Field{
		"": field.Text("name"),
		`Profile field "nmae" is not a column of item`:    field.Text("nmae"),
		`Profile field "pasword" is not a column of item`: field.Password("pasword"),
		"Profile field topics keeps its values outside":   field.Tags("topics").Shared(),
		"Profile field friends keeps its values outside":  field.BelongsToMany("friends", "items"),
	} {
		p := &Panel{cfg: Config{Profile: Profile[item](f)}}
		wantErr(t, want, p.checkForms(), want)
	}
}
