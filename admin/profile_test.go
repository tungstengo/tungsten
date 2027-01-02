package admin_test

import (
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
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

// The page sends the whole profile and names what the user changed: an email
// an administrator corrected meanwhile stays, and asks for no password.
func TestProfileWritesOnlyWhatChanged(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	if _, err := db.Table("users").WhereEq("id", 1).Update(client.Context(), db.Values{"email": "ayse@example.com"}); err != nil {
		t.Fatal(err)
	}

	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ayşe Y.", "email": "admin@example.com", "password": "", "_changed": []string{"name"}}).AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": 1, "name": "Ayşe Y.", "email": "ayse@example.com"})

	// What it names as changed needs the password as before.
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ayşe Y.", "email": "new@example.com", "_changed": []string{"email"}}).
		AssertUnprocessable().AssertJSONPath("errors.current_password.0.rule", "required")
	client.PatchJSON("/admin/api/profile", map[string]any{"password": "new-password", "_changed": []string{"password"}}).
		AssertUnprocessable().AssertJSONPath("errors.current_password.0.rule", "required")
	// A password it does not name is not written.
	client.PatchJSON("/admin/api/profile", map[string]any{"password": "new-password", "_changed": []string{}}).AssertOK()
	client.PostJSON("/admin/api/login", map[string]any{"email": "ayse@example.com", "password": "password"}).AssertOK()
}

// A user of several tenants has one row, in one of them: their profile is
// that row, whichever tenant they work in, and saving it does not move it.
// The users are split by name here, as every database has that column.
func TestProfileOpensInEveryTenantOfTheUser(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Profile = admin.Profile[User]()
		c.Tenancy = &admin.Tenancy{Column: "name", Of: func(*web.Request) []admin.Tenant {
			return []admin.Tenant{{ID: "Ayşe Admin", Name: "Head office"}, {ID: "Branch", Name: "Branch"}}
		}}
	})
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	client.GetJSON("/admin/api/profile").AssertOK() // in the tenant of their row

	client.PostJSON("/admin/api/tenant", map[string]any{"id": "Branch"}).AssertOK()
	client.GetJSON("/admin/api/profile").AssertOK().AssertJSONPath("data.email", "admin@example.com")
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Branch", "email": "new@example.com", "current_password": "password"}).AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": 1, "name": "Ayşe Admin", "email": "new@example.com"})
	client.AssertDatabaseHas("users", db.Values{"id": 2, "name": "Can Customer", "email": "user@example.com"})
}

func TestNoProfileWithoutConfig(t *testing.T) {
	client := newAuthApp(t)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	client.GetJSON("/admin/api/profile").AssertNotFound()
	client.GetJSON("/admin/api/profile/options/friend_id").AssertNotFound()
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

// An admin let in by ADMIN_EMAILS cannot change to an email the list does
// not hold: they would lock themselves out of the panel.
func TestProfileEmailKeepsTheAdminIn(t *testing.T) {
	emails := []string{"admin@example.com"}
	client := newAuthApp(t, func(c *admin.Config) {
		c.Profile = admin.Profile[User]()
		c.AdminEmails = emails
	})
	signIn(t, client, "admin@example.com")

	client.PatchJSON("/admin/api/profile", map[string]any{"email": "new@example.com", "current_password": "password"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "admin_email").AssertJSONPath("errors.email.0.value", "new@example.com")
	client.AssertDatabaseHas("users", map[string]any{"id": 1, "email": "admin@example.com"})
}

// Nor to one that only looks the same: ſ is no s, and the list is compared
// letter for letter. It is a new email, so it needs the password too.
func TestProfileEmailKeepsTheAdminInLetterForLetter(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Profile = admin.Profile[User]()
		c.AdminEmails = []string{"admin@example.com", "boss@example.com"}
	})
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/profile", map[string]any{"email": "Admin@example.com"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "admin_email")
	client.PatchJSON("/admin/api/profile", map[string]any{"email": "boſs@example.com"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "admin_email").AssertJSONPath("errors.current_password.0.rule", "required")
	client.PatchJSON("/admin/api/profile", map[string]any{"email": "boss@example.com", "current_password": "password"}).AssertOK()
	client.AssertDatabaseHas("users", map[string]any{"id": 1, "email": "boss@example.com"})
}

// With the new email listed too, the change goes through.
func TestProfileEmailListedGoesThrough(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Profile = admin.Profile[User]()
		c.AdminEmails = []string{"admin@example.com", " new@example.com "}
	})
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/profile", map[string]any{"email": "new@example.com", "current_password": "password"}).AssertOK()
	client.AssertDatabaseHas("users", map[string]any{"id": 1, "email": "new@example.com"})
}

