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
	"github.com/tungstengo/tungsten/admin/field"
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

// SinceCategory names a category by the time it was made, and picks a
// company by the day it was founded.
type SinceCategory struct{ Companies }

func (SinceCategory) Table() []column.Column {
	return []column.Column{column.Text("name"), column.BelongsTo("category_id", "categories").Display("created_at")}
}

func (SinceCategory) Form() []field.Field {
	return []field.Field{field.Text("name"), field.BelongsTo("category_id", "companies").Display("founded_on")}
}

// A relation shown by a time reads to the minute with its zone, and one
// shown by a day is that day: not Go's own long form.
func TestARelationShownByItsTime(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{SinceCategory{}, Categories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
	category := Category{Name: "Hotels", CreatedAt: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)} // 19:00 the day before in New York
	if err := model.Create(client.Context(), &category); err != nil {
		t.Fatal(err)
	}
	founded := time.Date(1999, 3, 14, 0, 0, 0, 0, time.UTC)
	company := Company{Name: "Acme", City: "Ankara", Secret: "tok", CategoryID: &category.ID, FoundedOn: &founded}
	if err := model.Create(client.Context(), &company); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/r/companies?tz=America/New_York").AssertOK().
		AssertSee(`"2026-12-27 19:00 EST"`).AssertDontSee("+0000")
	client.GetJSON("/admin/api/r/companies/options/category_id?tz=America/New_York").AssertOK().
		AssertSee(`"1999-03-14"`).AssertDontSee("00:00")
}
