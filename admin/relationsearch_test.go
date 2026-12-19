package admin_test

import (
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
)

// FoundByCategory lists companies; its category column is searchable, so a
// company is found by its category's name.
type FoundByCategory struct{ Companies }

func (FoundByCategory) Table() []column.Column {
	return []column.Column{
		column.Text("name").Searchable(),
		column.BelongsTo("category_id", "categories").Display("name").Searchable(),
	}
}

// ClosedCategories may not be seen: searching by them finds nothing.
type ClosedCategories struct{ Categories }

func (ClosedCategories) Can(*web.Request, admin.Op, *Category) error {
	return auth.Deny("Not yours.")
}

// SecretNameCategories show no one their names.
type SecretNameCategories struct{ Categories }

func (SecretNameCategories) Table() []column.Column {
	return []column.Column{column.Text("name").VisibleTo(func(*web.Request) bool { return false })}
}

func newRelationSearchApp(t *testing.T, categories admin.Resource) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{FoundByCategory{}, categories}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
}

func addCompanyIn(t *testing.T, client *laraveltest.Client, name string, category int64) {
	t.Helper()
	c := Company{Name: name, City: "Ankara", Secret: "tok", CategoryID: &category, CreatedAt: time.Now().UTC()}
	if err := model.Create(client.Context(), &c); err != nil {
		t.Fatal(err)
	}
}

// A reservation is found by its guest's name: here, a company by its
// category's, alongside its own name.
func TestASearchableRelationMatchesItsName(t *testing.T) {
	client := newRelationSearchApp(t, Categories{})
	cafe, bakery := category(t, client, "Café"), category(t, client, "Bakery")
	addCompanyIn(t, client, "Blue Door", cafe)
	addCompanyIn(t, client, "Red Door", bakery)
	addCompanyIn(t, client, "Bakery Lane", cafe)

	client.GetJSON("/admin/api/r/companies?search=caf").AssertOK().
		AssertJSONPath("total", 2)
	client.GetJSON("/admin/api/r/companies?search=bakery").AssertOK().
		AssertJSONPath("total", 2) // Red Door by its category, Bakery Lane by its name
	client.GetJSON("/admin/api/r/companies?search=door").AssertOK().
		AssertJSONPath("total", 2)
}

// A related resource the user may not see lends its names to no search.
func TestASearchableRelationKeepsItsResourcesRules(t *testing.T) {
	client := newRelationSearchApp(t, ClosedCategories{})
	addCompanyIn(t, client, "Blue Door", category(t, client, "Café"))

	client.GetJSON("/admin/api/r/companies?search=caf").AssertOK().AssertJSONPath("total", 0)
	client.GetJSON("/admin/api/r/companies?search=blue").AssertOK().AssertJSONPath("total", 1)
}

// A name hidden from the user is not matched either: a search must not
// reveal, one guess at a time, what the list hides.
func TestASearchableRelationKeepsItsHiddenNames(t *testing.T) {
	client := newRelationSearchApp(t, SecretNameCategories{})
	addCompanyIn(t, client, "Blue Door", category(t, client, "Café"))

	client.GetJSON("/admin/api/r/companies?search=caf").AssertOK().AssertJSONPath("total", 0)
}
