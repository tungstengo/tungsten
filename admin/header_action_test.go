package admin_test

import (
	"errors"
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

// RenameCompanies has a header action that renames every company's city;
// actions are allowed only while allowActions is true.
type RenameCompanies struct{ admin.Base[Company] }

var allowActions = true

func (RenameCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (RenameCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (RenameCompanies) Can(r *web.Request, op admin.Op, c *Company) error {
	if op == admin.OpAction && !allowActions {
		return auth.Deny("no actions")
	}
	return nil
}
func (RenameCompanies) Actions() []action.Action {
	return []action.Action{
		action.Header("rename_city", "Rename city").Confirm().
			Form(field.Text("from").Required(), field.Text("to").Required()).
			Handle(func(r *web.Request, in action.Input) (action.Result, error) {
				if in.IDs != nil {
					return action.Result{}, errors.New("a header action got ids")
				}
				n, err := model.Query[Company]().WhereEq("city", in.Values.String("from")).Update(r, db.Values{"city": in.Values.String("to")})
				return action.Message("%d renamed", n), err
			}),
	}
}

func TestHeaderAction(t *testing.T) {
	allowActions = true
	t.Cleanup(func() { allowActions = true })
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{RenameCompanies{}}
			c.ActivityLog = true
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	seed(t, client, 3) // Ankara, İzmir, Bursa

	client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.actions.0.header", true)

	// No ids needed; the form's rules apply.
	client.PostJSON("/admin/api/r/companies/actions/rename_city", map[string]any{"values": map[string]any{"from": "Ankara"}}).
		AssertUnprocessable().AssertJSONPath("errors.to.0.rule", "required")
	client.PostJSON("/admin/api/r/companies/actions/rename_city", map[string]any{"values": map[string]any{"from": "Ankara", "to": "Angora"}}).
		AssertOK().AssertJSONPath("message", "1 renamed")
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "city": "Angora"})

	// One activity entry, for the resource rather than a record.
	client.GetJSON("/admin/api/activity").AssertJSONPath("data.0.action", "rename_city").AssertJSONPath("data.0.record_id", "")

	// The resource-wide Can decides.
	allowActions = false
	client.PostJSON("/admin/api/r/companies/actions/rename_city", map[string]any{"values": map[string]any{"from": "Bursa", "to": "Prusa"}}).
		AssertForbidden()
	client.AssertDatabaseHas("companies", db.Values{"id": 3, "city": "Bursa"})
}
