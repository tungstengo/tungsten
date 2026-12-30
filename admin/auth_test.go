package admin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

type User struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	IsAdmin       bool      `json:"is_admin"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// User implements auth.Authenticatable, as Laravel for Go's user model does.
func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string   { return u.Password }
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func createUsers(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.String("password")
		table.RememberToken()
		table.Boolean("is_admin")
		table.Text("two_factor").Nullable() // Laravel's own two-factor, see Holder
		table.SoftDeletes()                 // for the tests of a users resource with a trash
		table.Timestamps()
	})
}

// newAuthApp is a panel behind real sessions: admins may use it, other users
// may sign in to the app but not to the panel.
func newAuthApp(t *testing.T, extra ...func(*admin.Config)) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
		},
		// The app's own sign-in, outside the panel: some apps have one, and
		// the panel's protections must hold for sessions it starts too.
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Post("/app-login", func(r *web.Request) *web.Response {
				body := map[string]string{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				if err := auth.Attempt(r, body["email"], body["password"], false); err != nil {
					return web.Fail(err)
				}
				return web.JSON(map[string]bool{"ok": true})
			})
			route.Post("/switch/{id}", switchTo[User])
		}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error {
				u := auth.User[User](r)
				return auth.Allow(u != nil && u.IsAdmin)
			}
			c.User = func(r *web.Request) admin.UserInfo {
				u := auth.User[User](r)
				return admin.UserInfo{Name: u.Name, Email: u.Email}
			}
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			for _, change := range extra {
				change(c)
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.FakeDisk("public", "local"),
		resetIDs, laraveltest.RefreshDatabase)

	for _, u := range []User{
		{Name: "Ayşe Admin", Email: "admin@example.com", IsAdmin: true},
		{Name: "Can Customer", Email: "user@example.com"},
	} {
		hashed, err := hash.Make(client.Context(), "password")
		if err != nil {
			t.Fatal(err)
		}
		u.Password = hashed
		if err := model.Create(client.Context(), &u); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func TestLoginLogout(t *testing.T) {
	client := newAuthApp(t)

	client.GetJSON("/admin/api/schema").AssertUnauthorized()
	client.Get("/admin/r/companies").AssertRedirect("/admin/login?next=%2Fadmin%2Fr%2Fcompanies")
	client.Get("/admin/login").AssertOK().AssertSee(`id="admin"`)

	client.PostJSON("/admin/api/login", map[string]any{
		"email": "admin@example.com", "password": "password", "next": "/admin/r/companies",
	}).AssertOK().AssertJSONPath("redirect", "/admin/r/companies")

	client.GetJSON("/admin/api/me").AssertOK().
		AssertJSONPath("name", "Ayşe Admin").
		AssertJSONPath("email", "admin@example.com")
	client.GetJSON("/admin/api/schema").AssertOK()
	client.Get("/admin/login").AssertRedirect("/admin")

	client.PostJSON("/admin/api/logout", nil).AssertOK().AssertJSONPath("redirect", "/admin/login")
	client.GetJSON("/admin/api/schema").AssertUnauthorized()
}

func TestLoginErrors(t *testing.T) {
	client := newAuthApp(t)

	client.PostJSON("/admin/api/login", map[string]any{}).AssertUnprocessable().
		AssertJSONPath("errors.email.0.rule", "required").
		AssertJSONPath("errors.password.0.rule", "required")

	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "nope"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "credentials")
	client.GetJSON("/admin/api/schema").AssertUnauthorized()
}

func TestLoginThrottle(t *testing.T) {
	client := newAuthApp(t)
	wrong := map[string]any{"email": "admin@example.com", "password": "nope"}

	for range 5 {
		client.PostJSON("/admin/api/login", wrong).AssertJSONPath("errors.email.0.rule", "credentials")
	}
	client.PostJSON("/admin/api/login", wrong).AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")

	// Even the right password waits until the minute is over.
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).
		AssertJSONPath("errors.email.0.rule", "throttled")
}

// Guesses spread over many emails from one address stop at 20 a minute.
func TestLoginThrottlePerAddress(t *testing.T) {
	client := newAuthApp(t).WithIP("203.0.113.7")
	for i := range 20 {
		client.PostJSON("/admin/api/login", map[string]any{"email": fmt.Sprintf("guess%d@example.com", i), "password": "nope"}).
			AssertJSONPath("errors.email.0.rule", "credentials")
	}
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
	// Another address is not held back.
	client.WithIP("198.51.100.9").PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
}

// Guesses at one account spread over many addresses stop at 30 an hour.
func TestLoginThrottlePerAccount(t *testing.T) {
	client := newAuthApp(t)
	wrong := map[string]any{"email": "admin@example.com", "password": "nope"}
	for i := range 30 {
		client.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", wrong).AssertJSONPath("errors.email.0.rule", "credentials")
	}
	client.WithIP("192.0.2.200").PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
	// Another account is not held back.
	client.WithIP("192.0.2.200").PostJSON("/admin/api/login", map[string]any{"email": "user@example.com", "password": "nope"}).
		AssertJSONPath("errors.email.0.rule", "credentials")
}

// Filling an account's count keeps strangers out, not its owner: a browser
// that signed in as the account before may still try, from any address.
func TestLoginThrottlePerAccountSparesTheOwnersBrowser(t *testing.T) {
	owner := newAuthApp(t)
	right := map[string]any{"email": "admin@example.com", "password": "password"}
	owner.WithIP("198.51.100.1").PostJSON("/admin/api/login", right).AssertOK()
	owner.PostJSON("/admin/api/logout", nil)

	attacker := owner.NewBrowser()
	wrong := map[string]any{"email": "admin@example.com", "password": "nope"}
	for i := range 30 {
		attacker.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", wrong).AssertJSONPath("errors.email.0.rule", "credentials")
	}
	attacker.WithIP("192.0.2.200").PostJSON("/admin/api/login", right).AssertJSONPath("errors.email.0.rule", "throttled")

	// The owner's browser, even on another network, signs in.
	owner.WithIP("203.0.113.50").PostJSON("/admin/api/login", right).AssertOK()
	// The note is the owner's for this account only.
	owner.PostJSON("/admin/api/logout", nil)
	for i := range 30 {
		attacker.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", map[string]any{"email": "user@example.com", "password": "nope"})
	}
	owner.WithIP("203.0.113.50").PostJSON("/admin/api/login", map[string]any{"email": "user@example.com", "password": "password"}).
		AssertJSONPath("errors.email.0.rule", "throttled")
}

// A forged or foreign note is no note.
func TestLoginDeviceCookieMustDecrypt(t *testing.T) {
	client := newAuthApp(t)
	wrong := map[string]any{"email": "admin@example.com", "password": "nope"}
	for i := range 30 {
		client.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", wrong)
	}
	client.WithCookie("admin_device", "not-encrypted").WithIP("192.0.2.200").
		PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).
		AssertJSONPath("errors.email.0.rule", "throttled")
}

// A demo account's password is on the sign-in page: it has no account
// count, so no one can keep a public demo's visitors out.
func TestLoginDemoAccountHasNoAccountLimit(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.DemoAccounts = []admin.DemoAccount{{Label: "Admin", Email: "admin@example.com", Password: "password"}}
	})
	wrong := map[string]any{"email": "admin@example.com", "password": "nope"}
	for i := range 40 {
		client.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", wrong).AssertJSONPath("errors.email.0.rule", "credentials")
	}
	client.WithIP("192.0.2.200").PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
}

func TestLoginWithoutPanelAccess(t *testing.T) {
	client := newAuthApp(t)

	client.PostJSON("/admin/api/login", map[string]any{"email": "user@example.com", "password": "password"}).
		AssertForbidden()
	// And the session is signed out again, not left half-logged-in.
	client.GetJSON("/admin/api/schema").AssertUnauthorized()
}

func TestLoginRedirectStaysInPanel(t *testing.T) {
	for next, want := range map[string]string{
		"https://evil.example/admin": "/admin",
		"//evil.example/admin":       "/admin",
		"/elsewhere":                 "/admin",
		"/admin-not-really":          "/admin",
		"/admin/../elsewhere":        "/admin",
		"/admin/%2e%2e//evil":        "/admin",
		"/admin/.%2E/elsewhere":      "/admin",
		"/admin/r/companies?page=2":  "/admin/r/companies?page=2",
		"":                           "/admin",
	} {
		// A subtest each: a client's transaction ends with its test, and
		// clients that insert the same users must not overlap.
		t.Run(next, func(t *testing.T) {
			client := newAuthApp(t)
			client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password", "next": next}).
				AssertOK().AssertJSONPath("redirect", want)
		})
	}
}

// A panel without CanAccess lets nobody in, and says that rather than
// something about emails, on a live server too.
func TestAPanelWithoutARuleSaysSo(t *testing.T) {
	for _, debug := range []string{"true", "false"} {
		t.Run("debug "+debug, func(t *testing.T) {
			t.Setenv("APP_DEBUG", debug)
			newAuthApp(t, func(cfg *admin.Config) { cfg.CanAccess, cfg.AdminEmails = nil, nil }).
				PostJSON("/admin/api/login", map[string]any{"email": "user@example.com", "password": "password"}).AssertForbidden().
				AssertJSONPath("hint", "The admin panel is locked: set admin.Config.CanAccess.")
		})
	}
}

// On a developer's machine with ADMIN_EMAILS empty, the refusal says why:
// a new app's first sign-in should not end at a bare "cannot use". A live
// server (debug off, as production must be) or a panel with emails listed
// says nothing more. Tests always run as APP_ENV=testing, so the panel's
// second guard, no hint in production at all, is not exercised here.
func TestALockedPanelSaysWhyOnADevelopersMachine(t *testing.T) {
	login := map[string]any{"email": "user@example.com", "password": "password"}
	for _, c := range []struct {
		name, env, debug string
		emails           []string
		hint             bool
	}{
		{"local, no emails", "local", "true", nil, true},
		{"debug off", "local", "false", nil, false},
		{"emails listed", "local", "true", []string{"admin@example.com"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("APP_ENV", c.env)
			t.Setenv("APP_DEBUG", c.debug)
			client := newAuthApp(t, func(cfg *admin.Config) { cfg.AdminEmails = c.emails })
			res := client.PostJSON("/admin/api/login", login).AssertForbidden()
			if c.hint {
				res.AssertJSONPath("hint", "CanAccess in panel/panel.go refused this account. The rule the installer writes lets in only the emails ADMIN_EMAILS in .env lists, and it lists none: put yours there and restart the app. A rule you wrote yourself decides on its own.")
			} else {
				res.AssertJSONMissingPath("hint")
			}
		})
	}
}
