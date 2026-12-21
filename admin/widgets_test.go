package admin_test

import (
	"errors"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/widget"
)

func TestWidgets(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Widgets = []widget.Widget{
				widget.TableCount("Companies", "companies"),
				widget.TableCountPerDay("New companies", "companies", "created_at", 7).Half(),
				widget.Bar("Broken", func(*web.Request) (widget.Chart, error) { return widget.Chart{}, errors.New("boom") }),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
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

// A chart of several series sends each with its name; one the panel cannot
// draw fails alone, and the rest of the dashboard loads.
func TestChartSeries(t *testing.T) {
	chart := func(label string, c widget.Chart) widget.Widget {
		return widget.Line(label, func(*web.Request) (widget.Chart, error) { return c, nil })
	}
	two := []widget.Series{{Name: "This year", Values: []float64{3, 5}}, {Name: "Last year", Values: []float64{2, 4}}}
	seven := make([]widget.Series, widget.MaxSeries+1)
	for i := range seven {
		seven[i] = widget.Series{Name: string(rune('A' + i)), Values: []float64{1, 2}}
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Widgets = []widget.Widget{
				chart("Two years", widget.Chart{Labels: []string{"Jan", "Feb"}, Series: two}),
				chart("Short", widget.Chart{Labels: []string{"Jan", "Feb"}, Series: []widget.Series{{Name: "A", Values: []float64{1}}}}),
				chart("Too many", widget.Chart{Labels: []string{"Jan", "Feb"}, Series: seven}),
				chart("Both", widget.Chart{Labels: []string{"Jan", "Feb"}, Values: []float64{1, 2}, Series: two}),
				chart("Nameless", widget.Chart{Labels: []string{"Jan", "Feb"}, Series: []widget.Series{{Values: []float64{1, 2}}}}),
				chart("One", widget.Chart{Labels: []string{"Jan", "Feb"}, Values: []float64{1, 2}}),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	client.GetJSON("/admin/api/widgets").AssertOK().
		AssertJSONPath("widgets.0.data.series.0.name", "This year").
		AssertJSONPath("widgets.0.data.series.1.values.1", 4).
		AssertJSONPath("widgets.0.failed", false).
		AssertJSONPath("widgets.1.failed", true).
		AssertJSONPath("widgets.2.failed", true).
		AssertJSONPath("widgets.3.failed", true).
		AssertJSONPath("widgets.4.failed", true).
		AssertJSONMissingPath("widgets.5.data.series").
		AssertJSONPath("widgets.5.data.values.1", 2)
}
