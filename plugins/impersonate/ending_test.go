package impersonate_test

import (
	"errors"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/impersonate"
)

// asCustomer signs Ada in, and from there in as Cem.
func asCustomer(t *testing.T, change ...func(*laravel.Middleware)) (*laraveltest.Client, map[string]int64) {
	t.Helper()
	client, ids := newApp(t, change...)
	signIn(t, client, "ada@example.com")
	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).AssertOK()
	client.GetJSON("/").AssertJSONPath("id", strconv.FormatInt(ids["cem@example.com"], 10))
	return client, ids
}

func update(t *testing.T, client *laraveltest.Client, id int64, values db.Values) {
	t.Helper()
	if _, err := db.Table("users").WhereEq("id", id).Update(client.Context(), values); err != nil {
		t.Fatal(err)
	}
}

// A new password ends a user's other sessions. One spent as someone else
// ends too: it must not outlive a reset, nor lead back into the panel.
func TestANewPasswordEndsTheImpersonation(t *testing.T) {
	client, ids := asCustomer(t)
	hashed, err := hash.Make(client.Context(), "another")
	if err != nil {
		t.Fatal(err)
	}
	update(t, client, ids["ada@example.com"], db.Values{"password": hashed})

	client.PostJSON(impersonate.StopPath, nil).AssertOK().AssertJSONPath("redirect", "/")
	client.GetJSON("/").AssertOK().AssertJSONPath("id", "")
	client.GetJSON("/admin/api/me").AssertUnauthorized()
}

// The same on the app's own pages, without asking to go back.
func TestANewPasswordEndsItOnTheAppsPages(t *testing.T) {
	client, ids := asCustomer(t)
	update(t, client, ids["ada@example.com"], db.Values{"password": "x"})
	client.GetJSON("/").AssertOK().AssertJSONPath("id", "")
}

func TestADeletedAccountEndsTheImpersonation(t *testing.T) {
	client, ids := asCustomer(t)
	if _, err := db.Table("users").WhereEq("id", ids["ada@example.com"]).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/").AssertOK().AssertJSONPath("id", "")
	client.PostJSON(impersonate.StopPath, nil).AssertOK().AssertJSONPath("redirect", "/")
}

// While ends it when the one who started it loses the right to.
func TestWhile(t *testing.T) {
	imp.While(func(_ *web.Request, by *User) error {
		if !by.IsAdmin {
			return errors.New("no longer an admin")
		}
		return nil
	})
	defer imp.While(nil)

	client, ids := asCustomer(t)
	client.GetJSON("/").AssertJSONPath("id", strconv.FormatInt(ids["cem@example.com"], 10))
	update(t, client, ids["ada@example.com"], db.Values{"is_admin": false})
	client.GetJSON("/").AssertOK().AssertJSONPath("id", "")
}

// The way back checks CSRF itself, as the panel does, in an app that took
// the check out of its web group.
func TestStopChecksCSRFItself(t *testing.T) {
	client, ids := asCustomer(t, func(m *laravel.Middleware) { m.Remove(middleware.ValidateCSRFToken{}) })
	client.WithHeader("Sec-Fetch-Site", "cross-site").PostJSON(impersonate.StopPath, nil).AssertForbidden()
	client.GetJSON("/").AssertJSONPath("id", strconv.FormatInt(ids["cem@example.com"], 10))
	client.PostJSON(impersonate.StopPath, nil).AssertOK().AssertJSONPath("redirect", "/admin")
	client.GetJSON("/").AssertJSONPath("id", strconv.FormatInt(ids["ada@example.com"], 10))
}

// Whoever signs in with their own password over an impersonation, in a
// browser an admin left open, is impersonated by nobody: the way back to
// the admin's account is not theirs.
func TestASignInOverAnImpersonationEndsIt(t *testing.T) {
	client, ids := newAppOf(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
	}, nil)
	cem := strconv.FormatInt(ids["cem@example.com"], 10)
	signIn(t, client, "ada@example.com")
	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK().AssertSee(impersonate.StopPath)

	client.PostJSON("/admin/api/login", map[string]any{"email": "cem@example.com", "password": "password"}).AssertOK()
	client.GetJSON("/").AssertJSONPath("id", cem)
	client.GetJSON("/admin/api/schema").AssertOK().AssertDontSee(impersonate.StopPath)
	client.WithHeader("Accept", "application/json").Post(impersonate.StopPath, nil)
	client.GetJSON("/").AssertJSONPath("id", cem)
}
