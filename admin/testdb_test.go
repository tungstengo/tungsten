package admin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
)

// The suite runs on SQLite in memory, or on the database
// ADMIN_TEST_DATABASE_URL names, as CI does for PostgreSQL and MySQL:
//
//	ADMIN_TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1/admin go test ./...
var testDrivers = []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}

func testDatabaseURL() string {
	if url := os.Getenv("ADMIN_TEST_DATABASE_URL"); url != "" {
		return url
	}
	return "sqlite::memory:"
}

// testMigrations are every table the suite's apps use. On PostgreSQL and
// MySQL a test binary migrates one copy of the database once, with the
// first test's migrations, so every test passes the same list.
var testMigrations = []db.Migration{
	{Name: "create_companies", Run: createCompanies},
	{Name: "create_features", Run: createFeatures},
	{Name: "create_gifts", Run: createGifts},
	{Name: "create_labels", Run: createLabels},
	{Name: "create_products", Run: createProducts},
	{Name: "create_users", Run: createUsers},
	{Name: "create_racks", Run: createRacks},
	{Name: "create_trips", Run: createTrips},
	{Name: "create_towns", Run: createTowns},
	{Name: "create_bills", Run: createBills},
	{Name: "create_seats", Run: createSeats},
	{Name: "create_papers", Run: createPapers},
	{Name: "create_people", Run: createPeople},
}

func createGifts(ctx context.Context) error {
	return schema.Create(ctx, "gifts", func(table *schema.Blueprint) {
		table.ID()
		table.Text("name") // Text: translatable names keep one value per language as JSON
		table.Timestamps()
	})
}

// createRacks makes racks and the books that keep one from being deleted.
func createRacks(ctx context.Context) error {
	if err := schema.Create(ctx, "racks", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "books", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("rack_id").Constrained().RestrictOnDelete()
	})
}

// createLabels keeps translations in JSON columns: jsonb and json on
// PostgreSQL, json on MySQL, text on SQLite.
func createLabels(ctx context.Context) error {
	return schema.Create(ctx, "labels", func(table *schema.Blueprint) {
		table.ID()
		table.JSONB("name")
		table.JSON("note")
		table.Timestamps()
	})
}

// jsonID is the "id" of a JSON response, such as a record the API created.
func jsonID(t *testing.T, res *webtest.Response) int64 {
	t.Helper()
	var body struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil || body.ID == 0 {
		t.Fatalf("response has no id: %v\n%s", err, res.Body)
	}
	return body.ID
}

// recordURL is the API URL of one record of a resource.
func recordURL(resource string, id int64) string {
	return fmt.Sprintf("/admin/api/r/%s/%d", resource, id)
}

// addPanelTables appends the panel's tables the app's own list lacks, on a
// shared database only: on SQLite each test migrates its own.
func addPanelTables(options *laravel.Options) {
	if strings.HasPrefix(testDatabaseURL(), "sqlite") {
		return
	}
	have, err := laravel.Migrations(*options)
	if err != nil {
		return // New reports it
	}
	for _, m := range admin.TableMigrations() {
		if !slices.ContainsFunc(have, func(h db.Migration) bool { return h.Name == m.Name }) {
			options.Migrations = append(options.Migrations, m)
		}
	}
}

// resetRegistered marks the tests whose reset is registered.
var resetRegistered sync.Map

// resetIDs starts every table's IDs at 1 again once a test's transaction has
// rolled back. Each test runs in a transaction that is never committed, and
// on PostgreSQL and MySQL a rollback does not take back the IDs it used, so
// without this a test's records would get IDs that depend on the tests
// before it. It is installed before RefreshDatabase, so its cleanup runs
// after the rollback; RefreshDatabase has set the copy's URL by then.
//
// A test may build several clients. Only the first registers the reset: its
// cleanup runs last, once every client's transaction has rolled back, since
// MySQL's ALTER TABLE waits for open transactions that used the table.
//
// It also adds the panel's tables the app does not turn on, on PostgreSQL
// and MySQL: the first test app migrates the shared copy for every test
// after it, which may turn on more (an activity log under Tenancy, say).
var resetIDs = laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
	addPanelTables(options)
	if _, done := resetRegistered.LoadOrStore(t, true); done {
		return
	}
	t.Cleanup(func() {
		resetRegistered.Delete(t)
		url := options.Config.Database.URL
		var tables, reset string
		switch {
		case strings.HasPrefix(url, "postgres"):
			tables = `select table_name from information_schema.columns where table_schema = current_schema() and column_name = 'id' and column_default like 'nextval%'`
			reset = `select setval(pg_get_serial_sequence('"%[1]s"', 'id'), coalesce((select max(id) from "%[1]s"), 0) + 1, false)`
		case strings.HasPrefix(url, "mysql"):
			// information_schema.tables.auto_increment is a cached statistic in
			// MySQL 8 and may be empty; the column's extra is not.
			tables = `select table_name from information_schema.columns where table_schema = database() and extra like '%auto_increment%'`
			reset = "alter table `%s` auto_increment = 1" // InnoDB takes the max id + 1
		default:
			return // SQLite: every test has a new database
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := db.Open(db.Config{URL: url}, testDrivers...)
		if err != nil {
			t.Errorf("resetIDs: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		rows, err := conn.QueryContext(ctx, tables)
		if err != nil {
			t.Errorf("resetIDs: %v", err)
			return
		}
		var names []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err == nil {
				names = append(names, name)
			}
		}
		_ = rows.Close()
		if len(names) == 0 {
			t.Errorf("resetIDs: no table with an auto-increment id in %s", url)
		}
		for _, name := range names {
			if _, err := conn.Exec(ctx, fmt.Sprintf(reset, name)); err != nil {
				// A lock the test left behind fails here instead of hanging.
				t.Errorf("resetIDs: %s: %v", name, err)
			}
		}
	})
})
