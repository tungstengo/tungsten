package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
)

type SectionedCompanies struct{ admin.Base[Company] }

func (SectionedCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (SectionedCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Text("city")}
}
func (SectionedCompanies) Detail() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.Section("Where").Columns(3).Help("Shown on the map"),
		column.Text("city").Span(2),
	}
}

func TestDetailSections(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{SectionedCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	seed(t, client, 1)

	// The section travels to the page; the record's values do not include it.
	client.GetJSON("/admin/api/view/companies/1").AssertOK().
		AssertJSONPath("columns.1.type", "section").
		AssertJSONPath("columns.1.label", "Where").
		AssertJSONPath("columns.1.help", "Shown on the map").
		AssertJSONPath("columns.1.columns", 3).
		AssertJSONPath("columns.2.span", 2).
		AssertJSONPath("data", map[string]any{"id": 1, "name": "Company 01", "city": "Ankara"})
}