// A new password keeps the browser that set it signed in and signs every
// other one out, remembered ones included: a session left open elsewhere
// ends with the old password.
func TestProfilePasswordSignsOtherBrowsersOut(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	login := map[string]any{"email": "admin@example.com", "password": "password"}
	client.PostJSON("/admin/api/login", login).AssertOK()
	other := client.NewBrowser()
	other.PostJSON("/admin/api/login", login).AssertOK()
	remembered := client.NewBrowser()
	remembered.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password", "remember": true}).AssertOK()

	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ayşe Y.", "password": "new-password", "current_password": "password"}).AssertOK()

	client.GetJSON("/admin/api/me").AssertOK()
	client.AssertDatabaseHas("users", db.Values{"id": 1, "name": "Ayşe Y."})
	other.GetJSON("/admin/api/me").AssertUnauthorized()
	remembered.GetJSON("/admin/api/me").AssertUnauthorized()
	other.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "new-password"}).AssertOK()
}

// A password that cannot be stored takes the rest of the save with it: an
// error means nothing changed. (The trigger is SQLite's.)
func TestProfileSavesAllOrNothing(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	if db.From(client.Context()).Dialect() != db.SQLite {
		t.Skip("needs SQLite's triggers")
	}
	signIn(t, client, "admin@example.com")
	if _, err := db.Exec(client.Context(), `CREATE TRIGGER no_password BEFORE UPDATE OF password ON users WHEN NEW.password <> OLD.password BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Changed", "password": "new-password", "current_password": "password"}).AssertServerError()
	client.AssertDatabaseHas("users", db.Values{"id": 1, "name": "Ayşe Admin"})
	client.GetJSON("/admin/api/me").AssertOK()
}

// An email taken away is a change as well: nobody signs in without one, and
// no reset link finds the account.
func TestProfileEmptyingTheEmailNeedsThePassword(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Profile = admin.Profile[User](field.Text("name").Required(), field.Email("email").Unique("users", "email"))
	})
	signIn(t, client, "admin@example.com")
	for _, sent := range []any{"", "  ", nil} {
		client.PatchJSON("/admin/api/profile", map[string]any{"email": sent}).
			AssertUnprocessable().AssertJSONPath("errors.current_password.0.rule", "required")
	}
	client.AssertDatabaseHas("users", map[string]any{"id": 1, "email": "admin@example.com"})
	// What says nothing of the email changes none.
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ada"}).AssertOK()

}

// Where the profile requires an email, that is all it says.
func TestProfileRequiresTheEmailFirst(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Profile = admin.Profile[User](field.Text("name"), field.Email("email").Required())
	})
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/profile", map[string]any{"email": ""}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "required").AssertJSONMissingPath("errors.current_password")
}

// A Select over a yes-or-no column is saved here as in a record's form: it
// was a server error.
func TestProfileTakesAChoiceOfTrueAndFalse(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Profile = admin.Profile[User](field.Text("name"), field.Select("is_admin").Options(liveOrDraft))
	})
	signIn(t, client, "admin@example.com")
	client.AssertDatabaseHas("users", db.Values{"email": "admin@example.com", "is_admin": true})
	client.PatchJSON("/admin/api/profile", map[string]any{"is_admin": "false"}).AssertOK()
	client.AssertDatabaseHas("users", db.Values{"email": "admin@example.com", "is_admin": false})
}
