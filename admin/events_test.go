package admin_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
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
		Migrations: testMigrations,
		Listeners:  []laravel.Listener{laravel.Listen(heard.hear)},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{TrashCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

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

// An event says what changed, by field name, and never a password.
func TestRecordChangedSaysWhatChanged(t *testing.T) {
	heard := &changes{}
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Listeners:  []laravel.Listener{laravel.Listen(heard.hear)},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{auditUsers{}}
			c.Settings = []field.Field{field.Text("site_name")}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	client.PostJSON("/admin/api/r/users", map[string]any{"name": "Ada", "email": "ada@example.com", "password": "first-secret-1"}).AssertSuccessful()
	heard.mu.Lock()
	id := heard.got[0].RecordID
	heard.mu.Unlock()
	client.PatchJSON("/admin/api/r/users/"+id, map[string]any{"name": "Ada Lovelace", "password": "second-secret-2"}).AssertSuccessful()
	// With the activity log off, the settings page is heard too.
	client.PatchJSON("/admin/api/settings", map[string]any{"site_name": "Shop"}).AssertOK()

	heard.mu.Lock()
	defer heard.mu.Unlock()
	if len(heard.got) != 3 {
		t.Fatalf("heard %d events, want 3: %+v", len(heard.got), heard.got)
	}
	created, updated, settings := heard.got[0], heard.got[1], heard.got[2]
	if created.Title != "Ada" || created.Values["email"] != "ada@example.com" || created.Changes != nil {
		t.Errorf("created = %+v", created)
	}
	if updated.Title != "Ada Lovelace" || updated.Changes["name"] != (admin.Change{From: "Ada", To: "Ada Lovelace"}) || updated.Values != nil {
		t.Errorf("updated = %+v", updated)
	}
	if _, ok := updated.Changes["email"]; ok {
		t.Errorf("an unchanged field is in Changes: %+v", updated.Changes)
	}
	for _, e := range heard.got {
		if s := fmt.Sprintf("%+v", e); strings.Contains(s, "first-secret-1") || strings.Contains(s, "second-secret-2") {
			t.Errorf("an event holds a password: %s", s)
		}
	}
	if settings.Resource != "@settings" || settings.Action != "settings" {
		t.Errorf("settings = %+v", settings)
	}
}

// hearing is a plugin that listens to the panel's writes, as the docs
// show a plugin doing it.
type hearing struct{ heard *changes }

func (hearing) Name() string { return "hearing" }

func (h hearing) Register(r *admin.Registry) error {
	r.App().Listeners(laravel.Listen(h.heard.hear))
	return nil
}

// A change to the role matrix is heard once, as the roles page, with the
// activity log off too: an app may keep another system in step with it.
func TestRoleChangesAreHeardWithTheLogOff(t *testing.T) {
	heard := &changes{}
	client := newAuthApp(t, withRoles, func(c *admin.Config) {
		c.ActivityLog = false
		c.Plugins = append(c.Plugins, hearing{heard})
	})
	signIn(t, client, "admin@example.com")
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"companies": []any{"view"}}}).AssertOK()

	got := heard.actions()
	if len(got) != 1 || got[0] != admin.ResourceRoles+"::roles" {
		t.Errorf("heard %v, want one %s change", got, admin.ResourceRoles)
	}
}
