package admin_test

import (
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/lang"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/widget"
)

// newLocaleApp is an app with words of its own in Turkish and Brazilian
// Portuguese. Its one widget says hello, from the cache.
func newLocaleApp(t *testing.T, env map[string]string) *laraveltest.Client {
	t.Helper()
	settings := map[string]string{"DATABASE_URL": testDatabaseURL()}
	for k, v := range env {
		settings[k] = v
	}
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Translations: fstest.MapFS{
			"tr.json":    {Data: []byte(`{"Hello": "Merhaba"}`)},
			"nl.json":    {Data: []byte(`{"Hello": "Hallo"}`)},
			"pt_BR.json": {Data: []byte(`{"Hello": "Olá"}`)},
		},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Widgets = []widget.Widget{
				widget.Custom("Greeting", "greeting", func(r *web.Request) (any, error) {
					return lang.Get(r, "Hello"), nil
				}).CacheFor(time.Hour),
			}
		})},
	}, laraveltest.Env(settings), resetIDs, laraveltest.RefreshDatabase)
}

// picking is client in a browser whose user picked locale. The interface
// writes the cookie, unencrypted; WithCookie would mark it as the test's own,
// which Laravel for Go then reads where it drops a browser's.
func picking(client *laraveltest.Client, locale string) *laraveltest.Client {
	return client.WithHeader("Cookie", "admin_locale="+locale)
}

// The page, and what the app's own code says with lang.Get, are in one
// language: the user's pick, else the panel's setting, else the app's.
func TestTheServerKnowsTheUsersLanguage(t *testing.T) {
	for name, tt := range map[string]struct {
		env              map[string]string
		picked, accepted string
		page, hello      string
	}{
		"nothing set":                   {page: "en", hello: "Hello"},
		"the user's pick":               {picked: "tr", page: "tr", hello: "Merhaba"},
		"a pick with a region":          {picked: "pt-BR", page: "pt-BR", hello: "Olá"},
		"the pick wins over the panel":  {env: map[string]string{"ADMIN_LOCALE": "de"}, picked: "tr", page: "tr", hello: "Merhaba"},
		"the panel wins over the app":   {env: map[string]string{"ADMIN_LOCALE": "tr", "APP_LOCALE": "nl"}, page: "tr", hello: "Merhaba"},
		"the app's own":                 {env: map[string]string{"APP_LOCALE": "tr"}, page: "tr", hello: "Merhaba"},
		"one the panel does not speak":  {env: map[string]string{"APP_LOCALE": "nl"}, page: "en", hello: "Hallo"},
		"a pick nobody offered":         {picked: "nl", page: "en", hello: "Hello"},
		"the browser's":                 {env: map[string]string{"ADMIN_LOCALE": "auto"}, accepted: "nl, tr-TR;q=0.8, de;q=0.5", page: "tr", hello: "Merhaba"},
		"a browser with none of them":   {env: map[string]string{"ADMIN_LOCALE": "auto", "APP_LOCALE": "tr"}, accepted: "nl", page: "tr", hello: "Merhaba"},
		"the browser's only with auto":  {accepted: "tr", page: "en", hello: "Hello"},
		"the pick wins over a browser":  {env: map[string]string{"ADMIN_LOCALE": "auto"}, picked: "en", accepted: "tr", page: "en", hello: "Hello"},
		"no words of the app's own yet": {picked: "fr", page: "fr", hello: "Hello"},
	} {
		t.Run(name, func(t *testing.T) {
			client := newLocaleApp(t, tt.env)
			if tt.picked != "" {
				client = picking(client, tt.picked)
			}
			if tt.accepted != "" {
				client = client.WithHeader("Accept-Language", tt.accepted)
			}
			for _, page := range []string{"/admin", "/admin/login"} {
				client.Get(page).AssertOK().AssertSee(`<html lang="` + tt.page + `"`).AssertSee(`data-locale="` + tt.page + `"`)
			}
			client.GetJSON("/admin/api/widgets").AssertOK().AssertJSONPath("widgets.0.data", tt.hello)
		})
	}
}

// A cached widget is kept for each language: no one reads it in another's.
func TestACachedWidgetIsNotSharedAcrossLanguages(t *testing.T) {
	client := newLocaleApp(t, nil)
	for _, want := range []struct{ picked, hello string }{{"en", "Hello"}, {"tr", "Merhaba"}, {"en", "Hello"}, {"pt-BR", "Olá"}} {
		picking(client, want.picked).GetJSON("/admin/api/widgets").AssertOK().AssertJSONPath("widgets.0.data", want.hello)
	}
}
