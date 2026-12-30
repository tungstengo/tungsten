package admin_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
)

// blogPlugin brings a page, a setting, a table, an endpoint and a script.
type blogPlugin struct{ name, setting string }

func (b blogPlugin) Name() string { return b.name }
func (b blogPlugin) Register(r *admin.Registry) error {
	r.Pages(page.New("blog-stats", "Blog stats").Blocks(page.Markdown("Posts: 0")))
	r.Settings(field.Text(b.setting))
	r.Migrations(db.Migration{Name: "2027_01_01_000000_create_blog_posts_table", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "blog_posts", func(t *schema.Blueprint) { t.ID(); t.String("title") })
	}})
	r.Routes(func(route *routing.Router) {
		route.Get("/ping", func(*web.Request) *web.Response { return web.JSON(map[string]string{"pong": "blog"}) })
	})
	r.Assets(fstest.MapFS{"blog.js": {Data: []byte("window.Admin.register('widget', 'blog', () => null)")}})
	r.Script("blog.js")
	return nil
}

func pluginApp(t *testing.T, access func(*web.Request) error, plugins ...admin.Plugin) (*laraveltest.Client, error) {
	t.Helper()
	client := func() *laraveltest.Client {
		return laraveltest.New(t, laravel.Options{
			Drivers:    testDrivers,
			Migrations: testMigrations,
			Packages: []laravel.Package{admin.New(func(c *admin.Config) {
				c.CanAccess = access
				c.Resources = []admin.Resource{Companies{}, Categories{}}
				c.Settings = []field.Field{field.Text("site_name")}
				c.Plugins = plugins
			})},
		}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	}()
	return client, nil
}

func TestPluginParts(t *testing.T) {
	client, err := pluginApp(t, allow, blogPlugin{name: "blog", setting: "blog_per_page"})
	if err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/schema").AssertJSONPath("pages.0.slug", "blog-stats")
	client.GetJSON("/admin/api/pages/blog-stats").AssertOK()
	client.GetJSON("/admin/api/settings").AssertOK().AssertSee("blog_per_page").AssertSee("site_name")
	client.GetJSON("/admin/plugins/blog/ping").AssertOK().AssertJSONPath("pong", "blog").
		AssertHeader("Cache-Control", "no-store") // like the panel's API
	client.AssertDatabaseCount("blog_posts", 0) // its migration ran

	shell := client.Get("/admin").AssertOK().Body
	if !strings.Contains(shell, `src="/admin/plugins/blog/assets/blog.js?v=`) {
		t.Fatalf("the plugin's script is not on the page: %s", shell)
	}
	client.Get("/admin/plugins/blog/assets/blog.js").AssertOK().AssertSee("window.Admin.register")
	client.Get("/admin/plugins/blog/assets/nope.js").AssertNotFound()
}

func TestPluginEndpointsAreBehindTheGuard(t *testing.T) {
	client, err := pluginApp(t, nil, blogPlugin{name: "blog", setting: "blog_per_page"})
	if err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/plugins/blog/ping").AssertUnauthorized()
}

// checkPlugin names the list columns of a resource in its Check, which
// runs once the panel knows every resource.
type checkPlugin struct {
	slug   string
	column string
}

func (checkPlugin) Name() string { return "check" }
func (p checkPlugin) Register(r *admin.Registry) error {
	if _, ok := r.ListColumns(p.slug); ok {
		return errors.New("ListColumns answered before Check")
	}
	r.Check(func() error {
		cols, ok := r.ListColumns(p.slug)
		if !ok {
			return fmt.Errorf("no resource %q", p.slug)
		}
		if !slices.Contains(cols, p.column) {
			return fmt.Errorf("no column %q in %v", p.column, cols)
		}
		return nil
	})
	return nil
}

// A plugin's Check sees every resource, and its error stops the app with
// the plugin's name.
func TestAPluginChecksAtStartup(t *testing.T) {
	start := func(p checkPlugin) error {
		_, err := laravel.New(laravel.Options{Drivers: testDrivers, Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Plugins = []admin.Plugin{p}
		})}})
		return err
	}
	if err := start(checkPlugin{slug: "companies", column: "name"}); err != nil {
		t.Errorf("a column the list has: %v", err)
	}
	if err := start(checkPlugin{slug: "companies", column: "nope"}); err == nil || !strings.Contains(err.Error(), "plugin check: no column") {
		t.Errorf("a column the list lacks: %v", err)
	}
	if err := start(checkPlugin{slug: "nothing", column: "name"}); err == nil || !strings.Contains(err.Error(), `no resource "nothing"`) {
		t.Errorf("a resource the panel lacks: %v", err)
	}
}

// Register may run more than once, as when a test boots the app again, and
// starts from what the app configures now: the check of a plugin that is gone
// is not run.
func TestAPluginsChecksGoWithIt(t *testing.T) {
	first := true
	panel := admin.New(func(c *admin.Config) {
		c.CanAccess = allow
		c.Resources = []admin.Resource{DashProducts{}}
		if first {
			c.Resources = append(c.Resources, GuardedCompanies{})
			c.Plugins = []admin.Plugin{checkPlugin{slug: "companies", column: "name"}}
		}
	})
	for ; ; first = false {
		if _, err := laravel.New(laravel.Options{Drivers: testDrivers, Packages: []laravel.Package{panel}}); err != nil {
			t.Fatalf("with the plugin %v: %v", first, err)
		}
		if !first {
			return
		}
	}
}
