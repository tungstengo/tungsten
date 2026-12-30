package logs_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/logs"
)

func newApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: drivers,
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
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(t)}), laraveltest.RefreshDatabase)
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
	id, err := db.Table("log_entries").Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.can.delete", true)
	client.DeleteJSON(fmt.Sprintf("/admin/api/r/logs/%d", id)).AssertSuccessful()
	client.AssertDatabaseCount("log_entries", 0)
}

// A record an older release stored as it came, on SQLite, does not close the
// list.
func TestAnOldRecordThatIsNotTextIsShown(t *testing.T) {
	if testServer != "" {
		t.Skip("PostgreSQL and MySQL refuse such a text; SQLite takes it")
	}
	client := newApp(t)
	if err := db.Table("log_entries").Insert(client.Context(), db.Values{"level": "ERROR", "message": "no plan \x00\xff", "logged_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	if body := client.GetJSON("/admin/api/r/logs").AssertOK().Body; !strings.Contains(body, "no plan") {
		t.Errorf("the list: %s", body)
	}
}

// A record says which request it came from, as the app's own log does.
func TestARecordNamesItsRequest(t *testing.T) {
	client := newApp(t)
	client.Get("/boom").AssertServerError()
	if err := client.Tick("logs-flush"); err != nil {
		t.Fatal(err)
	}
	if kept, err := db.Table("log_entries").Value[string](client.Context(), "context"); err != nil || !strings.Contains(kept, `"request_id":"`) {
		t.Errorf("context = %s, %v", kept, err)
	}
}

// A database that does not take the records is reported once, not every two
// seconds, and again when it fails anew; the report itself is not kept, or
// it would be the next to fail.
func TestAFailedWriteIsReportedOnce(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	rename := func(from, to string) {
		t.Helper()
		if err := schema.Rename(ctx, from, to); err != nil {
			t.Fatal(err)
		}
	}
	rename("log_entries", "away")
	for i, want := range []bool{true, false, false} {
		client.Get("/boom").AssertServerError()
		if err := client.Tick("logs-flush"); (err != nil) != want {
			t.Errorf("flush %d: %v", i, err)
		}
	}
	rename("away", "log_entries")
	client.Get("/boom").AssertServerError()
	if err := client.Tick("logs-flush"); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("log_entries", 1)
	rename("log_entries", "away")
	client.Get("/boom").AssertServerError()
	if err := client.Tick("logs-flush"); err == nil {
		t.Error("a new failure was not reported")
	}
}
