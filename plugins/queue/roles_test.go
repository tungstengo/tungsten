package queuepanel_test

import (
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	queuepanel "github.com/tungstengo/tungsten/plugins/queue"
)

type member struct{ ID string }

func (m member) AuthIdentifier() string  { return m.ID }
func (member) AuthPassword() string      { return "" }
func (member) AuthRememberToken() string { return "" }

// withRoles is a panel with roles on: user 1 is the super role, everyone
// else an editor.
func withRoles(t *testing.T, plugin *queuepanel.Plugin) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{plugin}
			c.Roles = &admin.Roles{
				Of: func(r *web.Request) []string {
					if auth.ID(r) == "1" {
						return []string{"admin"}
					}
					return []string{"editor"}
				},
				Super: "admin",
				List:  []admin.Role{{Name: "editor", Label: "Editor"}},
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.FakeDisk("local"), laraveltest.RefreshDatabase)
}

// With roles on, the page is the super role's, as a page without Can is;
// Can narrows it further and never opens it to another role.
func TestThePageIsTheSuperRoles(t *testing.T) {
	client := withRoles(t, queuepanel.New())
	client.ActingAs(&member{ID: "1"}).GetJSON("/admin/api/pages/queue").AssertOK()
	client.ActingAs(&member{ID: "7"}).GetJSON("/admin/api/pages/queue").AssertStatus(http.StatusForbidden)

	open := withRoles(t, queuepanel.New().Can(func(*web.Request) error { return nil }))
	open.ActingAs(&member{ID: "7"}).GetJSON("/admin/api/pages/queue").AssertStatus(http.StatusForbidden)

	closed := withRoles(t, queuepanel.New().Can(func(*web.Request) error { return auth.Deny("Not for you.") }))
	closed.ActingAs(&member{ID: "1"}).GetJSON("/admin/api/pages/queue").AssertStatus(http.StatusForbidden)
}
