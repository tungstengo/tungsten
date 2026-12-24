package admin_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
)

// binCompanies has an action of its own in the trash, which starts from the
// record and holds for İzmir's and Ankara's.
type binCompanies struct{ bothCompanies }

func (c binCompanies) Actions() []action.Action {
	return append(c.bothCompanies.Actions(),
		action.Bulk("label", "Label").AlsoRow().InTrash().FromRecord().When("city", "İzmir", "Ankara").
			Form(field.Text("notes"), field.Text("city").ReadOnly()).
			Handle(func(r *web.Request, in action.Input) (action.Result, error) {
				_, err := model.Query[Company]().WhereIn("id", in.IDs).Update(r, db.Values{"notes": in.Values["notes"]})
				return action.Message("done"), err
			}))
}

// An action InTrash runs on the trash alone, under the rules of the list:
// Query, Can, When and the form that opens with the record's values.
func TestAnActionInTheTrash(t *testing.T) {
	manager, clerk := newBothApp(t, func(c *admin.Config) { c.Resources[0] = binCompanies{} })
	const label = "/admin/api/r/companies/actions/label"
	run := func(notes string, ids ...any) map[string]any {
		return map[string]any{"ids": ids, "values": map[string]any{"notes": notes}}
	}

	// 3 is the clerk's in the trash, 4 the manager's.
	clerk.GetJSON(label+"/values/3").AssertOK().AssertJSONPath("values.city", "İzmir")
	clerk.PostJSON(label, run("shredded", 3)).AssertOK().AssertJSONPath("count", 1)
	clerk.AssertDatabaseHas("companies", db.Values{"id": 3, "notes": "shredded"})
	clerk.GetJSON(label + "/values/4").AssertNotFound()
	clerk.PostJSON(label, run("shredded", 4)).AssertNotFound()
	clerk.PostJSON(label, run("both", 3, 4)).AssertNotFound()
	clerk.AssertDatabaseMissing("companies", db.Values{"notes": "both"})
	manager.PostJSON(label, run("both", 3, 4)).AssertOK().AssertJSONPath("count", 2)
	clerk.AssertDatabaseHas("companies", db.Values{"id": 4, "notes": "both"})
	// The log names the record as it does in the list.
	manager.GetJSON("/admin/api/activity?resource=companies").AssertOK().
		AssertJSONPath("data.0.action", "label").AssertJSONPath("data.0.title", "Shop TheirBin")

	// Where When does not hold, it is refused in the trash too.
	if _, err := model.Query[Company]().WhereEq("id", 4).Update(manager.Context(), db.Values{"city": "Bursa"}); err != nil {
		t.Fatal(err)
	}
	manager.PostJSON(label, run("late", 4)).AssertForbidden()

	// A listed record is not in the trash, nor is a trashed one in the list.
	manager.PostJSON(label, run("listed", 1)).AssertNotFound()
	manager.GetJSON(label + "/values/1").AssertNotFound()
	manager.PostJSON("/admin/api/r/companies/actions/call", map[string]any{"ids": []any{3}}).AssertNotFound()
	clerk.AssertDatabaseMissing("companies", db.Values{"notes": "listed"})
	clerk.AssertDatabaseMissing("companies", db.Values{"notes": "called"})
}
