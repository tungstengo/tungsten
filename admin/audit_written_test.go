package admin_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// The tests of what the second review before 0.1 found about writing and
// signing in.

// renamed has only the name to edit. Between the panel's reading of a
// record and its write, somebody else's request lands.
type renamed struct {
	Companies
	meanwhile func(*web.Request)
}

func (renamed) Form() []field.Field { return []field.Field{field.Text("name").Required()} }
func (c renamed) Can(r *web.Request, op admin.Op, m *Company) error {
	// Can is asked about the record as it would be saved just before the
	// write: the last moment the app's own code sees.
	if op == admin.OpUpdate && m != nil && m.Name == "Renamed" {
		c.meanwhile(r)
	}
	return nil
}

// An edit writes the fields of its form, not the whole row: what another
// request changed meanwhile in the other columns stays.
func TestAnEditWritesOnlyItsForm(t *testing.T) {
	client := askApp(t, renamed{meanwhile: func(r *web.Request) {
		if _, err := db.Table("companies").Update(r, db.Values{"published": true, "api_token": "rotated"}); err != nil {
			t.Error(err)
		}
	}}, Categories{})
	id := putCompanies(t, client, Company{Name: "Acme", City: "Rize", Password: "x", Secret: "first"})[0]
	client.PatchJSON(recordURL("companies", id), map[string]any{"name": "Renamed"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": id, "name": "Renamed", "published": true, "api_token": "rotated", "city": "Rize"})
}

// paidOnce pays an order back; its When keeps out one already paid.
type paidOnce struct {
	Companies
	pay func()
}

func (paidOnce) Table() []column.Column { return []column.Column{column.Text("name")} }
func (x paidOnce) Actions() []action.Action {
	refund := func(r *web.Request, in action.Input) (action.Result, error) {
		for _, id := range in.IDs {
			x.pay()
			if _, err := model.Query[Company]().WhereEq("id", id).Update(r, db.Values{"published": true}); err != nil {
				return action.Result{}, err
			}
		}
		return action.Message("paid"), nil
	}
	return []action.Action{
		action.Bulk("refund", "Refund").When("published", false).Handle(refund),
		action.Row("refund_one", "Refund").When("published", false).Handle(refund),
	}
}

// A record named several times in one request is one record, however its id
// is written, and an action on one record runs on no more.
func TestAnActionRunsOnEachRecordOnce(t *testing.T) {
	paid := 0
	client := askApp(t, paidOnce{pay: func() { paid++ }}, Categories{})
	ids := putCompanies(t, client, Company{Name: "One"}, Company{Name: "Two"}, Company{Name: "Three"})
	run := func(action string, ids ...any) int {
		return client.PostJSON("/admin/api/r/companies/actions/"+action, map[string]any{"ids": ids}).Status
	}
	if got := run("refund", ids[0], ids[0], strconv.FormatInt(ids[0], 10), ids[1]); got != http.StatusOK || paid != 2 {
		t.Errorf("two records, one of them named three times: %d, paid %d times", got, paid)
	}
	for _, c := range []struct {
		action string
		ids    []any
	}{
		{"refund", []any{ids[2], "0" + strconv.FormatInt(ids[2], 10)}},
		{"refund", []any{"+" + strconv.FormatInt(ids[2], 10)}},
		{"refund_one", []any{ids[2], ids[1]}},
	} {
		if got := run(c.action, c.ids...); got != http.StatusUnprocessableEntity {
			t.Errorf("%s of %v: %d, want 422", c.action, c.ids, got)
		}
	}
	if paid != 2 {
		t.Errorf("a refused request paid: %d", paid)
	}
	if got := run("refund_one", ids[2], ids[2]); got != http.StatusOK || paid != 3 {
		t.Errorf("one record on its own: %d, paid %d times", got, paid)
	}
}

// remembering is an app with a front page and a sign-in of its own that
// may remember.
func remembering(t *testing.T, change func(*admin.Config)) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/", func(r *web.Request) *web.Response { return web.JSON(map[string]string{"id": auth.ID(r)}) })
			route.Post("/app-login", func(r *web.Request) *web.Response {
				if err := auth.Attempt(r, "admin@example.com", "password", true); err != nil {
					return web.Fail(err)
				}
				return web.JSON(map[string]bool{"ok": true})
			})
		}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			change(c)
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &User{Name: "Ada", Email: "admin@example.com", Password: hashed}); err != nil {
		t.Fatal(err)
	}
	return client
}

