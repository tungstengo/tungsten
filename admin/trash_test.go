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

// TrashCompanies keeps deleted companies in a trash.
type TrashCompanies struct{ admin.Base[Company] }

func (TrashCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies", SoftDeletes: true} }

func (TrashCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }

func (TrashCompanies) Form() []field.Field { return []field.Field{field.Text("name")} }

// newTrashApp returns the client and the IDs of Ada and Bora.
func newTrashApp(t *testing.T) (*laraveltest.Client, int64, int64) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{TrashCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	ada, bora := Company{Name: "Ada", City: "İzmir"}, Company{Name: "Bora", City: "İzmir"}
	for _, c := range []*Company{&ada, &bora} {
		if err := model.Create(client.Context(), c); err != nil {
			t.Fatal(err)
		}
	}
	return client, ada.ID, bora.ID
}

func TestDeleteMovesToTrash(t *testing.T) {
	client, ada, _ := newTrashApp(t)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.soft_deletes", true).
		AssertJSONPath("resources.0.actions.1.name", "restore").
		AssertJSONPath("resources.0.actions.1.trash", true)

	client.DeleteJSON(recordURL("companies", ada)).AssertSuccessful()
	client.AssertDatabaseHas("companies", db.Values{"id": ada, "name": "Ada"}) // still there, in the trash

	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Bora")
	client.GetJSON("/admin/api/r/companies?trashed=1").AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Ada")
	client.GetJSON(recordURL("companies", ada)).AssertNotFound()
}

func TestRestoreAndForceDelete(t *testing.T) {
	client, ada, bora := newTrashApp(t)
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{ada, bora}}).AssertOK()

	// Restore works only on trashed records, force delete too.
	client.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": []any{ada}}).AssertOK()
	client.GetJSON("/admin/api/r/companies").AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Ada")
	client.PostJSON("/admin/api/r/companies/actions/force_delete", map[string]any{"ids": []any{ada}}).AssertNotFound()

	client.PostJSON("/admin/api/r/companies/actions/force_delete", map[string]any{"ids": []any{bora}}).AssertOK()
	client.AssertDatabaseMissing("companies", db.Values{"id": bora})
	client.GetJSON("/admin/api/r/companies?trashed=1").AssertJSONPath("total", 0)
}

func TestNoTrashWithoutSoftDeletes(t *testing.T) {
	client := newApp(t, allow)
	ids := seed(t, client, 2)

	client.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": []any{ids[0]}}).AssertNotFound()
	client.GetJSON("/admin/api/r/companies?trashed=1").AssertJSONPath("total", 2)
}

// GuardedCompanies refuses to delete Bora, so a bulk delete with Bora in it
// must delete nothing.
type GuardedCompanies struct{ admin.Base[Company] }

func (GuardedCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (GuardedCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (GuardedCompanies) Form() []field.Field    { return []field.Field{field.Text("name")} }
func (GuardedCompanies) Can(_ *web.Request, op admin.Op, c *Company) error {
	if op == admin.OpDelete && c != nil && c.Name == "Bora" {
		return auth.Deny("Bora stays.")
	}
	return nil
}

func TestBulkDeleteIsAllOrNothing(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{GuardedCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	var ids []any
	for _, name := range []string{"Ada", "Bora", "Cem"} {
		c := Company{Name: name}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": ids}).AssertForbidden()
	client.AssertDatabaseCount("companies", 3)
}
