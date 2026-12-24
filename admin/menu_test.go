package admin_test

import (
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// quietCategories stand in the manager's menu only.
type quietCategories struct{ Categories }

func (quietCategories) InMenu(r *web.Request) bool { return manages(r) }

// The dashboard may be the app's own numbers alone. The menu keeps its counts.
func TestTheDashboardCanBeTheWidgetsAlone(t *testing.T) {
	manager, clerk := newBothApp(t, func(c *admin.Config) { c.HideLatestRecords = true })
	manager.GetJSON("/admin/api/dashboard").AssertOK().AssertJSONPath("resources", []any{}).AssertDontSee("Shop")
	for _, s := range []bothSides{
		{path: "/admin/api/totals", both: []string{`"total":1`}, managers: []string{`"total":2`}},
		{path: "/admin/api/widgets", both: []string{"Companies"}, managers: []string{"Books"}},
	} {
		s.check(t, manager, clerk)
	}
}

// A resource kept out of someone's menu is off their dashboard and its
// counts too, and as open to them as before everywhere else.
func TestAResourceOutOfTheMenuStaysOpen(t *testing.T) {
	manager, clerk := newBothApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{bothCompanies{}, quietCategories{}} })
	for _, s := range []bothSides{
		{path: "/admin/api/totals", both: []string{"companies"}, managers: []string{"categories"}},
		{path: "/admin/api/dashboard", both: []string{`"slug":"companies"`}, managers: []string{`"slug":"categories"`}},
		{path: "/admin/api/schema", both: []string{`"slug":"categories"`}},
		{path: "/admin/api/r/categories", both: []string{"Bakers"}},
		{path: "/admin/api/view/categories/1", both: []string{"Bakers"}},
		{path: "/admin/api/r/companies/options/category_id", both: []string{"Bakers"}},
		{path: "/admin/api/r/companies/1", both: []string{"Bakers"}},
		{path: "/admin/api/r/companies?parent=categories&parent_id=1&relation=companies", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs"}},
	} {
		s.check(t, manager, clerk)
	}
	const unlisted = `"unlisted":true`
	if n := strings.Count(clerk.GetJSON("/admin/api/schema").AssertOK().Body, unlisted); n != 1 {
		t.Errorf("the clerk's schema has %d unlisted resources, want the categories", n)
	}
	manager.GetJSON("/admin/api/schema").AssertOK().AssertDontSee(unlisted)
}
