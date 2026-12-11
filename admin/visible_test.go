package admin_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// boss is the only one who sees the tier: the ?boss=1 query string stands
// in for a role, so one client can ask as both.
func boss(r *web.Request) bool {
	return r.URL.Query().Get("boss") == "1" || r.Header.Get("X-Boss") == "1"
}

type SecretCompanies struct{ admin.Base[Company] }

func (SecretCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Search: []string{"tier"}}
}
func (SecretCompanies) Table() []column.Column {
	return []column.Column{column.Text("name").Searchable(), column.Text("tier").Sortable().VisibleTo(boss)}
}
func (SecretCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Text("tier").VisibleTo(boss)}
}
func (SecretCompanies) Filters() []filter.Filter {
	return []filter.Filter{filter.Text("tier"), filter.Text("city")}
}

func TestVisibleTo(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{SecretCompanies{}}
			c.ActivityLog = true
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	gold := "gold"
	for _, c := range []Company{{Name: "Ada", Tier: &gold}, {Name: "Bora"}} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}

	// The schema, the list, the record and the export leave the tier out...
	client.GetJSON("/admin/api/schema").AssertJSONMissingPath("resources.0.table.1").AssertJSONMissingPath("resources.0.form.1").
		AssertJSONMissingPath("resources.0.filters.1").AssertJSONPath("resources.0.filters.0.name", "city")
	client.GetJSON("/admin/api/schema?boss=1").AssertJSONPath("resources.0.table.1.name", "tier")
	client.GetJSON("/admin/api/r/companies").AssertJSONMissingPath("data.0.tier")
	client.GetJSON("/admin/api/r/companies/1").AssertJSONMissingPath("data.tier")
	client.GetJSON("/admin/api/view/companies/1").AssertJSONMissingPath("data.tier")
	if csv := client.Get("/admin/api/r/companies/export").Body; strings.Contains(csv, "gold") {
		t.Errorf("export leaks the tier: %q", csv)
	}

	// …and searching, filtering or sorting by it does nothing.
	client.GetJSON("/admin/api/r/companies?search=gold").AssertJSONPath("total", 0)
	client.GetJSON("/admin/api/r/companies?search=gold&boss=1").AssertJSONPath("total", 1)
	client.GetJSON("/admin/api/r/companies?filter[tier]=gold").AssertJSONPath("total", 2)
	client.GetJSON("/admin/api/r/companies?sort=tier").AssertJSONPath("sort", "")

	// Writing it is ignored for others.
	client.PatchJSON("/admin/api/r/companies/2", map[string]any{"name": "Bora", "tier": "gold"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "tier": nil})
	client.PatchJSON("/admin/api/r/companies/2?boss=1", map[string]any{"tier": "silver"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "tier": "silver"})

	// The boss's change is in the log, but not for others.
	client.GetJSON("/admin/api/activity?resource=companies&record=2&boss=1").AssertJSONPath("data.0.changes.tier.to", "silver")
	client.GetJSON("/admin/api/activity?resource=companies&record=2").AssertJSONMissingPath("data.0.changes")
}
