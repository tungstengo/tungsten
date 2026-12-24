package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// sameNames gives its actions names in pairs.
type sameNames struct{ admin.Base[Company] }

func (sameNames) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (sameNames) Table() []column.Column { return []column.Column{column.Text("name")} }
func (sameNames) Actions() []action.Action {
	ran := func(which string) action.Handler {
		return func(_ *web.Request, in action.Input) (action.Result, error) {
			return action.Message("%s on %d", which, len(in.IDs)), nil
		}
	}
	return []action.Action{
		action.Row("retry", "Retry").Handle(ran("row")),
		action.Bulk("retry", "Retry").Handle(ran("bulk")),
		// The other way round, and with a header button as well.
		action.Bulk("sync", "Sync").Handle(ran("bulk")),
		action.Row("sync", "Sync").Handle(ran("row")),
		action.Header("sync", "Sync all").Handle(ran("header")),
		action.Row("alone", "Alone").Handle(ran("row")),
		// Only the second opens with the record's values.
		action.Bulk("rename", "Rename").Form(field.Text("name")).Handle(ran("bulk")),
		action.Row("rename", "Rename").Form(field.Text("name")).FromRecord().Handle(ran("row")),
	}
}

// A Row and a Bulk action may share a name, as the queue plugin's Retry
// does: one record or many, the action that can run on them runs.
func TestActionsOfOneName(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{sameNames{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	seed(t, client, 3)

	for _, c := range []struct {
		name string
		ids  []any
		want string
	}{
		{"retry", []any{1}, "row on 1"},
		{"retry", []any{1, 2, 3}, "bulk on 3"},
		{"sync", []any{1}, "bulk on 1"},
		{"sync", []any{1, 2}, "bulk on 2"},
		{"sync", nil, "header on 0"},
		{"alone", []any{2, 2}, "row on 1"},
	} {
		client.PostJSON("/admin/api/r/companies/actions/"+c.name, map[string]any{"ids": c.ids}).
			AssertOK().AssertJSONPath("message", c.want)
	}

	// An action that is only a row's still takes one record, and no fewer.
	client.PostJSON("/admin/api/r/companies/actions/alone", map[string]any{"ids": []any{1, 2}}).
		AssertUnprocessable().AssertJSONPath("message", "This action runs on one record at a time.")
	client.PostJSON("/admin/api/r/companies/actions/alone", map[string]any{"ids": []any{}}).
		AssertUnprocessable().AssertJSONPath("message", "Send between 1 and 1000 ids.")
	client.PostJSON("/admin/api/r/companies/actions/nothing", map[string]any{"ids": []any{1}}).AssertNotFound()

	client.GetJSON("/admin/api/r/companies/actions/rename/values/1").AssertOK().AssertJSONPath("values.name", "Company 01")
	client.GetJSON("/admin/api/r/companies/actions/retry/values/1").AssertNotFound()
}
