package admin_test

import (
	"encoding/json"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type BranchCompanies struct{ admin.Base[Company] }

func (BranchCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (BranchCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Repeater("notes").Label("Branches")}
}
func (BranchCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.Repeater("notes").Label("Branches").MaxItems(2).ItemLabel("city").Schema(
			field.Text("city").Required().Max(40),
			field.Text("phone").Regex(`^\d{4}$`),
			field.Number("staff").Default(1),
			field.Toggle("open"),
		),
	}
}

func newBranchApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{BranchCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
}

func TestRepeaterStoresCheckedItems(t *testing.T) {
	client := newBranchApp(t)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": []any{
		map[string]any{"city": " Bursa ", "phone": "1234", "open": "1"},
		map[string]any{"city": "İzmir", "staff": "7", "extra": "dropped"},
	}}).AssertCreated()
	// Each item is normalised like a form: trimmed text, numbers, booleans,
	// defaults filled, unknown keys dropped...
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": `[{"city":"Bursa","open":true,"phone":"1234","staff":1},{"city":"İzmir","open":false,"staff":7}]`})

	// No items is an empty column.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"notes": []any{}}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": nil})
}

func TestRepeaterReportsItemErrors(t *testing.T) {
	client := newBranchApp(t)

	body := client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": []any{
		map[string]any{"city": "Bursa"},
		map[string]any{"city": "", "phone": "12"},
	}}).AssertUnprocessable().Body
	var got struct {
		Errors map[string][]struct{ Rule string } `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	rule := func(key string) string {
		if e := got.Errors[key]; len(e) > 0 {
			return e[0].Rule
		}
		return ""
	}
	if rule("notes.1.city") != "required" || rule("notes.1.phone") != "regex" || rule("notes.0.city") != "" {
		t.Errorf("errors = %+v, want item 1's city and phone only", got.Errors)
	}

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": []any{
		map[string]any{"city": "a"}, map[string]any{"city": "b"}, map[string]any{"city": "c"},
	}}).AssertUnprocessable().AssertJSONPath("errors.notes.0.rule", "max_items")

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": "not a list"}).
		AssertUnprocessable().AssertJSONPath("errors.notes.0.rule", "repeater")
	client.AssertDatabaseCount("companies", 0)
}

func TestRepeaterInListsAndExports(t *testing.T) {
	client := newBranchApp(t)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": []any{
		map[string]any{"city": "Bursa", "phone": "1234"}, map[string]any{"city": "İzmir"},
	}}).AssertCreated()

	csv := client.Get("/admin/api/r/companies/export").AssertOK().Body
	if !strings.Contains(csv, "Bursa, 1234, 1, false; İzmir, 1, false") {
		t.Errorf("export = %q, want each branch's values in form order", csv)
	}
	client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.form.1.fields.0.name", "city").
		AssertJSONPath("resources.0.form.1.item_label", "city")
}