// With an idle timeout a remember-me cookie does not open the panel, also
// when another page of the app began the session with it.
func TestARememberedSessionDoesNotOpenAnIdlePanel(t *testing.T) {
	for name, front := range map[string]bool{"straight to the panel": false, "by the app's front page": true} {
		t.Run(name, func(t *testing.T) {
			client := remembering(t, withIdleTimeout)
			client.Freeze()
			client.PostJSON("/app-login", nil).AssertOK().AssertCookiePresent("remember_web")
			client.GetJSON("/admin/api/me").AssertOK()
			client.Travel(3 * time.Hour) // the session is over, the cookie is not
			if front {
				client.GetJSON("/").AssertOK().AssertJSONPath("id", "1")
			}
			client.GetJSON("/admin/api/r/companies").AssertUnauthorized()
			signIn(t, client, "admin@example.com")
			client.GetJSON("/admin/api/r/companies").AssertOK()
		})
	}
}

// Without the timeout the cookie works as the app means it to.
func TestARememberedSessionOpensAPanelWithoutATimeout(t *testing.T) {
	client := remembering(t, func(*admin.Config) {})
	client.Freeze()
	client.PostJSON("/app-login", nil).AssertOK()
	client.Travel(3 * time.Hour)
	client.GetJSON("/").AssertOK()
	client.GetJSON("/admin/api/r/companies").AssertOK()
}

// outside is a plugin with an address in the panel and one in the app, both
// under admin.Super.
type outside struct{}

func (outside) Name() string { return "outside" }
func (outside) Register(r *admin.Registry) error {
	open := func(r *web.Request) *web.Response {
		if err := admin.Super(r); err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]bool{"open": true})
	}
	r.Routes(func(route *routing.Router) { route.Get("/open", open) })
	r.App().Web(func(route *routing.Router, _ *config.Config) { route.Get("/outside", open) })
	return nil
}

// admin.Super knows the user from the panel's own check: on an address
// outside the panel it lets no one in.
func TestSuperIsForThePanelsOwnAddresses(t *testing.T) {
	for name, roles := range map[string]bool{"with roles": true, "without": false} {
		t.Run(name, func(t *testing.T) {
			client := newAuthApp(t, func(c *admin.Config) {
				if roles {
					withRoles(c)
				}
				c.Plugins = []admin.Plugin{outside{}}
			})
			client.GetJSON("/admin/plugins/outside/open").AssertUnauthorized()
			client.GetJSON("/outside").AssertForbidden()
			signIn(t, client, "admin@example.com")
			client.GetJSON("/admin/plugins/outside/open").AssertOK()
			client.GetJSON("/outside").AssertForbidden()
			if roles {
				signIn(t, client, "user@example.com")
				client.GetJSON("/admin/plugins/outside/open").AssertForbidden()
			}
		})
	}
}

// A setting shown read-only keeps its value, whatever is sent for it.
func TestAReadOnlySettingIsNotWritten(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Settings = []field.Field{field.Text("plan").Default("free").ReadOnly(), field.Text("site_name")}
	})
	if err := db.Table("admin_settings").Insert(client.Context(), db.Values{"name": "plan", "value": `"pro"`, "updated_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/settings", map[string]any{"plan": "enterprise", "site_name": "Harbour"}).AssertSuccessful()
	client.AssertDatabaseHas("admin_settings", db.Values{"name": "plan", "value": `"pro"`})
	client.AssertDatabaseHas("admin_settings", db.Values{"name": "site_name", "value": `"Harbour"`})
}

// A user makes so many dashboards and no more; deleting one makes room, and
// another user's are not counted.
func TestDashboardsHaveAnEnd(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) { c.Dashboards = true })
	signIn(t, client, "user@example.com")
	last := ""
	for i := range 50 {
		var made struct{ ID json.Number }
		if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/dashboards", map[string]any{"name": fmt.Sprint("Board ", i)}).AssertCreated().Body), &made); err != nil {
			t.Fatal(err)
		}
		last = made.ID.String()
	}
	more := map[string]any{"name": "One more"}
	client.PostJSON("/admin/api/dashboards", more).AssertUnprocessable().
		AssertJSONPath("errors.name.0.rule", "max_dashboards").AssertJSONPath("errors.name.0.value", 50.0)
	client.DeleteJSON("/admin/api/dashboards/" + last).AssertSuccessful()
	client.PostJSON("/admin/api/dashboards", more).AssertCreated()
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/dashboards", more).AssertCreated()
}

