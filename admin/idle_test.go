package admin_test

import (
	"testing"
	"time"

	"github.com/tungstengo/tungsten/admin"
)

func withIdleTimeout(c *admin.Config) { c.IdleTimeout = 15 * time.Minute }

// Use keeps the panel open; a quarter of an hour away signs the browser
// out, and the requests the panel sends by itself do not count as use.
func TestAnIdlePanelSignsOut(t *testing.T) {
	client := newAuthApp(t, withIdleTimeout)
	client.Freeze()
	signIn(t, client, "admin@example.com")

	for range 3 {
		client.Travel(10 * time.Minute)
		client.GetJSON("/admin/api/me").AssertOK()
	}
	// The bell's poll, ten minutes on, keeps no one signed in.
	client.Travel(10 * time.Minute)
	client.WithHeader("X-Admin-Background", "1").GetJSON("/admin/api/me").AssertOK()
	client.Travel(6 * time.Minute)
	client.GetJSON("/admin/api/me").AssertUnauthorized().AssertJSONPath("idle", true)

	// The browser is signed out of the app, not only the panel.
	client.GetJSON("/admin/api/me").AssertUnauthorized().AssertJSONMissingPath("idle")
}

// A page opened after the timeout leads to the sign-in page, which says why
// and comes back to it.
func TestAnIdlePageGoesToTheSignInPage(t *testing.T) {
	client := newAuthApp(t, withIdleTimeout)
	client.Freeze()
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/me").AssertOK()
	client.Travel(16 * time.Minute)
	client.Get("/admin/r/companies").AssertRedirect("/admin/login?idle=1&next=%2Fadmin%2Fr%2Fcompanies")
}

// With a timeout, no remember-me cookie may outlast it, and the sign-in
// page knows to hide the box.
func TestAnIdleTimeoutRemembersNoOne(t *testing.T) {
	client := newAuthApp(t, withIdleTimeout)
	client.Get("/admin/login").AssertOK().AssertSee(`data-idle="900"`)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password", "remember": true}).
		AssertOK().AssertCookieMissing("remember_web")
}

// Without one, "Keep me signed in" works as before. (A test of its own: two
// apps in one test share PostgreSQL, and the second would wait on the
// first's unfinished transaction for the same accounts.)
func TestWithoutAnIdleTimeoutTheBrowserIsRemembered(t *testing.T) {
	client := newAuthApp(t)
	client.Get("/admin/login").AssertOK().AssertDontSee("data-idle")
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password", "remember": true}).
		AssertOK().AssertCookiePresent("remember_web")
}

// A program that would take other answers too, but JSON first, as axios
// asks, is told in JSON to sign in; a browser goes to the sign-in page.
func TestAClientThatPrefersJSONIsAnsweredInJSON(t *testing.T) {
	client := newAuthApp(t, withIdleTimeout).Freeze()
	client.WithHeader("Accept", "application/json, text/plain, */*").Get("/admin/r/companies").AssertUnauthorized().AssertJSONPath("message", "Sign in to use the admin panel.")
	client.WithHeader("Accept", "text/html,application/xhtml+xml,*/*;q=0.8").Get("/admin/r/companies").AssertRedirect("/admin/login?next=%2Fadmin%2Fr%2Fcompanies")

	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/me").AssertOK()
	client.Travel(16 * time.Minute)
	client.WithHeader("Accept", "application/json, text/plain, */*").Get("/admin/r/companies").AssertUnauthorized().AssertJSONPath("idle", true)
}
