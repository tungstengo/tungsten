package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// An app that takes ValidateCSRFToken out of its web group (to suit an API
// of its own, say) does not take it away from the panel: a write from
// another site, with no token, is refused there all the same.
func TestThePanelChecksCSRFItself(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
			m.Remove(middleware.ValidateCSRFToken{})
		},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
			c.Resources = []admin.Resource{Companies{}, Categories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	u := User{Name: "Ada", Email: "ada@example.com", Password: "x"}
	if err := model.Create(client.Context(), &u); err != nil {
		t.Fatal(err)
	}
	signedIn := client.ActingAs(&u)
	signedIn.WithHeader("Sec-Fetch-Site", "cross-site").
		PostJSON("/admin/api/r/companies", map[string]any{"name": "Forged"}).
		AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")
	signedIn.PostJSON("/admin/api/r/companies", map[string]any{"name": "Mine", "city": "Ankara"}).AssertCreated()
	// Reads were never checked, and still are not.
	signedIn.WithHeader("Sec-Fetch-Site", "cross-site").GetJSON("/admin/api/r/companies").AssertOK()
}
