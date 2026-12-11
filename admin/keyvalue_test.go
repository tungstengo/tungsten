package admin_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type HourCompanies struct{ admin.Base[Company] }

func (HourCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (HourCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.KeyValue("notes")}
}
func (HourCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.KeyValue("notes").Keys("Mon", "Tue").MaxItems(3)}
}

func TestKeyValue(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{HourCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	pairs := []any{
		map[string]any{"key": " Tue ", "value": "10–17"},
		map[string]any{"key": "", "value": ""}, // an empty row is dropped
		map[string]any{"key": "Mon", "value": "09–18"},
	}
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": pairs}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": `[{"key":"Tue","value":"10–17"},{"key":"Mon","value":"09–18"}]`})

	for _, bad := range []any{
		[]any{map[string]any{"key": "", "value": "x"}},
		[]any{map[string]any{"key": "Mon", "value": "a"}, map[string]any{"key": "Mon", "value": "b"}},
		"not json",
		map[string]any{"key": "Mon"},
	} {
		client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bad", "notes": bad}).
			AssertUnprocessable().AssertJSONPath("errors.notes.0.rule", "key_value")
	}
	four := []any{}
	for _, k := range []string{"a", "b", "c", "d"} {
		four = append(four, map[string]any{"key": k, "value": "1"})
	}
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bad", "notes": four}).
		AssertUnprocessable().AssertJSONPath("errors.notes.0.rule", "max_items").AssertJSONPath("errors.notes.0.value", 3)

	// Clearing every pair empties the column.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"notes": []any{}}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": nil})

	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"notes": pairs}).AssertOK()
	csv := client.Get("/admin/api/r/companies/export").AssertOK().Body
	if !strings.Contains(csv, "Tue: 10–17; Mon: 09–18") {
		t.Errorf("export = %q, want the pairs as text", csv)
	}
}
