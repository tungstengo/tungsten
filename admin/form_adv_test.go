package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// RuleCompanies exercises Default, ReadOnly, VisibleWhen and the
// create/edit-only fields.
type RuleCompanies struct{ admin.Base[Company] }

func (RuleCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (RuleCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (RuleCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.Select("city").Options([]string{"Ankara", "İzmir"}).Default("Ankara"),
		field.Select("tier").Options([]string{"free", "gold"}).Default("free"),
		field.Textarea("notes").Required().VisibleWhen("tier", "gold"),
		field.Text("slug").ReadOnly().Default("fixed"),
		field.Text("color").OnlyOnCreate(),
		field.Text("tags").OnlyOnEdit(),
	}
}

func newRuleApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{RuleCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
}

func TestDefaultsReadOnlyAndCreateOnly(t *testing.T) {
	client := newRuleApp(t)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.form.1.default", "Ankara").
		AssertJSONPath("resources.0.form.3.when.field", "tier").
		AssertJSONPath("resources.0.form.4.read_only", true).
		AssertJSONPath("resources.0.form.5.only", "create")

	// Defaults fill what a create leaves out; a read-only field takes its
	// default whatever the request says; an edit-only field is ignored.
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "slug": "hacked", "color": "#fff", "tags": "x"}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"name": "Ada", "city": "Ankara", "tier": "free", "slug": "fixed", "color": "#fff", "tags": nil})

	// On edit the read-only and create-only fields stay as they are.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"slug": "hacked", "color": "#000", "tags": "a"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "slug": "fixed", "color": "#fff", "tags": "a"})
}

func TestVisibleWhen(t *testing.T) {
	client := newRuleApp(t)

	// Hidden (tier free): notes is neither required nor written.
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": "ignored"}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": nil})

	// Shown (tier gold): notes is required.
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bora", "tier": "gold"}).
		AssertUnprocessable().AssertJSONPath("errors.notes.0.rule", "required")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bora", "tier": "gold", "notes": "VIP"}).AssertCreated()

	// An edit without tier reads the stored one: Bora is gold, so notes
	// still applies.
	client.PatchJSON("/admin/api/r/companies/2", map[string]any{"notes": ""}).
		AssertUnprocessable().AssertJSONPath("errors.notes.0.rule", "required")
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"notes": "still hidden"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": nil})
}

type numberCompanies struct{ admin.Base[Company] }

func (numberCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (numberCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (numberCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Number("category_id")}
}

func TestNumberIntoWholeNumberColumn(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{numberCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "category_id": "2,5"}).
		AssertUnprocessable().AssertJSONPath("errors.category_id.0.rule", "integer")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "category_id": "2"}).AssertCreated()
}

// GatedCompanies shows notes only when tier is gold, and tier is read-only.
type GatedCompanies struct{ admin.Base[Company] }

func (GatedCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (GatedCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (GatedCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name"),
		field.Text("tier").ReadOnly(),
		field.Textarea("notes").VisibleWhen("tier", "gold"),
	}
}

func TestVisibleWhenIgnoresFieldsTheUserCannotWrite(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{GatedCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	// Sending the read-only tier as "gold" must not unlock notes...
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "tier": "gold", "notes": "sneaky"}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "tier": nil, "notes": nil})
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"tier": "gold", "notes": "sneaky"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": nil})

	// …while a record whose stored tier is gold takes them.
	if _, err := db.Table("companies").WhereEq("id", 1).Update(client.Context(), db.Values{"tier": "gold"}); err != nil {
		t.Fatal(err)
	}
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"notes": "fine"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": "fine"})
}
