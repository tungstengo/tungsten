package backup_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/backup"
)

// A backup is worth what it restores. This makes one of a real PostgreSQL or
// MySQL server and restores it with the commands the docs give, over the
// damaged database and into an empty one. It needs the database's client
// tools and BACKUP_TEST_DATABASE_URL, whose user may create databases:
//
//	BACKUP_TEST_DATABASE_URL=postgres://postgres:secret@127.0.0.1:5432/backup go test ./...
func TestRestoringFromAServer(t *testing.T) {
	source := os.Getenv("BACKUP_TEST_DATABASE_URL")
	if source == "" {
		t.Skip("set BACKUP_TEST_DATABASE_URL to a PostgreSQL or MySQL server")
	}
	client := serverApp(t, source)
	ctx := client.Context()
	fill(t, ctx)
	want := contents(t, ctx)

	client.Command("backup:run").AssertSuccessful()
	dump := unpacked(t, client)

	// Over the same database, after the accident.
	for _, sql := range []string{"DELETE FROM backup_lines", "UPDATE backup_orders SET note = 'overwritten'", "INSERT INTO backup_orders (id, note, total, paid) VALUES (99, 'later', 1, false)"} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	restore(t, source, dump)
	if got := contents(t, ctx); !slices.Equal(got, want) {
		t.Errorf("restored over the damaged database:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// On a new server, where nothing is there yet.
	empty := emptyDatabase(t, ctx, source)
	restore(t, empty, dump)
	if got := contents(t, serverApp(t, empty).Context()); !slices.Equal(got, want) {
		t.Errorf("restored into an empty database:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The same for SQLite, whose backup is the database file itself.
func TestRestoringSQLite(t *testing.T) {
	dir := t.TempDir()
	client := serverApp(t, "sqlite:"+filepath.ToSlash(filepath.Join(dir, "app.sqlite")))
	fill(t, client.Context())
	want := contents(t, client.Context())
	client.Command("backup:run").AssertSuccessful()

	restored := serverApp(t, "sqlite:"+filepath.ToSlash(unpacked(t, client)))
	if got := contents(t, restored.Context()); !slices.Equal(got, want) {
		t.Errorf("restored:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func serverApp(t *testing.T, databaseURL string) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Plugins = []admin.Plugin{backup.New().Can(admin.Super)}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": databaseURL}), laraveltest.FakeDisk("local"))
}

// fill makes two tables, one pointing at the other, with what a copy may
// spoil: other alphabets, emoji, quotes, line breaks, NULL, bytes.
func fill(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, table := range []string{"backup_lines", "backup_orders"} {
		if err := schema.DropIfExists(ctx, table); err != nil {
			t.Fatal(err)
		}
	}
	if err := schema.Create(ctx, "backup_orders", func(table *schema.Blueprint) {
		table.ID()
		table.Text("note").Nullable()
		table.BigInteger("total")
		table.Boolean("paid")
		table.Binary("file").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "backup_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("backup_order_id").Constrained().RestrictOnDelete()
		table.String("name")
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("backup_orders").Insert(ctx,
		db.Values{"id": 1, "note": "Çay, kahve 🍵 'tek' \"çift\" \\ ters\nikinci satır", "total": int64(1) << 40, "paid": true, "file": []byte{0, 1, 0xff, '\'', '\\', '\n'}},
		db.Values{"id": 2, "note": nil, "total": -5, "paid": false, "file": nil},
	); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("backup_lines").Insert(ctx, db.Values{"id": 1, "backup_order_id": 1, "name": "Ürün"}, db.Values{"id": 2, "backup_order_id": 2, "name": "Product"}); err != nil {
		t.Fatal(err)
	}
}

// contents is every row of both tables, as text.
func contents(t *testing.T, ctx context.Context) []string {
	t.Helper()
	type order struct {
		ID    int64
		Note  *string
		Total int64
		Paid  bool
		File  []byte
	}
	type line struct {
		ID            int64
		BackupOrderID int64
		Name          string
	}
	orders, err := db.Table("backup_orders").OrderBy("id").Get[order](ctx)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := db.Table("backup_lines").OrderBy("id").Get[line](ctx)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, o := range orders {
		note := "NULL"
		if o.Note != nil {
			note = fmt.Sprintf("%q", *o.Note)
		}
		out = append(out, fmt.Sprintf("order %d %s %d %v %x", o.ID, note, o.Total, o.Paid, o.File))
	}
	for _, l := range lines {
		out = append(out, fmt.Sprintf("line %d of %d %q", l.ID, l.BackupOrderID, l.Name))
	}
	return out
}

// unpacked is the one backup on the disk, gunzipped into a file.
func unpacked(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	var files []string
	for f, err := range client.Disk("local").Files(client.Context(), "backups") {
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if len(files) != 1 {
		t.Fatalf("backups on the disk: %v", files)
	}
	data, err := client.Disk("local").Get(client.Context(), files[0])
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), strings.TrimSuffix(filepath.Base(files[0]), ".gz"))
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// restore runs what the docs say under "Restoring".
func restore(t *testing.T, databaseURL, dump string) {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	var cmd *exec.Cmd
	if strings.HasPrefix(u.Scheme, "postgres") {
		cmd = exec.Command("pg_restore", "--clean", "--if-exists", "--no-owner", "-d", databaseURL, dump)
	} else {
		in, err := os.Open(dump)
		if err != nil {
			t.Fatal(err)
		}
		defer in.Close()
		pass, _ := u.User.Password()
		cmd = exec.Command("mysql", "--host="+u.Hostname(), "--port="+u.Port(), "--user="+u.User.Username(), strings.TrimPrefix(u.Path, "/"))
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+pass)
		cmd.Stdin = in
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("restoring: %v\n%s", err, out)
	}
}

// emptyDatabase makes a database beside the source and returns its address.
func emptyDatabase(t *testing.T, ctx context.Context, source string) string {
	t.Helper()
	const name = "tungsten_restored"
	for _, sql := range []string{"DROP DATABASE IF EXISTS " + name, "CREATE DATABASE " + name} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}
