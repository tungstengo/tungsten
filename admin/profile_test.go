package admin_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
)

func TestProfile(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	client.GetJSON("/admin/api/profile").AssertUnauthorized()
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()

	client.GetJSON("/admin/api/schema").AssertJSONPath("profile", true)
	client.GetJSON("/admin/api/profile").AssertOK().
		AssertJSONPath("data.name", "Ayşe Admin").
		AssertJSONPath("data.email", "admin@example.com").
		AssertJSONMissingPath("data.password").
		AssertJSONPath("form.2.type", "password")

	// Another user's email is taken; one's own is not.
	client.PatchJSON("/admin/api/profile", map[string]any{"email": "user@example.com"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "unique")
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ayşe Y.", "email": "admin@example.com"}).AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": 1, "name": "Ayşe Y."})

	// A new password needs the right current one.
	client.PatchJSON("/admin/api/profile", map[string]any{"password": "new-password"}).
		AssertUnprocessable().AssertJSONPath("errors.current_password.0.rule", "required")
	client.PatchJSON("/admin/api/profile", map[string]any{"password": "new-password", "current_password": "wrong"}).
		AssertUnprocessable().AssertJSONPath("errors.current_password.0.rule", "current_password")
	client.PatchJSON("/admin/api/profile", map[string]any{"password": "new-password", "current_password": "password"}).AssertOK()

	u, err := model.Find[User](client.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !hash.Check("new-password", u.Password) {
		t.Error("the password was not changed")
	}
}

func TestNoProfileWithoutConfig(t *testing.T) {
	client := newAuthApp(t)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	client.GetJSON("/admin/api/profile").AssertNotFound()
}

// A new email needs the current password, as a new password does: from a
// session left open, a new email plus "Forgot password" would take the
// account. Wrong passwords are limited to five a minute.
func TestProfileEmailNeedsThePasswordAndGuessesAreLimited(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	signIn(t, client, "admin@example.com")

	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ayşe", "email": "attacker@example.com"}).
		AssertUnprocessable().AssertJSONPath("errors.current_password.0.rule", "required")
	// The same email, any case, is not a change.
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ayşe", "email": "Admin@Example.com"}).AssertOK()

	for range 5 {
		client.PatchJSON("/admin/api/profile", map[string]any{"email": "attacker@example.com", "current_password": "guess"}).
			AssertJSONPath("errors.current_password.0.rule", "current_password")
	}
	client.PatchJSON("/admin/api/profile", map[string]any{"email": "attacker@example.com", "current_password": "password"}).
		AssertUnprocessable().AssertJSONPath("errors.current_password.0.rule", "throttled")
	client.AssertDatabaseHas("users", map[string]any{"id": 1, "email": "Admin@Example.com"})
}
