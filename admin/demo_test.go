package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

func TestDemoAccountsShowOnlyWhenSet(t *testing.T) {
	// A real app: no accounts on the sign-in page.
	newAuthApp(t).Get("/admin/login").AssertOK().AssertDontSee("data-demo")

	demo := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.DemoAccounts = []admin.DemoAccount{{Label: "Manager", Email: "manager@example.com", Password: "password"}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	demo.Get("/admin/login").AssertOK().
		AssertSee(`data-demo="[{&#34;label&#34;:&#34;Manager&#34;,&#34;email&#34;:&#34;manager@example.com&#34;,&#34;password&#34;:&#34;password&#34;}]"`)
}

// An app with no authentication guard on its web routes could sign no one
// in: the sign-in page and the sign-in say what to add.
func TestThePanelNamesAMissingAuthGuard(t *testing.T) {
	client := newApp(t, nil)
	client.Get("/admin/login").AssertServerError()
	client.PostJSON("/admin/api/login", map[string]any{"email": "a@example.com", "password": "x"}).AssertServerError()
}

func withDemo(c *admin.Config) {
	c.Profile = admin.Profile[User]()
	c.TwoFactor = admin.TwoFactor[User]()
	c.PasswordReset = admin.PasswordReset[User]()
	c.DemoAccounts = []admin.DemoAccount{{Label: "Admin", Email: "admin@example.com", Password: "password"}}
}

// A demo account is shared: its password, email, two-factor sign-in and
// reset links stay as the sign-in page shows them, whoever signs in.
func TestDemoAccountsStayAsTheSignInPageShowsThem(t *testing.T) {
	client := newAuthApp(t, withDemo)
	emails := mailtest.New(client)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()

	client.PatchJSON("/admin/api/profile", map[string]any{"password": "taken-over", "current_password": "password"}).AssertForbidden()
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Someone"}).AssertForbidden()
	for _, path := range []string{"enable", "confirm", "disable", "recovery-codes"} {
		client.PostJSON("/admin/api/two-factor/"+path, map[string]any{"password": "password"}).AssertForbidden()
	}
	// The rest of the panel is the visitor's to try.
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Mavi", "city": "Bursa"}).AssertCreated()

	// No reset link goes out for it, and the answer is the one any address gets.
	for _, spelling := range []string{"admin@example.com", "Admin@Example.com"} {
		client.PostJSON("/admin/api/password/forgot", map[string]any{"email": spelling}).AssertOK().AssertJSONPath("sent", true)
	}
	if n := len(emails.Queued[auth.ResetPasswordEmail]()); n != 0 {
		t.Errorf("%d reset emails for a demo account", n)
	}
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
}

// A user that a demo visitor makes, or gives a new password, is still that
// visitor: signed in with it, the refusals hold.
func TestDemoVisitorsStayDemoInTheAccountsTheyMake(t *testing.T) {
	client := newAuthApp(t, withDemo, func(c *admin.Config) { c.Resources = append(c.Resources, demoStaff{}) })
	signIn := func(email, password string) *laraveltest.Client {
		t.Helper()
		browser := client.NewBrowser()
		browser.PostJSON("/admin/api/login", map[string]any{"email": email, "password": password}).AssertOK()
		return browser
	}
	profile := map[string]any{"name": "Someone"}
	staff := func(name string) map[string]any {
		return map[string]any{"name": name, "email": name + "@example.com", "password": "my-own-secret", "is_admin": true}
	}

	visitor := signIn("admin@example.com", "password")
	visitor.PostJSON("/admin/api/r/demo-staff", staff("mine")).AssertCreated()

	made := signIn("mine@example.com", "my-own-secret")
	made.PatchJSON("/admin/api/profile", profile).AssertForbidden()
	// Nor does an account they make pass it on.
	made.PostJSON("/admin/api/r/demo-staff", staff("next")).AssertCreated()
	signIn("next@example.com", "my-own-secret").PatchJSON("/admin/api/profile", profile).AssertForbidden()
	// The demo account's own row stays closed to all of them.
	made.PatchJSON("/admin/api/r/demo-staff/1", map[string]any{"password": "taken-over"}).AssertForbidden()

	// A user that was there before is the visitor's once they set its password.
	visitor.PatchJSON("/admin/api/r/demo-staff/2", map[string]any{"password": "my-own-secret", "is_admin": true}).AssertOK()
	signIn("user@example.com", "my-own-secret").PatchJSON("/admin/api/profile", profile).AssertForbidden()
}

// demoStaff are the app's users, with the right to the panel.
type demoStaff struct{ admin.Base[User] }

func (demoStaff) Meta() admin.Meta       { return admin.Meta{Slug: "demo-staff"} }
func (demoStaff) Table() []column.Column { return []column.Column{column.Text("name")} }
func (demoStaff) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Email("email"), field.Password("password"), field.Toggle("is_admin")}
}

// Signed in on the app's own page, a demo account is known by the email
// Config.User reports.
func TestDemoAccountsSignedInElsewhere(t *testing.T) {
	client := newAuthApp(t, withDemo)
	client.PostJSON("/app-login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Someone"}).AssertForbidden()
}

// Without Config.User, the panel's sign-in marks the user: their later
// sessions, from the app's own sign-in included, are known too.
func TestDemoAccountsWithoutConfigUser(t *testing.T) {
	client := newAuthApp(t, withDemo, func(c *admin.Config) { c.User = nil })
	other := client.NewBrowser()
	other.PostJSON("/app-login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	other.PatchJSON("/admin/api/profile", map[string]any{"name": "Before"}).AssertOK() // not known yet

	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Someone"}).AssertForbidden()
	other.PatchJSON("/admin/api/profile", map[string]any{"name": "Someone"}).AssertForbidden()
}
