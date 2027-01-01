package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
)

// ownDatabase is the address of an empty database that this test alone uses,
// for requests with a transaction each: RefreshDatabase gives them one
// together.
func ownDatabase(t *testing.T, name string) string {
	t.Helper()
	server := testDatabaseURL()
	if strings.HasPrefix(server, "sqlite") {
		return "sqlite:" + filepath.ToSlash(filepath.Join(t.TempDir(), name+".sqlite"))
	}
	u, err := url.Parse(server)
	if err != nil {
		t.Fatal("ADMIN_TEST_DATABASE_URL is not a URL")
	}
	u.Path = "/" + name
	run := func(sql string) {
		t.Helper()
		conn, err := db.Open(db.Config{URL: server}, testDrivers...)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		if _, err := conn.ExecContext(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	drop := "DROP DATABASE IF EXISTS " + name
	if strings.HasPrefix(server, "postgres") {
		drop += " WITH (FORCE)"
	}
	run(drop)
	run("CREATE DATABASE " + name)
	t.Cleanup(func() { run(drop) })
	return u.String()
}

// Two people save a role without rights at the same moment. MySQL lets both
// look, then has each wait for the other and ends one: that one is told that
// the roles have changed, not of a server error.
func TestTwoRoleSavesAtOnce(t *testing.T) {
	var armed atomic.Bool
	var looks atomic.Int32
	both := make(chan struct{})
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers,
		// Both have looked before either writes, where the database lets them.
		QueryListener: func(ctx context.Context, q db.ExecutedQuery) {
			sql := strings.ToLower(q.SQL)
			if !armed.Load() || !db.InTransaction(ctx) || !strings.HasPrefix(sql, "select") || !strings.Contains(sql, "admin_permissions") {
				return
			}
			if looks.Add(1) == 2 {
				close(both)
			}
			select {
			case <-both:
			case <-time.After(300 * time.Millisecond): // the other waits for this one
			}
		},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Roles = &admin.Roles{
				Of:    func(*web.Request) []string { return []string{"admin"} },
				Super: "admin",
				List:  []admin.Role{{Name: "clerk", Label: "Clerk"}},
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": ownDatabase(t, "tungsten_roles_at_once")}))
	client.Command("migrate").AssertSuccessful()

	save := func(c *laraveltest.Client, op string) *webtest.Response {
		return c.PutJSON("/admin/api/roles", map[string]any{
			"clerk": map[string]any{"companies": []any{op}},
			"_seen": map[string]any{"clerk": map[string]any{}},
		})
	}
	other := client.NewBrowser()
	armed.Store(true)
	var theirs *webtest.Response
	var wg sync.WaitGroup
	wg.Go(func() { theirs = save(other, "update") })
	mine := save(client, "view")
	wg.Wait()
	if looks.Load() < 2 {
		t.Fatalf("%d looks at the grants: they are read in another way now", looks.Load())
	}

	got := []int{mine.Status, theirs.Status}
	slices.Sort(got)
	want := []int{http.StatusOK, http.StatusConflict}
	if strings.HasPrefix(testDatabaseURL(), "postgres") {
		// It locks the rows that are there, of which this role has none.
		want = []int{http.StatusOK, http.StatusOK}
	}
	if !slices.Equal(got, want) {
		t.Errorf("answers %v, want %v\n%s\n%s", got, want, mine.Body, theirs.Body)
	}
}
