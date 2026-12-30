package admin_test

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// Holder is a user of an app that has Laravel for Go's own two-factor
// sign-in: its model keeps the authenticator's secret.
type Holder struct {
	ID            int64                                       `json:"id"`
	Name          string                                      `json:"name"`
	Email         string                                      `json:"email"`
	Password      string                                      `json:"-"`
	RememberToken *string                                     `json:"-"`
	TwoFactor     *crypt.Encrypted[auth.TwoFactorCredentials] `json:"-"`
	IsAdmin       bool                                        `json:"is_admin"`
	CreatedAt     time.Time                                   `json:"created_at"`
	UpdatedAt     time.Time                                   `json:"updated_at"`
}

func (Holder) TableName() string        { return "users" }
func (u Holder) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
func (u Holder) AuthPassword() string   { return u.Password }
func (u Holder) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}
func (u Holder) TwoFactorAccount() string { return u.Email }
func (u Holder) TwoFactorCredentials() *auth.TwoFactorCredentials {
	if u.TwoFactor == nil {
		return nil
	}
	return &u.TwoFactor.Value
}

// newHolderApp is a panel in an app with Laravel's two-factor sign-in. Its
// admin and its customer have turned it on; plain@example.com has not.
func newHolderApp(t *testing.T, extra ...func(*admin.Config)) (*laraveltest.Client, auth.TwoFactorCredentials) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[Holder]{}) },
		// Laravel wants the app's own page for the code; the panel has one too.
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/two-factor-challenge", func(*web.Request) *web.Response { return web.Text("code") }).Name("two-factor.challenge")
			route.Post("/switch/{id}", switchTo[Holder])
		}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error {
				u := auth.User[Holder](r)
				return auth.Allow(u != nil && u.IsAdmin)
			}
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			for _, change := range extra {
				change(c)
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.FakeDisk("public", "local"),
		resetIDs, laraveltest.RefreshDatabase)

	credentials, err := auth.GenerateTwoFactorCredentials(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []Holder{
		{Name: "Ayşe Admin", Email: "admin@example.com", IsAdmin: true, TwoFactor: new(crypt.NewEncrypted(credentials))},
		{Name: "Can Customer", Email: "user@example.com", TwoFactor: new(crypt.NewEncrypted(credentials))},
		{Name: "Pelin Plain", Email: "plain@example.com", IsAdmin: true},
	} {
		u.Password = hashed
		if err := model.Create(client.Context(), &u); err != nil {
			t.Fatal(err)
		}
	}
	return client, credentials
}

// both runs test on a panel without two-factor sign-in of its own and on one
// with it: Laravel's is asked for on either.
func both(t *testing.T, test func(t *testing.T, extra ...func(*admin.Config))) {
	t.Run("the panel has none", func(t *testing.T) { test(t) })
	t.Run("the panel has its own", func(t *testing.T) {
		test(t, func(c *admin.Config) { c.TwoFactor = admin.TwoFactor[Holder]() })
	})
}

func password(email string) map[string]any {
	return map[string]any{"email": email, "password": "password"}
}

// A user who turned on Laravel's two-factor sign-in owes its code at the
// panel's door too: the password alone opens neither the panel nor the app.
func TestLaravelsTwoFactorIsAskedFor(t *testing.T) {
	both(t, func(t *testing.T, extra ...func(*admin.Config)) {
		client, credentials := newHolderApp(t, extra...)

		client.PostJSON("/admin/api/login", password("admin@example.com")).AssertOK().AssertJSONPath("two_factor", true).AssertJSONMissingPath("redirect").AssertGuest()
		client.GetJSON("/admin/api/schema").AssertUnauthorized()

		client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": "000000"}).AssertUnprocessable().AssertJSONPath("errors.code.0.rule", "two_factor")
		client.GetJSON("/admin/api/schema").AssertUnauthorized()
		client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": credentials.CurrentCode(client.Context()), "next": "/admin/r/companies"}).
			AssertOK().AssertJSONPath("redirect", "/admin/r/companies")
		client.GetJSON("/admin/api/schema").AssertOK()

		// Someone who has not turned it on is not asked.
		client.PostJSON("/admin/api/logout", nil).AssertOK()
		client.PostJSON("/admin/api/login", password("plain@example.com")).AssertOK().AssertJSONPath("redirect", "/admin")
	})
}

// The code is the second step, not a way in: a user the panel is not for
// stays out after it as well.
func TestLaravelsTwoFactorOpensNoPanelOfOthers(t *testing.T) {
	both(t, func(t *testing.T, extra ...func(*admin.Config)) {
		client, credentials := newHolderApp(t, extra...)
		client.PostJSON("/admin/api/login", password("user@example.com")).AssertJSONPath("two_factor", true)
		client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": credentials.CurrentCode(client.Context())}).AssertForbidden().AssertGuest()
	})
}

// Laravel's limit on the codes and its ten minutes reach the reader as the
// panel's own do.
func TestLaravelsTwoFactorLimits(t *testing.T) {
	both(t, func(t *testing.T, extra ...func(*admin.Config)) {
		client, credentials := newHolderApp(t, extra...)
		client.PostJSON("/admin/api/login", password("admin@example.com")).AssertJSONPath("two_factor", true)
		for range 5 {
			client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": "000000"}).AssertJSONPath("errors.code.0.rule", "two_factor")
		}
		client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": credentials.CurrentCode(client.Context())}).
			AssertUnprocessable().AssertJSONPath("errors.code.0.rule", "throttled")

		client.Travel(11 * time.Minute)
		client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": credentials.CurrentCode(client.Context())}).
			AssertUnprocessable().AssertJSONPath("restart", "1")
	})
}

// Laravel counts sign-ins too, the app's own form and the panel's together.
// Told to wait, a reader reads that they must wait, not that the password
// they typed right is wrong.
func TestLaravelsLoginLimitIsToldAsAWait(t *testing.T) {
	for name, extra := range map[string][]func(*admin.Config){"password only": nil, "with two-factor": {withTwoFactor}} {
		t.Run(name, func(t *testing.T) {
			client := newAuthApp(t, extra...)
			for i := range 5 {
				client.PostJSON("/app-login", map[string]any{"email": "admin@example.com", "password": fmt.Sprint("wrong", i)}).AssertUnprocessable()
			}
			client.PostJSON("/admin/api/login", password("admin@example.com")).AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
			client.Travel(time.Minute)
			client.PostJSON("/admin/api/login", password("admin@example.com")).AssertOK().AssertJSONPath("redirect", "/admin")
		})
	}
}
