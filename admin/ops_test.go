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
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// NarrowCompanies may view, create, update and delete, but none of the
// near operations: restore, force delete, export, import, nor the "erase"
// action. Each used to borrow its permission from a near one.
type NarrowCompanies struct{ admin.Base[Company] }

func (NarrowCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", SoftDeletes: true, Import: true}
}
func (NarrowCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (NarrowCompanies) Form() []field.Field    { return []field.Field{field.Text("name")} }
func (NarrowCompanies) Actions() []action.Action {
	done := func(*web.Request, action.Input) (action.Result, error) { return action.Message("done"), nil }
	return []action.Action{
		action.Bulk("stamp", "Stamp").Handle(done),
		action.Bulk("erase", "Erase").Handle(done),
	}
}
func (NarrowCompanies) Can(r *web.Request, op admin.Op, _ *Company) error {
	switch op {
	case admin.OpRestore, admin.OpForceDelete, admin.OpExport, admin.OpImport:
		return auth.Deny("Not here.")
	case admin.OpAction:
		if admin.ActionName(r) == "erase" {
			return auth.Deny("Not this one.")
		}
	}
	return nil
}

func TestEachOperationHasItsOwnPermission(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{NarrowCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	for _, name := range []string{"Ada", "Bora"} {
		if err := model.Create(client.Context(), &Company{Name: name, City: "İzmir"}); err != nil {
			t.Fatal(err)
		}
	}

	// The schema tells the screen what to offer.
	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.can.delete", true).
		AssertJSONPath("resources.0.can.restore", false).
		AssertJSONPath("resources.0.can.force_delete", false).
		AssertJSONPath("resources.0.can.export", false).
		AssertJSONPath("resources.0.can.import", false)

	// Deleting is allowed; taking it back out of the trash is not.
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{1}}).AssertOK()
	client.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": []any{1}}).AssertForbidden()
	client.PostJSON("/admin/api/r/companies/actions/force_delete", map[string]any{"ids": []any{1}}).AssertForbidden()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "name": "Ada"})

	// Viewing the list does not let one download it, nor creating import.
	client.GetJSON("/admin/api/r/companies").AssertOK()
	client.Get("/admin/api/r/companies/export").AssertForbidden()
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name\nCem\n")).AssertForbidden()
	client.Get("/admin/api/r/companies/import/template").AssertForbidden() // it names the form's fields
	client.AssertDatabaseMissing("companies", db.Values{"name": "Cem"})

	// ActionName tells one action from another.
	client.PostJSON("/admin/api/r/companies/actions/stamp", map[string]any{"ids": []any{2}}).AssertOK()
	client.PostJSON("/admin/api/r/companies/actions/erase", map[string]any{"ids": []any{2}}).AssertForbidden()
}
