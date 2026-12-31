package admin_test

import (
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/widget"
)

// withCityTenants splits companies by city: the admin works in Ankara and
// İzmir, the other user only in Bursa.
func withCityTenants(c *admin.Config) {
	c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
	c.Widgets = []widget.Widget{widget.TableCount("Companies", "companies"), widget.TableCount("Users", "users")}
	c.Tenancy = &admin.Tenancy{
		Label:  "City",
		Column: "city",
		Of: func(r *web.Request) []admin.Tenant {
			if auth.User[User](r).IsAdmin {
				return []admin.Tenant{{ID: "Ankara", Name: "Ankara"}, {ID: "İzmir", Name: "İzmir"}}
			}
			return []admin.Tenant{{ID: "Bursa", Name: "Bursa"}}
		},
	}
}

func totalOf(t *testing.T, body string) float64 {
	t.Helper()
	var page struct{ Total float64 }
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	return page.Total
}

func TestTenancy(t *testing.T) {
	client := newAuthApp(t, withCityTenants)
	seed(t, client, 6) // two companies in each of Ankara, İzmir, Bursa

	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/schema").AssertJSONPath("tenant_label", "City").AssertJSONPath("tenant.name", "Ankara").AssertJSONPath("tenants.1.name", "İzmir")
	if n := totalOf(t, client.GetJSON("/admin/api/r/companies").AssertOK().Body); n != 2 {
		t.Fatalf("Ankara lists %v companies, want 2", n)
	}
	// The panel's widget helpers count inside the tenant too; a table
	// without the tenant column is counted whole.
	client.GetJSON("/admin/api/widgets").AssertJSONPath("widgets.0.data.value", 2.0).AssertJSONPath("widgets.1.data.value", 2.0)

	// Another tenant's record is not there at all.
	client.GetJSON("/admin/api/r/companies/2").AssertNotFound()
	client.PatchJSON("/admin/api/r/companies/2", map[string]any{"name": "Taken"}).AssertNotFound()

	// The form has no tenant field; a new record gets the tenant, and an
	// edit cannot move a record to another one.
	var schema struct {
		Resources []struct {
			Form []struct{ Name string } `json:"form"`
		} `json:"resources"`
	}
	_ = json.Unmarshal([]byte(client.GetJSON("/admin/api/schema").Body), &schema)
	for _, f := range schema.Resources[0].Form {
		if f.Name == "city" {
			t.Fatal("the tenant column is in the form")
		}
	}
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Yeni", "city": "Bursa"}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"name": "Yeni", "city": "Ankara"})
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Moved", "city": "Bursa"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "name": "Moved", "city": "Ankara"})

	// Switching: only to the user's own tenants.
	client.PostJSON("/admin/api/tenant", map[string]any{"id": "Bursa"}).AssertForbidden()
	client.PostJSON("/admin/api/tenant", map[string]any{"id": "İzmir"}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertJSONPath("tenant.name", "İzmir")
	if n := totalOf(t, client.GetJSON("/admin/api/r/companies").Body); n != 2 {
		t.Fatalf("İzmir lists %v companies, want 2", n)
	}
	client.GetJSON("/admin/api/r/companies/2").AssertOK()

	// Search stays inside the tenant too; tenancy_paths_test.go follows the
	// other paths (export, bulk actions, pickers, import).
	if n := totalOf(t, client.GetJSON("/admin/api/r/companies?search=Company").Body); n != 2 {
		t.Fatalf("search across tenants: %v", n)
	}

	signIn(t, client, "user@example.com")
	client.GetJSON("/admin/api/schema").AssertJSONPath("tenant.name", "Bursa")
	client.GetJSON("/admin/api/r/companies/1").AssertNotFound()
}

func TestNoTenantNoPanel(t *testing.T) {
	client := newAuthApp(t, withCityTenants, func(c *admin.Config) {
		c.Tenancy.Of = func(*web.Request) []admin.Tenant { return nil }
	})
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/schema").AssertForbidden()
}

// The activity log is split by tenant too: an entry names a record and what
// changed in it, which another tenant must not see.
func TestActivityStaysInItsTenant(t *testing.T) {
	client := newAuthApp(t, withCityTenants, func(c *admin.Config) { c.ActivityLog = true })
	signIn(t, client, "admin@example.com") // works in Ankara
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ankara Secret"}).AssertCreated()

	signIn(t, client, "user@example.com") // works in Bursa
	if body := client.GetJSON("/admin/api/activity").AssertOK().Body; strings.Contains(body, "Ankara Secret") {
		t.Fatalf("Bursa sees Ankara's activity: %s", body)
	}
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bursa Note"}).AssertCreated()
	client.GetJSON("/admin/api/activity").AssertJSONPath("data.0.title", "Bursa Note").AssertJSONCount("data", 1)
}

// JSON's numbers are floats, which Go writes as 1.234567e+06 from a million
// on: nobody could switch to such a tenant.
func TestATenantWithALongIDIsSwitchedTo(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Tenancy = &admin.Tenancy{Column: "category_id", Of: func(*web.Request) []admin.Tenant {
			return []admin.Tenant{{ID: int64(5), Name: "Five"}, {ID: int64(1234567), Name: "Large"}}
		}}
	})
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/tenant", map[string]any{"id": 1234567}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK().AssertJSONPath("tenant.name", "Large")
	client.PostJSON("/admin/api/tenant", map[string]any{"id": 1234568}).AssertForbidden()
}
