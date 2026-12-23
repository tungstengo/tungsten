package lg_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// testContext is a context with a database: SQLite in memory, or the server
// ADMIN_TEST_DATABASE_URL names, as CI sets for PostgreSQL and MySQL.
func testContext(t *testing.T) context.Context {
	t.Helper()
	url := os.Getenv("ADMIN_TEST_DATABASE_URL")
	if url == "" {
		url = "sqlite::memory:"
	}
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}},
		laraveltest.Env(map[string]string{"DATABASE_URL": url}))
	return client.Context()
}

// TimeBucket runs on the database: each stored UTC time, moved by the
// offset, lands in the right day, week (from Monday) and month.
func TestTimeBucket(t *testing.T) {
	ctx := testContext(t)
	stamp := func(s string) string {
		switch db.From(ctx).Dialect() {
		case db.Postgres:
			return "CAST('" + s + "' AS timestamp)"
		case db.MySQL, db.MariaDB:
			return "CAST('" + s + "' AS DATETIME)"
		}
		return "'" + s + "'"
	}
	cases := []struct {
		at     string
		offset int
		unit   string
		want   string
	}{
		{"2026-12-13 10:00:00", 0, "day", "2026-12-13"},
		// 23:30 UTC is the next day in Istanbul (+3h), and still the same
		// day in New York (-5h).
		{"2026-12-13 23:30:00", 180, "day", "2026-12-14"},
		{"2026-12-14 02:00:00", -300, "day", "2026-12-13"},
		// 13 December 2026 is a Sunday: its week starts Monday the 7th.
		{"2026-12-13 10:00:00", 0, "week", "2026-12-07"},
		{"2026-12-14 00:00:00", 0, "week", "2026-12-14"},
		{"2026-12-13 22:00:00", 180, "week", "2026-12-14"},
		{"2026-12-31 23:00:00", 0, "month", "2026-12"},
		{"2026-12-31 23:00:00", 180, "month", "2027-01"},
		{"2026-12-31 23:00:00", 0, "year", "2026"},
		{"2026-12-31 23:00:00", 180, "year", "2027"},
	}
	for _, c := range cases {
		expr := lg.TimeBucket(ctx, "t", c.unit, c.offset)
		query := fmt.Sprintf("select %s as b from (select %s as t) as x", expr, stamp(c.at))
		row, err := db.SelectOne[struct{ B string }](ctx, query)
		if err != nil {
			t.Fatalf("%s %s %+d: %v\n%s", c.unit, c.at, c.offset, err, query)
		}
		if row.B != c.want {
			t.Errorf("%s of %s at %+d minutes = %q, want %q", c.unit, c.at, c.offset, row.B, c.want)
		}
	}
}

// A zone with summer time moves each time by the offset it had then, in
// one query.
func TestZonedBucket(t *testing.T) {
	ctx := testContext(t)
	// Berlin in 2026: +1h, +2h from 29 March 01:00 UTC, +1h from 25 October.
	at := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 1, 0, 0, 0, time.UTC) }
	berlin := []lg.Shift{{Until: at(3, 29), Minutes: 60}, {Until: at(10, 25), Minutes: 120}, {Minutes: 60}}
	kind := map[bool]string{true: "timestamp", false: "datetime"}[db.From(ctx).Dialect() == db.Postgres]
	if db.From(ctx).Dialect() == db.SQLite {
		kind = "text"
	}
	if _, err := db.Exec(ctx, "create table bucketed (t "+kind+" null)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(ctx, "drop table bucketed") })
	for _, c := range []struct{ at, day, week, month string }{
		{"2026-03-28 22:30:00", "2026-03-28", "2026-03-23", "2026-03"}, // 23:30, winter
		{"2026-03-31 22:30:00", "2026-04-01", "2026-03-30", "2026-04"}, // 00:30, summer
		{"2026-10-31 22:30:00", "2026-10-31", "2026-10-26", "2026-10"}, // 23:30, winter again
	} {
		if _, err := db.Exec(ctx, "delete from bucketed"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, "insert into bucketed (t) values ('"+c.at+"')"); err != nil {
			t.Fatal(err)
		}
		for unit, want := range map[string]string{"day": c.day, "week": c.week, "month": c.month, "year": "2026"} {
			row, err := db.SelectOne[struct{ B string }](ctx, "select "+lg.ZonedBucket(ctx, "x.t", unit, berlin)+" as b from bucketed as x")
			if err != nil {
				t.Fatal(err)
			}
			if row.B != want {
				t.Errorf("the %s of %s UTC in Berlin = %q, want %q", unit, c.at, row.B, want)
			}
		}
	}
}
