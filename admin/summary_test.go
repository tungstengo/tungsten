package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/filter"
)

// SumCompanies totals category_id, the fixture's one number column.
type SumCompanies struct{ admin.Base[Company] }

func (SumCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (SumCompanies) Table() []column.Column {
	return []column.Column{column.Text("name").Searchable(), column.Number("category_id").Sum().Avg()}
}
func (SumCompanies) Filters() []filter.Filter { return []filter.Filter{filter.Text("city")} }

func TestColumnSummaries(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{SumCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	n := func(v int64) *int64 { return &v }
	for _, c := range []Company{
		{Name: "Ada", City: "İzmir", CategoryID: n(10)},
		{Name: "Bora", City: "İzmir", CategoryID: n(20)},
		{Name: "Cem", City: "Bursa", CategoryID: n(60)},
		{Name: "Deniz", City: "Bursa"}, // empty: left out of the average
	} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}

	// Totals cover every page, not just the one shown.
	client.GetJSON("/admin/api/r/companies?per_page=1").AssertOK().
		AssertJSONPath("summary.category_id.sum", 90).
		AssertJSONPath("summary.category_id.avg", 30)
	client.GetJSON("/admin/api/r/companies?filter[city]=İzm").
		AssertJSONPath("summary.category_id.sum", 30).
		AssertJSONPath("summary.category_id.avg", 15)
	// With no rows the sum is 0 and there is no average.
	client.GetJSON("/admin/api/r/companies?search=nobody").
		AssertJSONPath("summary.category_id.sum", 0).
		AssertJSONMissingPath("summary.category_id.avg")
}
