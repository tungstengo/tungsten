package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

type TabCompanies struct{ admin.Base[Company] }

func (TabCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies", SoftDeletes: true} }
func (TabCompanies) Table() []column.Column { return []column.Column{column.Text("name").Searchable()} }
func (TabCompanies) Form() []field.Field    { return []field.Field{field.Text("name")} }
func (TabCompanies) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("live", "Live").Where("published", true),
		admin.NewTab("no_email", "No email").WhereNull("contact_email"),
		admin.NewTab("first", "First").WhereLt("id", 2),
		admin.NewTab("first_two", "First two").WhereLe("id", 2),
		admin.NewTab("later", "Later").WhereGe("id", 2),
	}
}
func (TabCompanies) Filters() []filter.Filter {
	return []filter.Filter{filter.NumberRange("id"), filter.Text("city")}
}

func newTabApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{TabCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	email := "a@example.com"
	for _, c := range []Company{
		{Name: "Ada", City: "İzmir", Published: true},
		{Name: "Bora", City: "Ankara", Published: true, ContactEmail: &email},
		{Name: "Cem", City: "Bursa"},
	} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func TestTabs(t *testing.T) {
	client := newTabApp(t)
	client.DeleteJSON("/admin/api/r/companies/3").AssertSuccessful()

	client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.tabs.0.name", "live")
	client.GetJSON("/admin/api/r/companies?tab=live").AssertJSONPath("total", 2)
	client.GetJSON("/admin/api/r/companies?tab=no_email").AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Ada")
	client.GetJSON("/admin/api/r/companies?tab=nope").AssertJSONPath("total", 2)
	client.GetJSON("/admin/api/r/companies?tab=live&search=bor").AssertJSONPath("total", 1)

	client.GetJSON("/admin/api/r/companies/counts").AssertOK().
		AssertJSONPath("all", 2).
		AssertJSONPath("tabs.live", 2).
		AssertJSONPath("tabs.no_email", 1).
		AssertJSONPath("tabs.first", 1).
		AssertJSONPath("tabs.first_two", 2).
		AssertJSONPath("tabs.later", 1).
		AssertJSONPath("trash", 1)
}

func TestNumberRangeAndTextFilters(t *testing.T) {
	client := newTabApp(t)
	client.GetJSON("/admin/api/r/companies?filter[id][min]=2").AssertJSONPath("total", 2)
	client.GetJSON("/admin/api/r/companies?filter[id][min]=2&filter[id][max]=2").AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Bora")
	client.GetJSON("/admin/api/r/companies?filter[id][max]=x").AssertJSONPath("total", 3)
	client.GetJSON("/admin/api/r/companies?filter[city]=ANK").AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Bora")
}

type badTab struct{ admin.Base[Company] }

func (badTab) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (badTab) Table() []column.Column { return []column.Column{column.Text("name")} }
func (badTab) Tabs() []admin.Tab      { return []admin.Tab{admin.NewTab("x", "X").Where("nope", 1)} }

func TestTabOnUnknownColumnFailsAtStartup(t *testing.T) {
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{admin.New(func(c *admin.Config) {
		c.Resources = []admin.Resource{badTab{}}
	})}})
	if err == nil {
		t.Fatal("Register accepted a tab on an unknown column")
	}
}
