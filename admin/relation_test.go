package admin_test

import (
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

func TestSchemaHasDetailAndRelations(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.detail.0.name", "name").
		AssertJSONCount("resources.0.relations", 0).
		AssertJSONPath("resources.1.relations.0.resource", "companies").
		AssertJSONPath("resources.1.relations.0.foreign_key", "category_id").
		AssertJSONPath("resources.1.relations.0.label", "Companies")
}

func TestViewRecord(t *testing.T) {
	client := newApp(t, allow)
	cafe, _ := directory(t, client)

	client.GetJSON("/admin/api/view/companies/1").AssertOK().
		AssertJSONPath("data.name", "Ada Cafe").
		AssertJSONPath("data.category_id", cafe).
		AssertJSONPath("labels.category_id."+strconv.FormatInt(cafe, 10), "Cafe").
		AssertJSONPath("columns.0.name", "name").
		AssertDontSee("api_token")

	// Read-only resources have a detail page too.
	client.GetJSON("/admin/api/view/categories/"+strconv.FormatInt(cafe, 10)).AssertOK().AssertJSONPath("data.name", "Cafe")

	client.GetJSON("/admin/api/view/companies/999").AssertNotFound()
	client.GetJSON("/admin/api/view/nope/1").AssertNotFound()
	newApp(t, nil).GetJSON("/admin/api/view/companies/1").AssertUnauthorized()
}

// twiceCategories lists its companies twice: by category_id, and by the
// category's id kept in tier.
type twiceCategories struct{ Categories }

func (twiceCategories) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("companies", "category_id"), admin.HasMany("companies", "tier").Label("Second choice")}
}

// plainCompanies has no field for its category, lockedCompanies one that no
// one can change.
type (
	plainCompanies  struct{ admin.Base[Company] }
	lockedCompanies struct{ plainCompanies }
)

func (plainCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (plainCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (plainCompanies) Form() []field.Field    { return []field.Field{field.Text("name").Required()} }
func (lockedCompanies) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.BelongsTo("category_id", "categories").ReadOnly()}
}

func newRelatedApp(t *testing.T, resources ...admin.Resource) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = resources
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
}

// Two lists of the same resource on one page each show their own records.
func TestTwoRelationsToOneResource(t *testing.T) {
	client := newRelatedApp(t, plainCompanies{}, twiceCategories{})
	category(t, client, "Bakers")
	one, second := int64(1), "1"
	for _, c := range []Company{{Name: "First", CategoryID: &one}, {Name: "Second", Tier: &second}} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}

	const list = "/admin/api/r/companies?parent=categories&parent_id=1"
	client.GetJSON(list+"&parent_by=category_id").AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "First")
	client.GetJSON(list+"&parent_by=tier").AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Second")
	client.GetJSON(list).AssertOK().AssertJSONPath("data.0.name", "First")
	// Only by a column that a relation names.
	client.GetJSON(list + "&parent_by=city").AssertNotFound()
	client.GetJSON(list + "&parent_by=api_token").AssertNotFound()

	// New in the second list belongs to the second list.
	client.PostJSON(list+"&parent_by=tier", map[string]any{"name": "Third"}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"name": "Third", "tier": "1", "category_id": nil})
}

// New on a parent's page makes a record of that parent, whether or not the
// form has a field for it; a field the user can change decides itself.
func TestNewFromAParentBelongsToIt(t *testing.T) {
	const from = "/admin/api/r/companies?parent=categories&parent_id=1&parent_by=category_id"
	for name, companies := range map[string]admin.Resource{"no field": plainCompanies{}, "read-only": lockedCompanies{}} {
		t.Run(name, func(t *testing.T) {
			client := newRelatedApp(t, companies, Categories{})
			category(t, client, "Bakers")
			client.PostJSON(from, map[string]any{"name": "Ada", "category_id": 7}).AssertCreated()
			client.AssertDatabaseHas("companies", db.Values{"name": "Ada", "category_id": 1})
			// A parent that is not there, or not this resource's, is refused.
			client.PostJSON("/admin/api/r/companies?parent=categories&parent_id=99", map[string]any{"name": "Lost"}).AssertNotFound()
			client.PostJSON("/admin/api/r/companies?parent=companies&parent_id=1", map[string]any{"name": "Lost"}).AssertNotFound()
			client.AssertDatabaseCount("companies", 1)
		})
	}
	t.Run("a field", testNewFromAParentWithAField)
}

func testNewFromAParentWithAField(t *testing.T) {
	const from = "/admin/api/r/companies?parent=categories&parent_id=1&parent_by=category_id"
	client := newApp(t, allow)
	category(t, client, "Bakers")
	category(t, client, "Tailors")
	client.PostJSON(from, map[string]any{"name": "Bora", "city": "Ankara", "category_id": 2}).AssertCreated()
	client.PostJSON(from, map[string]any{"name": "Cem", "city": "Ankara"}).AssertCreated()
	client.PostJSON(from, map[string]any{"name": "Ece", "city": "Ankara", "category_id": ""}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"name": "Bora", "category_id": 2})
	client.AssertDatabaseHas("companies", db.Values{"name": "Cem", "category_id": 1})
	client.AssertDatabaseHas("companies", db.Values{"name": "Ece", "category_id": nil})
}

func TestRelationList(t *testing.T) {
	client := newApp(t, allow)
	cafe, garage := directory(t, client)

	client.GetJSON("/admin/api/r/companies?parent=categories&parent_id="+strconv.FormatInt(cafe, 10)).AssertOK().
		AssertJSONPath("total", 3)
	client.GetJSON("/admin/api/r/companies?parent=categories&parent_id="+strconv.FormatInt(garage, 10)+"&filter%5Bpublished%5D=1").AssertOK().
		AssertJSONPath("total", 1)

	// Only declared relations, and only parents that exist.
	client.GetJSON("/admin/api/r/companies?parent=companies&parent_id=1").AssertNotFound()
	client.GetJSON("/admin/api/r/categories?parent=companies&parent_id=1").AssertNotFound()
	client.GetJSON("/admin/api/r/companies?parent=categories&parent_id=999").AssertNotFound()
	client.GetJSON("/admin/api/r/companies?parent=nope&parent_id=1").AssertNotFound()
}
