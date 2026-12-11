package admin_test

import (
	"context"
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
				c.Resources = []admin.Resource{Companies{}}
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
