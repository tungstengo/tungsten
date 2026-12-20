package admin_test

import (
	"encoding/json"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
)

// StampCompanies has an action of each kind. Its Can reads the record for a
// row action, as an app's may: it was never asked about one without.
type StampCompanies struct{ admin.Base[Company] }

func (StampCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (StampCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (StampCompanies) Actions() []action.Action {
	done := func(*web.Request, action.Input) (action.Result, error) { return action.Message("done"), nil }
	return []action.Action{
		action.Row("stamp", "Stamp").Handle(done),
		action.Bulk("sort", "Sort").Handle(done),
		action.Header("open", "Open").Handle(done),
		action.Header("close", "Close").Handle(done),
	}
}
func (StampCompanies) Can(r *web.Request, op admin.Op, c *Company) error {
	if op != admin.OpAction {
		return nil
	}
	switch admin.ActionName(r) {
	case "open":
		return nil
	case "close":
		return auth.Deny("Not this one.")
	}
	return auth.Allow(c.Name != "Locked")
}

// deniedActions are the actions the schema marks as not for this user.
func deniedActions(t *testing.T, client *laraveltest.Client) map[string]bool {
	t.Helper()
	var s struct {
		Resources []struct {
			Actions []struct {
				Name   string
				Label  string
				Denied bool
			}
		}
	}
	if err := json.Unmarshal([]byte(client.GetJSON("/admin/api/schema").AssertOK().Body), &s); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, a := range s.Resources[0].Actions {
		if a.Label == "" && (a.Name == "stamp" || a.Name == "close") {
			t.Errorf("%s has lost its label, which the activity log shows", a.Name)
		}
		out[a.Name] = a.Denied
	}
	return out
}

func TestActionsAUserMayNotRunAreMarked(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) { c.Resources = []admin.Resource{StampCompanies{}} })
	seed(t, client, 1)
	check := func(who string, want map[string]bool) {
		t.Helper()
		got := deniedActions(t, client)
		for name, denied := range want {
			if got[name] != denied {
				t.Errorf("%s: %s denied = %v, want %v", who, name, got[name], denied)
			}
		}
	}

	// The editor's role may view and update, not run actions.
	signIn(t, client, "user@example.com")
	check("editor", map[string]bool{"stamp": true, "sort": true, "open": true, "close": true})
	client.PostJSON("/admin/api/r/companies/actions/stamp", map[string]any{"ids": []any{1}}).AssertForbidden()
	client.PostJSON("/admin/api/r/companies/actions/open", map[string]any{}).AssertForbidden()

	// With the right, what is left out is what Can refuses without a record.
	signIn(t, client, "admin@example.com")
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"companies": []any{"view", "action"}}}).AssertOK()
	signIn(t, client, "user@example.com")
	check("editor with the right", map[string]bool{"stamp": false, "sort": false, "open": false, "close": true})
	client.PostJSON("/admin/api/r/companies/actions/stamp", map[string]any{"ids": []any{1}}).AssertOK()
	client.PostJSON("/admin/api/r/companies/actions/open", map[string]any{}).AssertOK()
	client.PostJSON("/admin/api/r/companies/actions/close", map[string]any{}).AssertForbidden()
}
