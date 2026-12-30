package impersonate_test

import (
	"context"
	"strconv"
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
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"

	"github.com/tungstengo/tungsten/plugins/impersonate"
)

type User struct {
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
	IsAdmin       bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string   { return u.Password }
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

var imp = impersonate.New[User]().Allow(func(r *web.Request, target *User) error {
	return auth.Allow(auth.User[User](r).IsAdmin && !target.IsAdmin)
})

type Users struct{ admin.Base[User] }

func (Users) Meta() admin.Meta         { return admin.Meta{Slug: "users"} }
func (Users) Table() []column.Column   { return []column.Column{column.Text("name")} }
func (Users) Actions() []action.Action { return []action.Action{imp.Action()} }

func createUsers(ctx context.Context) error {
	return schema.Create(ctx, "users", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("email").Unique()
		t.String("password")
		t.RememberToken()
		t.Boolean("is_admin").Default(false)
		t.Timestamps()
	})
}

func newApp(t *testing.T, change ...func(*laravel.Middleware)) (*laraveltest.Client, map[string]int64) {
	t.Helper()
	return newAppWith(t, nil, change...)
}

func newAppWith(t *testing.T, listeners []laravel.Listener, change ...func(*laravel.Middleware)) (*laraveltest.Client, map[string]int64) {
	t.Helper()
	return newAppOf(t, nil, listeners, change...)
}

func newAppOf(t *testing.T, configure func(*admin.Config), listeners []laravel.Listener, change ...func(*laravel.Middleware)) (*laraveltest.Client, map[string]int64) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Listeners:  listeners,
		Drivers:    drivers,
		Migrations: []db.Migration{{Name: "0001_create_users", Run: createUsers}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
			for _, c := range change {
				c(m)
			}
		},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/", func(r *web.Request) *web.Response { return web.JSON(map[string]string{"id": auth.ID(r)}) })
		}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error {
				u := auth.User[User](r)
				return auth.Allow(u != nil && u.IsAdmin)
			}
			c.Resources = []admin.Resource{Users{}}
			c.Plugins = []admin.Plugin{imp}
			if configure != nil {
				configure(c)
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(t), "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.RefreshDatabase)

	ids := map[string]int64{}
	for _, u := range []User{
		{Name: "Ada Admin", Email: "ada@example.com", IsAdmin: true},
		{Name: "Bo Boss", Email: "bo@example.com", IsAdmin: true},
		{Name: "Cem Customer", Email: "cem@example.com"},
	} {
		hashed, err := hash.Make(client.Context(), "password")
		if err != nil {
			t.Fatal(err)
		}
		u.Password = hashed
		if err := model.Create(client.Context(), &u); err != nil {
			t.Fatal(err)
		}
		ids[u.Email] = u.ID
	}
	return client, ids
}

func signIn(t *testing.T, client *laraveltest.Client, email string) {
	t.Helper()
	client.PostJSON("/admin/api/login", map[string]any{"email": email, "password": "password"}).AssertOK()
}

// An admin signs in as a customer and lands on the app; the panel's banner
// would offer the way back; the return signs the admin in again.
func TestImpersonation(t *testing.T) {
	client, ids := newApp(t)
	signIn(t, client, "ada@example.com")

	// Not as another admin: Allow refuses.
	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["bo@example.com"]}}).AssertForbidden()

	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).
		AssertOK().AssertJSONPath("redirect", "/")
	client.GetJSON("/").AssertOK().AssertJSONPath("id", strconv.FormatInt(ids["cem@example.com"], 10))
	// Cem may not use the panel; the way back is the app route.
	client.GetJSON("/admin/api/schema").AssertForbidden()

	client.WithHeader("Accept", "application/json, text/plain, */*").Post(impersonate.StopPath, nil).AssertOK().AssertJSONPath("redirect", "/admin")
	client.GetJSON("/admin/api/schema").AssertOK().AssertJSONMissingPath("banners")

	// A form on the app's own page goes back with a redirect.
	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).AssertOK()
	client.WithHeader("Accept", "text/html,*/*;q=0.8").Post(impersonate.StopPath, nil).AssertRedirect("/admin")
}

// While an admin is someone else who may use the panel, the panel shows a
// banner, and a second impersonation is refused.
func TestBannerAndNoNesting(t *testing.T) {
	client, ids := newApp(t)
	imp.Allow(func(*web.Request, *User) error { return nil })
	defer imp.Allow(func(r *web.Request, target *User) error {
		return auth.Allow(auth.User[User](r).IsAdmin && !target.IsAdmin)
	})
	signIn(t, client, "ada@example.com")
	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["bo@example.com"]}}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("banners.0.text", "You are signed in as Bo Boss.").
		AssertJSONPath("banners.0.post", "/impersonate/stop")
	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).AssertForbidden()
}
