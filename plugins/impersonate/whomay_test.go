package impersonate_test

import (
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"

	"github.com/tungstengo/tungsten/plugins/impersonate"
)

// People is the users resource with an impersonation of the test's own.
type People struct {
	Users
	imp *impersonate.Plugin[User]
}

func (p People) Actions() []action.Action { return []action.Action{p.imp.Action()} }

// Who may become somebody else without an Allow of the app's: the super
// role, and with roles off nobody, for the panel cannot tell an owner from
// a clerk then.
func TestWhoMayWithoutAllow(t *testing.T) {
	roles := func(role string) *admin.Roles {
		return &admin.Roles{Super: "super", List: []admin.Role{{Name: "clerk", Grant: []string{"users:*"}}}, Of: func(*web.Request) []string { return []string{role} }}
	}
	everyone := impersonate.New[User]().Allow(func(r *web.Request, _ *User) error { return admin.Super(r) })
	for name, c := range map[string]struct {
		imp   *impersonate.Plugin[User]
		roles *admin.Roles
		want  int
		says  string
	}{
		"roles off, nothing said":     {impersonate.New[User](), nil, http.StatusForbidden, "impersonate.New().Allow("},
		"roles off, everyone allowed": {everyone, nil, http.StatusOK, ""},
		"the super role":              {impersonate.New[User](), roles("super"), http.StatusOK, ""},
		"another role":                {impersonate.New[User](), roles("clerk"), http.StatusForbidden, ""},
	} {
		t.Run(name, func(t *testing.T) {
			client := laraveltest.New(t, laravel.Options{
				Drivers:    []db.Driver{sqlite.Driver},
				Migrations: []db.Migration{{Name: "0001_create_users", Run: createUsers}},
				Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
				Packages: []laravel.Package{admin.New(func(a *admin.Config) {
					a.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
					a.Roles = c.roles
					a.Resources = []admin.Resource{People{imp: c.imp}}
					a.Plugins = []admin.Plugin{c.imp}
				})},
			}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory"}), laraveltest.RefreshDatabase)
			ada, cem := User{Name: "Ada", Email: "ada@example.com"}, User{Name: "Cem", Email: "cem@example.com"}
			for _, u := range []*User{&ada, &cem} {
				if err := model.Create(client.Context(), u); err != nil {
					t.Fatal(err)
				}
			}
			client.ActingAs(&ada).PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{cem.ID}}).
				AssertStatus(c.want).AssertSee(c.says)
		})
	}
}
