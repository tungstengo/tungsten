package admin_test

import (
	"context"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
)

// changes collects the RecordChanged events a test app hears.
type changes struct {
	mu  sync.Mutex
	got []admin.RecordChanged
}

func (c *changes) hear(_ context.Context, e admin.RecordChanged) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.got = append(c.got, e)
	return nil
}

func (c *changes) actions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.got))
	for i, e := range c.got {
		out[i] = e.Resource + ":" + e.RecordID + ":" + e.Action
	}
	return out
}

func TestWritesDispatchRecordChanged(t *testing.T) {
	heard := &changes{}
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Listeners:  []laravel.Listener{laravel.Listen(heard.hear)},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{TrashCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	// The activity log is off: listeners hear of writes all the same.
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada"}).AssertSuccessful()
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Ada Lovelace"}).AssertSuccessful()
	client.DeleteJSON("/admin/api/r/companies/1").AssertSuccessful()
	client.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": []any{1}}).AssertSuccessful()

	want := []string{"companies:1:created", "companies:1:updated", "companies:1:deleted", "companies:1:restored"}
	got := heard.actions()
	if len(got) != len(want) {
		t.Fatalf("heard %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("heard %v, want %v", got, want)
		}
	}

	// A failed write tells no one.
	client.PatchJSON("/admin/api/r/companies/99", map[string]any{"name": "Nobody"}).AssertNotFound()
	if n := len(heard.actions()); n != len(want) {
		t.Fatalf("a failed write was dispatched: %v", heard.actions())
	}
}
