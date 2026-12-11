package admin_test

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin"
)

// A panel mounted at the site's root ("/", for a host of its own) has the
// same addresses without a prefix: "/login", never "//login", which a
// browser would read as the host "login".
func TestPanelAtTheRoot(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Path = "/" })

	// A guest: the API answers 401, a page sends to the sign-in page and
	// back.
	client.GetJSON("/api/schema").AssertUnauthorized()
	client.Get("/r/companies").AssertRedirect("/login?next=%2Fr%2Fcompanies")

	// The page tells the interface its addresses start with nothing.
	if page := client.Get("/login").AssertOK().Body; !strings.Contains(page, `data-path=""`) {
		t.Error(`the shell's data-path is not "" at the root`)
	}

	// Signing in returns to the page asked for, and only to a page of the
	// site.
	client.PostJSON("/api/login", map[string]any{"email": "admin@example.com", "password": "password", "next": "/r/companies?page=2"}).
		AssertOK().AssertJSONPath("redirect", "/r/companies?page=2")
	client.GetJSON("/api/schema").AssertOK()
	client.PostJSON("/api/logout", nil).AssertOK().AssertJSONPath("redirect", "/login")
	for _, next := range []string{"//evil.example", "https://evil.example/", "/\\evil.example", "r/companies"} {
		client.PostJSON("/api/login", map[string]any{"email": "admin@example.com", "password": "password", "next": next}).
			AssertOK().AssertJSONPath("redirect", "/")
		client.PostJSON("/api/logout", nil)
	}
}
