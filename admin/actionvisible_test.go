package admin_test

import (
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
)

// VisibleTo on an action, asked as both: the clerk, whom Can would let run
// it, neither finds nor runs it, and learns nothing by it of a record; the
// manager does all of that.
func TestAnActionIsForWhoMaySeeIt(t *testing.T) {
	manager, clerk := newBothApp(t)
	const base = "/admin/api/r/companies/"
	one := map[string]any{"ids": []any{1}, "values": map[string]any{"notes": "for old times", "agreed_with": 1}}
	for _, s := range []bothSides{
		// The clerk gets its name, for the log, and no more.
		{path: "/admin/api/schema", both: []string{`"name":"waive"`, `"name":"audit"`}, managers: []string{"agreed_with", `"header":true`, `"from_record":true`}},
		// That it does not apply to a record would tell what its When reads.
		{path: "/admin/api/r/companies", both: []string{"Shop Ours"}, managers: []string{`"_unavailable":["waive"]`}},
		{path: "/admin/api/view/companies/1", both: []string{"Shop Ours"}, managers: []string{`"_unavailable":["waive"]`}},
		{path: base + "options/agreed_with", managers: []string{"Bakers"}, refused: 404},
	} {
		s.check(t, manager, clerk)
	}

	clerk.PostJSON(base+"actions/call", map[string]any{"ids": []any{1}}).AssertOK()
	bothSides{path: base + "actions/waive/values/1", managers: []string{`"notes":"called"`}, refused: 404}.check(t, manager, clerk)
	for _, run := range []struct {
		name  string
		body  map[string]any
		notes string
	}{{"waive", one, "waived"}, {"audit", map[string]any{}, "audited"}} {
		clerk.PostJSON(base+"actions/"+run.name, run.body).AssertNotFound()
		clerk.AssertDatabaseMissing("companies", db.Values{"id": 1, "notes": run.notes})
		manager.PostJSON(base+"actions/"+run.name, run.body).AssertOK()
		manager.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": run.notes})
	}
	// Both may read that it was done; what was filled in is the manager's.
	bothSides{path: "/admin/api/activity?resource=companies&record=1", both: []string{`"waive"`}, managers: []string{"for old times"}}.check(t, manager, clerk)
}

// twoWays has two actions of one name, one for each of them, and one that
// works in the trash.
type twoWays struct{ bothCompanies }

func (twoWays) Can(*web.Request, admin.Op, *Company) error { return nil }

func (twoWays) Actions() []action.Action {
	says := func(message string) action.Handler {
		return func(*web.Request, action.Input) (action.Result, error) { return action.Message("%s", message), nil }
	}
	return []action.Action{
		action.Row("send", "Send").VisibleTo(manages).Handle(says("as the manager")),
		action.Row("send", "Send").VisibleTo(func(r *web.Request) bool { return !manages(r) }).Handle(says("as the clerk")),
	}
}

func TestOfTwoActionsOfOneNameEachGetsTheirs(t *testing.T) {
	manager, clerk := newBothApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{twoWays{}, Categories{}} })
	for who, c := range map[string]*laraveltest.Client{"the manager": manager, "the clerk": clerk} {
		c.PostJSON("/admin/api/r/companies/actions/send", map[string]any{"ids": []any{1}}).AssertOK().AssertJSONPath("message", "as "+who)
	}
}

// binned may be restored by nobody: its trash is for who may see the action
// that works there.
type binned struct{ bothCompanies }

func (binned) Can(_ *web.Request, op admin.Op, _ *Company) error {
	return auth.Allow(op != admin.OpRestore && op != admin.OpForceDelete)
}

func (binned) Actions() []action.Action {
	return []action.Action{action.Row("shred", "Shred").InTrash().VisibleTo(manages).
		Handle(func(*web.Request, action.Input) (action.Result, error) { return action.Message("done"), nil })}
}

func TestATrashOpensForWhoMaySeeItsAction(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{binned{}, Categories{}}
	})
	for email, status := range map[string]int{"admin@example.com": 200, "user@example.com": 403} {
		t.Run(strings.Split(email, "@")[0], func(t *testing.T) {
			signIn(t, client, email)
			client.GetJSON("/admin/api/r/companies?trashed=1").AssertStatus(status)
			client.PostJSON("/admin/api/logout", nil)
		})
	}
}
