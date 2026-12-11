package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type MoveCompanies struct{ admin.Base[Company] }

func (MoveCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (MoveCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (MoveCompanies) Form() []field.Field    { return []field.Field{field.Text("name")} }
func (MoveCompanies) Actions() []action.Action {
	return []action.Action{
		action.Bulk("move", "Move").
			Form(field.BelongsTo("category_id", "categories").Required(), field.Text("reason").Max(10)).
			Handle(func(r *web.Request, in action.Input) (action.Result, error) {
				n, err := model.Query[Company]().WhereIn("id", in.IDs).Update(r, db.Values{"category_id": in.Values["category_id"]})
				return action.Message("%d moved (%v)", n, in.Values["reason"]), err
			}),
	}
}

func TestActionWithForm(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{MoveCompanies{}, Categories{}}
			c.ActivityLog = true
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	seed(t, client, 2)
	cafe := category(t, client, "Cafe")

	client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.actions.1.form.0.name", "category_id")
	client.GetJSON("/admin/api/r/companies/options/category_id?q=caf").AssertOK().AssertJSONPath("data.0.label", "Cafe")

	client.PostJSON("/admin/api/r/companies/actions/move", map[string]any{"ids": []any{1, 2}, "values": map[string]any{"reason": "far too long"}}).
		AssertUnprocessable().
		AssertJSONPath("errors.category_id.0.rule", "required").
		AssertJSONPath("errors.reason.0.rule", "max_length")
	client.PostJSON("/admin/api/r/companies/actions/move", map[string]any{"ids": []any{1}, "values": map[string]any{"category_id": 99}}).
		AssertUnprocessable().AssertJSONPath("errors.category_id.0.rule", "exists")
	client.AssertDatabaseMissing("companies", db.Values{"category_id": cafe})

	client.PostJSON("/admin/api/r/companies/actions/move", map[string]any{"ids": []any{1, 2}, "values": map[string]any{"category_id": cafe, "reason": "tidy"}}).
		AssertOK().AssertJSONPath("message", "2 moved (tidy)")
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "category_id": cafe})
	client.GetJSON("/admin/api/activity?resource=companies&record=1").AssertJSONPath("data.0.action", "move").
		AssertJSONPath("data.0.changes.reason", "tidy").
		AssertJSONPath("data.0.changes.category_id", "Cafe")
}
