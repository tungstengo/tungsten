package backup_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/backup"
)

// No RefreshDatabase: VACUUM INTO cannot run inside the transaction it
// wraps a test in.
func newApp(t *testing.T, plugin *backup.Plugin) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{plugin.Can(admin.Super)}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.FakeDisk("local"))
}

// backup:run writes a gzipped SQLite database to the disk; past Keep the
// oldest go.
func TestBackups(t *testing.T) {
	client := newApp(t, backup.New().Keep(2)).Freeze()
	for range 3 {
		client.Command("backup:run").AssertSuccessful()
		client.Travel(time.Minute)
	}
	var files []string
	for f, err := range client.Disk("local").Files(client.Context(), "backups") {
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if len(files) != 2 {
		t.Fatalf("kept %v, want 2", files)
	}
	data, err := client.Disk("local").Get(client.Context(), files[0])
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 16)
	if _, err := io.ReadFull(gz, head); err != nil || string(head) != "SQLite format 3\x00" {
		t.Fatalf("the backup is not a SQLite database: %q, %v", head, err)
	}

	// The page lists them, each a download link; a name the listing does
	// not give, or a path, is not found.
	body := client.GetJSON("/admin/api/pages/backups").AssertOK().Body
	name := files[0][len("backups/"):]
	if !strings.Contains(body, "/admin/plugins/backup/download?file="+name) {
		t.Errorf("the page does not link %s: %s", name, body)
	}
	client.Get("/admin/plugins/backup/download?file="+name).AssertOK().AssertHeader("Content-Disposition", `attachment; filename="`+name+`"`)
	client.Get("/admin/plugins/backup/download?file=../.env").AssertStatus(http.StatusNotFound)
	client.Get("/admin/plugins/backup/download?file=").AssertStatus(http.StatusNotFound)
}

// The page's button backs up too.
func TestBackUpNow(t *testing.T) {
	client := newApp(t, backup.New())
	client.PostJSON("/admin/api/pages/backups/forms/run", map[string]any{}).AssertOK()
	n := 0
	for _, err := range client.Disk("local").Files(client.Context(), "backups") {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 1 {
		t.Fatalf("%d backups, want 1", n)
	}
}

type visitor struct{ ID string }

func (v visitor) AuthIdentifier() string  { return v.ID }
func (visitor) AuthPassword() string      { return "" }
func (visitor) AuthRememberToken() string { return "" }

// A demo account's password is on the sign-in page: its visitors see the
// backups listed, without links, and a download is refused.
func TestDemoAccountsDoNotDownload(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{backup.New().Can(admin.Super)}
			c.DemoAccounts = []admin.DemoAccount{{Label: "Admin", Email: "demo@example.com", Password: "password"}}
			c.User = func(*web.Request) admin.UserInfo { return admin.UserInfo{Name: "Demo", Email: "demo@example.com"} }
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.FakeDisk("local"))
	client.Command("backup:run").AssertSuccessful()
	demo := client.ActingAs(&visitor{ID: "7"})

	body := demo.GetJSON("/admin/api/pages/backups").AssertOK().Body
	if strings.Contains(body, "/plugins/backup/download") || !strings.Contains(body, "Downloads are off for demo accounts") {
		t.Errorf("a demo visitor's page: %s", body)
	}
	var name string
	for f, err := range client.Disk("local").Files(client.Context(), "backups") {
		if err != nil {
			t.Fatal(err)
		}
		name = f[len("backups/"):]
	}
	demo.Get("/admin/plugins/backup/download?file=" + name).AssertStatus(http.StatusForbidden)
}
