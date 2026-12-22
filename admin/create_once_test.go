package admin_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
)

// Laravel for Go runs a query once more when the connection drops under it,
// except in a transaction. A new record outside one could be saved twice, if
// the database had kept the first: so each is inserted in one, a plain form
// without links, media or uploads too.
func TestARecordIsInsertedInATransaction(t *testing.T) {
	var mu sync.Mutex
	inserted := map[bool]int{}
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		QueryListener: func(ctx context.Context, q db.ExecutedQuery) {
			if sql := strings.ToLower(q.SQL); strings.HasPrefix(sql, "insert") && strings.Contains(strings.NewReplacer("`", "", `"`, "").Replace(sql), "into companies") {
				mu.Lock()
				defer mu.Unlock()
				inserted[db.InTransaction(ctx)]++
			}
		},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{TrashCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada"}).AssertCreated()

	mu.Lock()
	defer mu.Unlock()
	if inserted[true] != 1 || inserted[false] != 0 {
		t.Fatalf("%d inserts in a transaction and %d outside one, want 1 and 0", inserted[true], inserted[false])
	}
}
