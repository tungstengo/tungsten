package admin_test

import (
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
)

// woodland is a plugin with a theme of its own.
type woodland struct{}

func (woodland) Name() string { return "woodland" }
func (woodland) Register(r *admin.Registry) error {
	r.Assets(fstest.MapFS{"ink.css": {Data: []byte("[data-theme='ink']{--color-accent:light-dark(#111,#eee)}")}})
	r.Themes(admin.Theme{Name: "ink", Label: "Ink", Description: "All ink.", Stylesheet: "ink.css", Pack: "Woodland"})
	return nil
}

func TestThemesReachTheShellAndTheSchema(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Themes = []admin.Theme{{Name: "forest", Label: "Forest", Stylesheet: "/css/forest.css"}}
			c.Theme = "forest"
			c.Density = "compact"
			c.Plugins = []admin.Plugin{woodland{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	// The defaults are on <html> before any script runs; every theme's
	// stylesheet is linked, so a switch needs no reload.
	client.Get("/admin").AssertOK().
		AssertSee(`data-theme="forest" data-density="compact"`).
		AssertSee(`<link rel="stylesheet" href="/css/forest.css">`).
		AssertSee(`<link rel="stylesheet" href="/admin/plugins/woodland/assets/ink.css?v=`)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("theme", "forest").
		AssertJSONPath("density", "compact").
		AssertJSONPath("themes.0.name", "classic").
		AssertJSONPath("themes.3.name", "forest").
		AssertJSONPath("themes.4.name", "ink").
		AssertJSONPath("themes.4.pack", "Woodland")

	client.Get("/admin/plugins/woodland/assets/ink.css").AssertOK().AssertSee("--color-accent")
}
