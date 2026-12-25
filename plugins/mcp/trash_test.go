package mcp_test

import (
	"context"
	"net/http"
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
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"

	"github.com/tungstengo/tungsten/plugins/mcp"
)

// Member is a user whom the panel deletes into a trash.
type Member struct {
	ID        int64
	Name      string
	Email     string
	Password  string
	DeletedAt *time.Time
}

func (u Member) AuthIdentifier() string  { return strconv.FormatInt(u.ID, 10) }
func (u Member) AuthPassword() string    { return u.Password }
func (Member) AuthRememberToken() string { return "" }

type Members struct{ admin.Base[Member] }

func (Members) Meta() admin.Meta {
	return admin.Meta{Slug: "members", SoftDeletes: true}
}
func (Members) Table() []column.Column { return []column.Column{column.Text("name")} }
func (Members) Form() []field.Field    { return []field.Field{field.Text("name")} }

// A user in the trash has no key, and has it again once restored.
func TestAKeyEndsInTheTrash(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "0001_create_members", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "members", func(t *schema.Blueprint) {
				t.ID()
				t.String("name")
				t.String("email").Unique()
				t.String("password")
				t.SoftDeletes()
			})
		}}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[Member]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[Member](r) != nil) }
			c.Resources = []admin.Resource{Members{}}
			c.Plugins = []admin.Plugin{mcp.New[Member]().Resources("members")}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.RefreshDatabase)
	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{ada, bo} {
		if err := model.Create(client.Context(), &Member{Name: email, Email: email, Password: hashed}); err != nil {
			t.Fatal(err)
		}
	}
	key := makeKey(t, signedIn(t, client, bo), "Laptop")
	wantStatus(t, client, key, http.StatusOK, "before")
	boss := signedIn(t, client, ada)
	boss.DeleteJSON("/admin/api/r/members/2").AssertNoContent()
	if got := status(t, client, key); got != http.StatusUnauthorized && got != http.StatusForbidden {
		t.Errorf("in the trash: %d, want no answer", got)
	}
	boss.PostJSON("/admin/api/r/members/actions/restore", map[string]any{"ids": []any{2}}).AssertOK()
	wantStatus(t, client, key, http.StatusOK, "once restored")
}
