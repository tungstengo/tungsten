package announcements_test

import (
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	announcements "github.com/tungstengo/tungsten/examples/plugin-starter"
)

// member is a signed-in user for the tests; the plugin needs no user table.
type member struct{ ID string }

func (m member) AuthIdentifier() string  { return m.ID }
func (member) AuthPassword() string      { return "" }
func (member) AuthRememberToken() string { return "" }

// newApp runs the plugin inside a real Laravel for Go app with the panel,
// on an in-memory SQLite database that each test gets fresh. configure
// changes the panel's configuration, such as turning roles on.
func newApp(t *testing.T, plugin *announcements.Plugin, configure ...func(*admin.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{plugin}
			for _, f := range configure {
				f(c)
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
}

// withRoles turns roles on: user 1 is the super role, everyone else an
// editor with no grants yet.
func withRoles(c *admin.Config) {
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
}

// The resource writes through its form's rules, and the page shows only
// what is published, newest first.
func TestAnnouncements(t *testing.T) {
	client := newApp(t, announcements.New()).ActingAs(&member{ID: "1"})

	client.PostJSON("/admin/api/r/announcements", map[string]any{"body": "No title."}).
		AssertUnprocessable().AssertJSONPath("errors.title.0.rule", "required")
	client.PostJSON("/admin/api/r/announcements", map[string]any{"title": "Office closed Friday", "body": "Work from home.", "published": true}).AssertCreated()
	client.PostJSON("/admin/api/r/announcements", map[string]any{"title": "Draft plans", "body": "Not yet."}).AssertCreated()
	client.AssertDatabaseCount("announcements", 2)

	client.GetJSON("/admin/api/r/announcements").AssertOK().AssertJSONCount("data", 2)
	client.GetJSON("/admin/api/r/announcements?filter[published]=1").AssertOK().AssertJSONCount("data", 1)

	news := client.GetJSON("/admin/api/pages/team-news").AssertOK().Body
	if !strings.Contains(news, "Office closed Friday") || strings.Contains(news, "Draft plans") {
		t.Errorf("the page shows drafts or misses what is published: %s", news)
	}
}

// The setting turns the banner on; it names the newest published one.
func TestBanner(t *testing.T) {
	client := newApp(t, announcements.New()).ActingAs(&member{ID: "1"})
	client.PostJSON("/admin/api/r/announcements", map[string]any{"title": "Welcome, Ada", "body": "Say hello.", "published": true}).AssertCreated()

	client.GetJSON("/admin/api/schema").AssertOK().AssertJSONMissingPath("banners")
	client.PatchJSON("/admin/api/settings", map[string]any{"announcements_banner": true}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK().AssertJSONPath("banners.0.text", "Welcome, Ada")
}

// With nothing published there is no banner, and one that cannot be read
// does not keep the panel from opening.
func TestNoBanner(t *testing.T) {
	client := newApp(t, announcements.New()).ActingAs(&member{ID: "1"})
	client.PatchJSON("/admin/api/settings", map[string]any{"announcements_banner": true}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK().AssertJSONMissingPath("banners")

	if err := schema.Drop(client.Context(), "announcements"); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/schema").AssertOK().AssertJSONMissingPath("banners")
}

// The dashboard counts announcements.
func TestWidget(t *testing.T) {
	client := newApp(t, announcements.New()).ActingAs(&member{ID: "1"})
	client.PostJSON("/admin/api/r/announcements", map[string]any{"title": "Hello", "body": "First."}).AssertCreated()
	client.GetJSON("/admin/api/widgets").AssertOK().
		AssertJSONPath("widgets.0.label", "Announcements").
		AssertJSONPath("widgets.0.data.value", 1)
}

// With roles on, only the super role manages announcements until the Roles
// page grants another role, while everyone may read the page. Can narrows
// who manages them.
func TestWhoMay(t *testing.T) {
	client := newApp(t, announcements.New(), withRoles)
	client.ActingAs(&member{ID: "1"}).GetJSON("/admin/api/r/announcements").AssertOK()
	client.ActingAs(&member{ID: "7"}).GetJSON("/admin/api/r/announcements").AssertStatus(http.StatusForbidden)
	client.ActingAs(&member{ID: "7"}).GetJSON("/admin/api/pages/team-news").AssertOK()

	closed := newApp(t, announcements.New().Can(func(*web.Request) error { return auth.Deny("Not for you.") }))
	closed.ActingAs(&member{ID: "1"}).GetJSON("/admin/api/r/announcements").AssertStatus(http.StatusForbidden)
}