// The password was right, the code is still to come: a new password in
// between ends that sign-in, as it ends the account's sessions.
func TestANewPasswordEndsASignInThatWaitsForItsCode(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	client.Freeze()
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, client.Now())}).AssertOK()
	client.Travel(2 * time.Minute)
	code := map[string]any{"code": admin.TOTPCode(setup.Secret, client.Now())}

	other := client.NewBrowser()
	other.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
	hashed, err := hash.Make(client.Context(), "a new password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("users").WhereEq("email", "admin@example.com").Update(client.Context(), db.Values{"password": hashed}); err != nil {
		t.Fatal(err)
	}
	other.PostJSON("/admin/api/login/two-factor", code).AssertUnprocessable().AssertJSONPath("restart", "1")
	other.GetJSON("/admin/api/schema").AssertUnauthorized()

	other.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "a new password"}).AssertJSONPath("two_factor", true)
	other.PostJSON("/admin/api/login/two-factor", code).AssertOK()
	other.GetJSON("/admin/api/schema").AssertOK()
}

// A field that holds a list takes 500 values. Many more are refused at
// once, not compared with each other for seconds.
func TestAListOfValuesHasAnEnd(t *testing.T) {
	client := askApp(t, auditCompanies{
		table: []column.Column{column.Text("name")},
		form:  []field.Field{field.Text("name"), field.Tags("notes")},
	}, Categories{})
	tags := func(n int) string {
		out := make([]string, n)
		for i := range out {
			out[i] = strconv.FormatInt(int64(i+50_000), 36)
		}
		return strings.Join(out, ",")
	}
	company := func(name, tags string) map[string]any {
		return map[string]any{"name": name, "notes": tags}
	}
	client.PostJSON("/admin/api/r/companies", company("Many", tags(500)+","+tags(500))).AssertCreated()
	client.PostJSON("/admin/api/r/companies", company("Too many", tags(501))).AssertUnprocessable().
		AssertJSONPath("errors.notes.0.rule", "max_items").AssertJSONPath("errors.notes.0.value", 500.0)
	start := time.Now()
	client.PostJSON("/admin/api/r/companies", company("Far too many", tags(40_000))).AssertUnprocessable()
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a refusal took %s", took)
	}
}

// The code step lets in no one whom the timeout keeps out: opened by the
// cookie alone, the sign-in page asks for the password again.
func TestARememberedSessionDoesNotOpenAnIdlePanelWithACode(t *testing.T) {
	client := remembering(t, func(c *admin.Config) { withIdleTimeout(c); withTwoFactor(c) })
	client.Freeze()
	owner := client.NewBrowser()
	signIn(t, owner, "admin@example.com")
	var setup struct{ Secret string }
	decode(t, owner.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body, &setup)
	owner.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now())}).AssertOK()
	enter := func(b *laraveltest.Client, after time.Duration) *webtest.Response {
		return b.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now().Add(after))})
	}

	// While the sign-in lasts, its code opens the panel.
	client.PostJSON("/app-login", nil).AssertOK()
	client.Get("/admin/login").AssertOK()
	// Held for the code, and gone for longer than the timeout.
	client.Travel(16 * time.Minute)
	enter(client, 16*time.Minute).AssertJSONPath("restart", "1")
	client.GetJSON("/admin/api/me").AssertUnauthorized()

	client.PostJSON("/app-login", nil).AssertOK().AssertCookiePresent("remember_web")
	client.Travel(3 * time.Hour) // the session is over, the cookie is not
	client.Get("/admin/login?next=/admin/r/companies").AssertRedirect("/admin/login?idle=1&next=%2Fadmin%2Fr%2Fcompanies")
	enter(client, 3*time.Hour+16*time.Minute).AssertJSONPath("restart", "1")
	client.GetJSON("/admin/api/me").AssertUnauthorized()

	// In time, it does open it.
	client.PostJSON("/app-login", nil).AssertOK()
	client.Get("/admin/login").AssertOK()
	enter(client, 3*time.Hour+16*time.Minute).AssertOK()
	client.GetJSON("/admin/api/me").AssertOK()
}
