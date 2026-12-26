package backup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

func slowApp(t *testing.T, backUp func(context.Context) (string, error)) (*Plugin, *laraveltest.Client) {
	t.Helper()
	p := New().Can(admin.Super)
	p.patience, p.backUp = time.Millisecond, backUp
	return p, laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{p}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.FakeDisk("local"))
}

const press = "/admin/api/pages/backups/forms/run"

// The button answers while a large database is still being copied, and the
// copy goes on: Laravel for Go ends a request, and its context, after 30 s.
func TestALargeBackupOutlivesTheRequest(t *testing.T) {
	copied := false
	_, client := slowApp(t, func(ctx context.Context) (string, error) {
		select {
		case <-time.After(300 * time.Millisecond):
			copied = true
			return "backups/large", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	res := client.PostJSON(press, map[string]any{}).AssertOK()
	if !strings.Contains(res.Body, "The backup goes on") {
		t.Errorf("the button says %s", res.Body)
	}
	// The test's request returns once its background work has finished.
	if !copied {
		t.Error("the copy was stopped with the request")
	}
	if body := client.GetJSON("/admin/api/pages/backups").AssertOK().Body; strings.Contains(body, "backup failed") || strings.Contains(body, "being made") {
		t.Errorf("the page still speaks of it: %s", body)
	}
}

// One that fails after the button was answered is reported, and the page
// says so until one succeeds.
func TestABackupThatFailsLateIsTold(t *testing.T) {
	fail := errors.New("pg_dump: the disk is full")
	_, client := slowApp(t, func(context.Context) (string, error) {
		time.Sleep(100 * time.Millisecond)
		return "backups/x", fail
	})
	client.PostJSON(press, map[string]any{}).AssertOK()
	body := client.GetJSON("/admin/api/pages/backups").AssertOK().Body
	if !strings.Contains(body, "The last backup failed") || strings.Contains(body, "disk is full") {
		t.Errorf("the page says %s", body)
	}
	fail = nil
	client.PostJSON(press, map[string]any{}).AssertOK()
	if body := client.GetJSON("/admin/api/pages/backups").AssertOK().Body; strings.Contains(body, "backup failed") {
		t.Errorf("the page still says it failed: %s", body)
	}
}

// A second press does not start a second copy beside the first.
func TestOneBackupAtATime(t *testing.T) {
	made := 0
	p, client := slowApp(t, func(context.Context) (string, error) { made++; return "backups/x", nil })
	p.begin(time.Now())
	if res := client.PostJSON(press, map[string]any{}).AssertOK(); !strings.Contains(res.Body, "being made already") || made != 0 {
		t.Errorf("%d made, and the button says %s", made, res.Body)
	}
	if body := client.GetJSON("/admin/api/pages/backups").AssertOK().Body; !strings.Contains(body, "A backup is being made") {
		t.Errorf("the page says %s", body)
	}
}
