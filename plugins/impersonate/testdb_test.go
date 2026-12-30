package impersonate_test

import (
	"context"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
)

// The tests run on SQLite in memory, or on the server that
// PLUGIN_TEST_DATABASE_URL names, whose user may create databases. CI does
// both:
//
//	PLUGIN_TEST_DATABASE_URL=postgres://postgres:secret@127.0.0.1:5432/postgres go test ./...
var testServer = os.Getenv("PLUGIN_TEST_DATABASE_URL")

var drivers = []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}

var databases atomic.Int64

// testDatabase is the address of an empty database for one app, as each has
// on SQLite: two apps of a test do not wait for each other's rows, and the
// first row's id is 1. It goes when the test ends.
func testDatabase(t *testing.T) string {
	t.Helper()
	if testServer == "" {
		return "sqlite::memory:"
	}
	u, err := url.Parse(testServer)
	if err != nil {
		t.Fatal("PLUGIN_TEST_DATABASE_URL is not a URL")
	}
	name := "tungsten_impersonate_" + strconv.FormatInt(databases.Add(1), 10) + "_test"
	u.Path = "/" + name
	t.Cleanup(func() {
		conn, err := db.Open(db.Config{URL: testServer}, drivers...)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		// laraveltest numbers the copy it makes, and stays connected to it.
		drop := "DROP DATABASE IF EXISTS " + name + "_1"
		if strings.HasPrefix(testServer, "postgres") {
			drop += " WITH (FORCE)"
		}
		if _, err := conn.ExecContext(context.Background(), drop); err != nil {
			t.Error(err)
		}
	})
	return u.String()
}
