package logs_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/logs"
)

func newApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/boom", func(*web.Request) *web.Response { return web.Fail(errors.New("billing: the card was declined")) })
			route.Get("/plan", func(r *web.Request) *web.Response {
				return web.Fail(errors.New("billing: no plan " + r.URL.Query().Get("name")))
			})
		}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{logs.New()}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
}

// A visitor who sends bytes no text holds cannot hide what was logged beside
// them. PostgreSQL refuses such a text; SQLite takes it.
func TestABadByteHidesNothing(t *testing.T) {
	client := newApp(t)
	client.Get("/boom").AssertServerError()
	client.Get("/plan?name=%00%ff").AssertServerError()
	if err := client.Tick("logs-flush"); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("log_entries", 2)
	if body := client.GetJSON("/admin/api/r/logs").AssertOK().Body; !strings.Contains(body, "no plan \uFFFD\uFFFD") {
		t.Errorf("the list: %s", body)
	}
}

// An error the app reports reaches the table at the next flush and the
// panel lists it; the requests that went well are not kept.
func TestReportedErrorsAreKept(t *testing.T) {
	client := newApp(t)
	client.Get("/boom").AssertServerError()
	client.AssertDatabaseCount("log_entries", 0)
	if err := client.Tick("logs-flush"); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("log_entries", 1)
	client.GetJSON("/admin/api/r/logs").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.level", "ERROR")
	client.GetJSON("/admin/api/r/logs?tab=errors").AssertOK().AssertJSONCount("data", 1)
	if body := client.GetJSON("/admin/api/r/logs").Body; !strings.Contains(body, "billing: the card was declined") {
		t.Errorf("the error's text is not in the list: %s", body)
	}

	// Read and deleted, never written from the panel.
	client.PostJSON("/admin/api/r/logs", map[string]any{"message": "x"}).AssertStatus(http.StatusMethodNotAllowed)
}

// A record an older release stored as it came, on SQLite, does not close the
// list.
func TestAnOldRecordThatIsNotTextIsShown(t *testing.T) {
	client := newApp(t)
	if err := db.Table("log_entries").Insert(client.Context(), db.Values{"level": "ERROR", "message": "no plan \x00\xff", "logged_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	if body := client.GetJSON("/admin/api/r/logs").AssertOK().Body; !strings.Contains(body, "no plan") {
		t.Errorf("the list: %s", body)
	}
}
