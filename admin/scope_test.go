package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// CityCompanies shows a user only their own city's companies (the X-City
// header stands in for the signed-in user) and guards writes by role.
type CityCompanies struct{ admin.Base[Company] }

func (CityCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }

func (CityCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }

func (CityCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Text("city")}
}

func (CityCompanies) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	return q.WhereEq("city", r.Header.Get("X-City"))
}

func (CityCompanies) Can(r *web.Request, op admin.Op, c *Company) error {
	role := r.Header.Get("X-Role")
	switch {
	case role == "none":
		return auth.Allow(false)
	case op == admin.OpCreate && role == "viewer":
		return auth.Allow(false)
	case op == admin.OpDelete && c != nil && c.Published:
		return auth.Deny("Published companies cannot be deleted.")
	}
	return nil
}

func newScopedApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{CityCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	for _, c := range []Company{
		{Name: "Ada", City: "İzmir", Published: true}, // 1
		{Name: "Bora", City: "İzmir"},                 // 2
		{Name: "Cem", City: "Ankara"},                 // 3
	} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	return client.WithHeader("X-City", "İzmir")
}

func TestQueryScopesEverything(t *testing.T) {
	client := newScopedApp(t)

	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 2)
	client.GetJSON("/admin/api/dashboard").AssertOK().AssertJSONPath("resources.0.total", 2)

	// Cem is in Ankara: to this user it does not exist...
	client.GetJSON("/admin/api/r/companies/3").AssertNotFound()
	client.PatchJSON("/admin/api/r/companies/3", map[string]any{"name": "x"}).AssertNotFound()
	client.DeleteJSON("/admin/api/r/companies/3").AssertNotFound()
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{2, 3}}).AssertNotFound()
	client.AssertDatabaseHas("companies", db.Values{"id": 3, "name": "Cem"})
}

func TestCanGuardsRecords(t *testing.T) {
	client := newScopedApp(t)

	client.DeleteJSON("/admin/api/r/companies/1").AssertForbidden()
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{1}}).AssertForbidden()
	client.DeleteJSON("/admin/api/r/companies/2").AssertNoContent()
	client.AssertDatabaseHas("companies", db.Values{"id": 1})
}

func TestCanGuardsCreate(t *testing.T) {
	viewer := newScopedApp(t).WithHeader("X-Role", "viewer")

	viewer.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.can.create", false).
		AssertJSONPath("resources.0.can.update", true)
	viewer.PostJSON("/admin/api/r/companies", map[string]any{"name": "Yeni", "city": "İzmir"}).AssertForbidden()
	viewer.AssertDatabaseCount("companies", 3)
}

func TestCanHidesResource(t *testing.T) {
	none := newScopedApp(t).WithHeader("X-Role", "none")

	none.GetJSON("/admin/api/schema").AssertOK().AssertJSONCount("resources", 0)
	none.GetJSON("/admin/api/dashboard").AssertOK().AssertJSONCount("resources", 0)
	none.GetJSON("/admin/api/r/companies").AssertForbidden()
	none.GetJSON("/admin/api/r/companies/1").AssertForbidden()
}

// Counts and totals are cached by their SQL and its arguments, so a scope
// that depends on the user is part of the key. Two users asking within the
// cache's lifetime must each get their own numbers, never the other's: if a
// scope ever stopped reaching the SQL, this would show one user's count to
// another.
func TestCachedCountsFollowEachUsersScope(t *testing.T) {
	izmir := newScopedApp(t)
	ankara := izmir.WithHeader("X-City", "Ankara")
	for range 2 { // the second round answers from the cache
		izmir.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 2)
		ankara.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 1)
		izmir.GetJSON("/admin/api/dashboard").AssertOK().AssertJSONPath("resources.0.total", 2)
		ankara.GetJSON("/admin/api/dashboard").AssertOK().AssertJSONPath("resources.0.total", 1)
	}
}
