package admin_test

import (
	"errors"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/widget"
)

func TestWidgets(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Widgets = []widget.Widget{
				widget.CountStat("Companies", "companies"),
				widget.PerDay("New companies", "companies", "created_at", 7).Half(),
				widget.Bar("Broken", func(*web.Request) (widget.Chart, error) { return widget.Chart{}, errors.New("boom") }),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	// Yesterday noon stays yesterday at any hour of today; "26 hours ago"
	// would be the day before shortly after midnight.
	now := date.Now(client.Context())
	y, m, d := now.Date()
	yesterday := time.Date(y, m, d-1, 12, 0, 0, 0, now.Location())
	for i, at := range []time.Time{now, yesterday, yesterday, now.AddDate(0, 0, -40)} {
		c := Company{Name: string(rune('A' + i)), City: "Bursa", CreatedAt: at}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}

	client.GetJSON("/admin/api/widgets").AssertOK().
		AssertJSONPath("widgets.0.type", "stat").
		AssertJSONPath("widgets.0.data.value", 4).
		AssertJSONPath("widgets.0.data.delta", 200). // 3 in the last 30 days vs 1 before
		AssertJSONCount("widgets.0.data.trend", 12).
		AssertJSONPath("widgets.1.type", "line").
		AssertJSONPath("widgets.1.half", true).
		AssertJSONCount("widgets.1.data.values", 7).
		AssertJSONPath("widgets.1.data.values.6", 1).
		AssertJSONPath("widgets.1.data.values.5", 2).
		AssertJSONPath("widgets.2.failed", true)
}
