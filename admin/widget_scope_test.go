package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// widget.Count and CountPerDay count what the user's list shows: the
// resource's Query hides Ankara from an İzmir user, so its count is 2
// where TableCount, which reads the table, says 3.
func TestResourceWidgetsCountTheUsersRows(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{CityCompanies{}}
			c.Widgets = []widget.Widget{
				widget.Count("Companies", "companies"),
				widget.TableCount("Every row", "companies"),
				widget.CountPerDay("New", "companies", "created_at", 7),
			}
			c.Pages = []page.Page{page.New("numbers", "Numbers").Blocks(page.Widgets(widget.Count("Mine", "companies")))}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	for _, c := range []Company{{Name: "Ada", City: "İzmir"}, {Name: "Bora", City: "İzmir"}, {Name: "Cem", City: "Ankara"}} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	izmir := client.WithHeader("X-City", "İzmir")

	izmir.GetJSON("/admin/api/widgets").AssertOK().
		AssertJSONPath("widgets.0.resource", "companies").
		AssertJSONPath("widgets.0.data.value", 2).
		AssertJSONPath("widgets.1.data.value", 3).
		AssertJSONPath("widgets.2.data.values.6", 2)
	izmir.GetJSON("/admin/api/pages/numbers").AssertOK().AssertJSONPath("blocks.0.widgets.0.data.value", 2)

	// A user who may not view the resource does not get its widgets; the
	// table widget, without VisibleTo, still shows (that is its warning).
	none := izmir.WithHeader("X-Role", "none")
	none.GetJSON("/admin/api/widgets").AssertOK().
		AssertJSONPath("widgets.0.label", "Every row").
		AssertJSONMissingPath("widgets.1")
}
