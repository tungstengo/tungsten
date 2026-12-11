package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
)

func newSettingsApp(t *testing.T, can func(*web.Request) error) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Settings = []field.Field{
				field.Text("site_name").Required().Max(40).Default("Rehber"),
				field.Toggle("maintenance"),
				field.Number("page_size").Min(5).Max(100),
			}
			c.CanSettings = can
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
}

func TestSettings(t *testing.T) {
	client := newSettingsApp(t, nil)

	client.GetJSON("/admin/api/schema").AssertJSONPath("settings", true)
	client.GetJSON("/admin/api/settings").AssertOK().
		AssertJSONPath("data.site_name", "Rehber"). // the default, never saved
		AssertJSONPath("form.0.name", "site_name")
	if got := admin.SettingString(client.Context(), "site_name", "fallback"); got != "fallback" {
		t.Errorf("unsaved setting = %q, want the fallback", got)
	}

	client.PatchJSON("/admin/api/settings", map[string]any{"site_name": "", "page_size": 500}).AssertUnprocessable().
		AssertJSONPath("errors.site_name.0.rule", "required").
		AssertJSONPath("errors.page_size.0.rule", "max")

	body := map[string]any{"site_name": "Firma Rehberi", "maintenance": true, "page_size": "20"}
	client.PatchJSON("/admin/api/settings", body).AssertOK()
	client.PatchJSON("/admin/api/settings", body).AssertOK() // saving again updates, not duplicates
	client.AssertDatabaseCount("admin_settings", 3)

	client.GetJSON("/admin/api/settings").AssertJSONPath("data.site_name", "Firma Rehberi").AssertJSONPath("data.maintenance", true)
	if got := admin.SettingString(client.Context(), "site_name", "x"); got != "Firma Rehberi" {
		t.Errorf("SettingString = %q", got)
	}
	if v, ok, err := admin.Setting(client.Context(), "page_size"); err != nil || !ok || v != 20.0 {
		t.Errorf("Setting(page_size) = %v, %v, %v", v, ok, err)
	}
}

func TestSettingsPermission(t *testing.T) {
	client := newSettingsApp(t, func(*web.Request) error { return auth.Deny("Only owners.") })
	client.GetJSON("/admin/api/schema").AssertJSONPath("settings", false)
	client.GetJSON("/admin/api/settings").AssertForbidden()
	client.PatchJSON("/admin/api/settings", map[string]any{"site_name": "x"}).AssertForbidden()

	plain := newApp(t, allow)
	plain.GetJSON("/admin/api/settings").AssertNotFound()
}
