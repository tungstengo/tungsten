package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// HiddenCategories may not be viewed at all.
type HiddenCategories struct{ admin.Base[Category] }

func (HiddenCategories) Meta() admin.Meta       { return admin.Meta{Slug: "categories"} }
func (HiddenCategories) Table() []column.Column { return []column.Column{column.Text("name")} }
func (HiddenCategories) Can(*web.Request, admin.Op, *Category) error {
	return auth.Deny("no")
}

func TestPickersRespectTheRelatedResourcesCan(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, HiddenCategories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	cat := category(t, client, "Secret")

	client.GetJSON("/admin/api/r/companies/options/category_id?q=sec").AssertOK().AssertJSONMissingPath("data.0")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "Ankara", "category_id": cat}).
		AssertUnprocessable().AssertJSONPath("errors.category_id.0.rule", "exists")
}

func TestSettingsPartialSaveAndVisibleTo(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Settings = []field.Field{
				field.Text("site_name").Required(),
				field.Toggle("maintenance"),
				field.Text("api_note").VisibleTo(func(r *web.Request) bool { return r.URL.Query().Get("boss") == "1" }),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	client.PatchJSON("/admin/api/settings?boss=1", map[string]any{"site_name": "A", "maintenance": true, "api_note": "x"}).AssertOK()

	// A save that sends one setting leaves the others as they were...
	client.PatchJSON("/admin/api/settings", map[string]any{"site_name": "B"}).AssertOK()
	client.GetJSON("/admin/api/settings?boss=1").
		AssertJSONPath("data.site_name", "B").
		AssertJSONPath("data.maintenance", true).
		AssertJSONPath("data.api_note", "x")

	// …and a hidden setting is neither shown nor written.
	client.GetJSON("/admin/api/settings").AssertJSONMissingPath("data.api_note").AssertJSONMissingPath("form.2")
	client.PatchJSON("/admin/api/settings", map[string]any{"api_note": "changed"}).AssertOK()
	client.GetJSON("/admin/api/settings?boss=1").AssertJSONPath("data.api_note", "x")
}
