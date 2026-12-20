package admin_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
)

// importableCompanies are Companies that take an import.
type importableCompanies struct{ Companies }

func (c importableCompanies) Meta() admin.Meta {
	m := c.Companies.Meta()
	m.Import = true
	return m
}

// pickingCategories has an action whose form picks a company: its picker
// searches the companies resource, so the tenant must narrow it.
type pickingCategories struct{ Categories }

func (pickingCategories) Actions() []action.Action {
	return []action.Action{action.Row("assign", "Assign").Form(field.BelongsTo("company_id", "companies")).
		Handle(func(*web.Request, action.Input) (action.Result, error) { return action.Result{}, nil })}
}

// Every way to read or change records stays inside the tenant, not only
// the list: the export, a bulk action, the search, a picker, an import.
// seed puts Company 01 and 04 in Ankara, 02 and 05 in İzmir, 03 and 06 in
// Bursa; the admin works in Ankara.
func TestTenancyHoldsOnEveryPath(t *testing.T) {
	client := newAuthApp(t, withCityTenants, func(c *admin.Config) {
		c.Resources = []admin.Resource{importableCompanies{}, pickingCategories{}}
	})
	seed(t, client, 6)
	signIn(t, client, "admin@example.com")
	others := []string{"Company 02", "Company 03", "Company 05", "Company 06"}
	lacksOthers := func(where, body string) {
		t.Helper()
		for _, name := range others {
			if strings.Contains(body, name) {
				t.Errorf("%s shows %s, of another tenant:\n%s", where, name, body)
			}
		}
	}

	csv := client.Get("/admin/api/r/companies/export?columns=name").AssertOK().Body
	if !strings.Contains(csv, "Company 01") || !strings.Contains(csv, "Company 04") {
		t.Errorf("the export lacks the tenant's own companies:\n%s", csv)
	}
	lacksOthers("the export", csv)

	search := client.GetJSON("/admin/api/search?q=Company").AssertOK().AssertJSONPath("groups.0.total", 2).Body
	lacksOthers("the search", search)
	picker := client.GetJSON("/admin/api/r/categories/options/company_id?q=Company").AssertOK().Body
	if !strings.Contains(picker, "Company 01") {
		t.Errorf("the picker lacks the tenant's own companies: %s", picker)
	}
	lacksOthers("the picker", picker)
	// Nor by the ids a form already holds.
	lacksOthers("the picker's ids", client.GetJSON("/admin/api/r/categories/options/company_id?ids=2,3").AssertOK().Body)

	// A bulk action given another tenant's ids touches none of them.
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{4, 2, 3}}).AssertNotFound()
	client.AssertDatabaseCount("companies", 6)

	// An import's rows go into the tenant, whatever their city says.
	client.Upload("/admin/api/r/companies/import", nil, csvFile("Name;City\nImported;İzmir\n")).AssertOK().AssertJSONPath("imported", 1)
	client.AssertDatabaseHas("companies", db.Values{"name": "Imported", "city": "Ankara"})
}

// The export under a resource's Query, which narrows by user rather than
// by tenant.
func TestQueryHoldsOnEveryPath(t *testing.T) {
	client := newScopedApp(t) // sees Ada and Bora in İzmir; Cem is in Ankara
	csv := client.Get("/admin/api/r/companies/export").AssertOK().Body
	if !strings.Contains(csv, "Ada") || !strings.Contains(csv, "Bora") || strings.Contains(csv, "Cem") {
		t.Errorf("export under Query:\n%s", csv)
	}
	// A bulk action given an id outside it touches nothing (delete is
	// TestQueryScopesEverything's).
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{3}}).AssertNotFound()
	client.AssertDatabaseHas("companies", db.Values{"id": 3, "name": "Cem"})
}
