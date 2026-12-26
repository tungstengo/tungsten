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
	"go.laravel.com/db/sqlite"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"

	"github.com/tungstengo/tungsten/plugins/impersonate"
)

// Member is a user whom the panel deletes into a trash.
type Member struct {
	ID            int64
	Name          string
	Email         string
	Password      string
	RememberToken *string
	DeletedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (u Member) AuthIdentifier() string    { return strconv.FormatInt(u.ID, 10) }
func (u Member) AuthPassword() string      { return u.Password }
func (u Member) AuthRememberToken() string { return "" }

var memberImp = impersonate.New[Member]().Allow(func(r *web.Request, _ *Member) error { return admin.Super(r) })

type Members struct{ admin.Base[Member] }

func (Members) Meta() admin.Meta         { return admin.Meta{Slug: "members", SoftDeletes: true} }
func (Members) Table() []column.Column   { return []column.Column{column.Text("name")} }
func (Members) Form() []field.Field      { return []field.Field{field.Text("name")} }
func (Members) Actions() []action.Action { return []action.Action{memberImp.Action()} }

// asAnother has Ada signed in as Cem, and Bo signed in as himself.
func asAnother(t *testing.T) (ada, bo *laraveltest.Client, ids map[string]string) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "0001_create_members", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "members", func(t *schema.Blueprint) {
				t.ID()
				t.String("name")
				t.String("email").Unique()
				t.String("password")
				t.RememberToken()
				t.SoftDeletes()
				t.Timestamps()
			})
		}}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[Member]{}) },
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/", func(r *web.Request) *web.Response { return web.JSON(map[string]string{"id": auth.ID(r)}) })
		}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[Member](r) != nil) }
			c.Resources = []admin.Resource{Members{}}
			c.Plugins = []admin.Plugin{memberImp}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.RefreshDatabase)

	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	ids = map[string]string{}
	for _, name := range []string{"ada", "bo", "cem"} {
		u := Member{Name: name, Email: name + "@example.com", Password: hashed}
		if err := model.Create(client.Context(), &u); err != nil {
			t.Fatal(err)
		}
		ids[name] = u.AuthIdentifier()
	}
	ada, bo = client.NewBrowser(), client.NewBrowser()
	signIn(t, ada, "ada@example.com")
	signIn(t, bo, "bo@example.com")
	ada.PostJSON("/admin/api/r/members/actions/impersonate", map[string]any{"ids": []any{ids["cem"]}}).AssertOK()
	ada.GetJSON("/").AssertJSONPath("id", ids["cem"])
	return ada, bo, ids
}

// An account the panel deletes into its trash is as gone as one deleted for
// good: whoever is signed in as another user from it is signed out, in the
// panel, on the app's pages and on the way back.
func TestAnAccountInTheTrashEndsTheImpersonation(t *testing.T) {
	for name, next := range map[string]func(t *testing.T, ada *laraveltest.Client, ids map[string]string){
		"reading in the panel": func(_ *testing.T, ada *laraveltest.Client, _ map[string]string) {
			ada.GetJSON("/admin/api/r/members").AssertUnauthorized()
		},
		"writing in the panel": func(_ *testing.T, ada *laraveltest.Client, ids map[string]string) {
			ada.PatchJSON("/admin/api/r/members/"+ids["bo"], map[string]any{"name": "Changed"}).AssertUnauthorized()
			ada.AssertDatabaseMissing("members", db.Values{"name": "Changed"})
		},
		"the app's page": func(_ *testing.T, ada *laraveltest.Client, _ map[string]string) {
			ada.GetJSON("/").AssertOK().AssertJSONPath("id", "")
		},
		"the way back": func(_ *testing.T, ada *laraveltest.Client, _ map[string]string) {
			ada.PostJSON(impersonate.StopPath, nil).AssertOK().AssertJSONPath("redirect", "/")
		},
	} {
		t.Run(name, func(t *testing.T) {
			ada, bo, ids := asAnother(t)
			bo.DeleteJSON("/admin/api/r/members/" + ids["ada"]).AssertNoContent()
			next(t, ada, ids)
			ada.GetJSON("/").AssertOK().AssertJSONPath("id", "")
			ada.GetJSON("/admin/api/me").AssertUnauthorized()
		})
	}
}

// Nobody else's deletion ends it.
func TestATrashEndsNoOtherImpersonation(t *testing.T) {
	ada, bo, ids := asAnother(t)
	bo.DeleteJSON("/admin/api/r/members/" + ids["bo"]).AssertNoContent()
	ada.GetJSON("/admin/api/r/members").AssertOK()
	ada.PostJSON(impersonate.StopPath, nil).AssertOK().AssertJSONPath("redirect", "/admin")
	ada.GetJSON("/").AssertJSONPath("id", ids["ada"])
}
