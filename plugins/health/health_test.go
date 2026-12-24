package health_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/health"
)

func newApp(t *testing.T, env map[string]string, plugin ...*health.Plugin) *laraveltest.Client {
	t.Helper()
	vars := map[string]string{
		"DATABASE_URL":     "sqlite::memory:",
		"QUEUE_CONNECTION": "database",
		"APP_KEY":          "base64:MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
	}
	for k, v := range env {
		vars[k] = v
	}
	p := health.New()
	if len(plugin) > 0 {
		p = plugin[0]
	}
	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "0001_create_jobs_table", Run: queue.CreateTables}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{p}
		})},
	}, laraveltest.Env(vars), laraveltest.FakeDisk("local"), laraveltest.RefreshDatabase)
}

// The checks run on the page: the database, cache, disk and queue answer;
// the scheduler has never run until schedule:run does.
func TestTheChecks(t *testing.T) {
	client := newApp(t, nil).Freeze()
	page := client.GetJSON("/admin/api/pages/health").AssertOK()
	for i, want := range []struct{ check, status string }{
		{"Database", "ok"}, {"Cache", "ok"}, {"Storage", "ok"}, {"Queue", "ok"}, {"Scheduler", "fail"}, {"Production settings", "ok"},
	} {
		page.AssertJSONPath(jsonPath(i, "check"), want.check).AssertJSONPath(jsonPath(i, "status"), want.status)
	}

	client.Command("schedule:run").AssertSuccessful()
	client.GetJSON("/admin/api/pages/health").AssertOK().AssertJSONPath(jsonPath(4, "status"), "ok")
	client.Travel(5 * time.Minute)
	client.GetJSON("/admin/api/pages/health").AssertOK().AssertJSONPath(jsonPath(4, "status"), "fail")
}

// In production, debug mode and a plain http URL fail the settings check.
func TestProductionSettings(t *testing.T) {
	client := newApp(t, map[string]string{"APP_ENV": "production", "APP_DEBUG": "true", "APP_URL": "http://example.com"})
	client.GetJSON("/admin/api/pages/health").AssertOK().
		AssertJSONPath(jsonPath(5, "status"), "fail").
		AssertJSONPath(jsonPath(5, "detail"), "APP_DEBUG is on: error pages show messages and stacks to anyone; APP_URL is not https")
}

// An app without a worker or scheduler leaves those checks out: the page
// lists the rest, all passing, and nothing is scheduled.
func TestSkip(t *testing.T) {
	client := newApp(t, nil, health.New().Skip("Queue", "scheduler"))
	page := client.GetJSON("/admin/api/pages/health").AssertOK().AssertJSONMissing(jsonPath(4, "check"))
	for i, want := range []string{"Database", "Cache", "Storage", "Production settings"} {
		page.AssertJSONPath(jsonPath(i, "check"), want).AssertJSONPath(jsonPath(i, "status"), "ok")
	}
	page.AssertJSONPath("blocks.0.widgets.0.data.value", 4)
	client.Command("schedule:list").AssertSuccessful().AssertOutputMissing("health-heartbeat")
	newApp(t, nil).Command("schedule:list").AssertSuccessful().AssertOutputContains("health-heartbeat")
}

func TestSkipAnUnknownCheck(t *testing.T) {
	err := health.New().Skip("disk").Register(nil)
	if err == nil || !strings.Contains(err.Error(), `Skip("disk")`) {
		t.Errorf("Register = %v", err)
	}
}

func jsonPath(row int, col string) string {
	return "blocks.1.rows." + strconv.Itoa(row) + "." + col
}

// Run takes a context too, for a command or a scheduled task, and runs what
// the page skips.
func TestRunFromACommand(t *testing.T) {
	client := newApp(t, nil, health.New().Skip("queue"))
	results := health.Run(client.Context())
	if len(results) != 6 || results[0].Status != health.OK || results[3].Check != "Queue" {
		t.Errorf("results = %+v", results)
	}
}
