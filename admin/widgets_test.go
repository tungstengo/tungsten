package admin_test

import (
	"errors"
	"fmt"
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

// countingApp is a panel with the ready-made counts of its companies, at now,
// with one company made at each of times.
func countingApp(t *testing.T, now time.Time, days int, times []time.Time) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Widgets = []widget.Widget{
				widget.Count("Companies", "companies"),
				widget.TableCount("Companies", "companies"),
				widget.CountPerDay("New companies", "companies", "created_at", days),
				widget.TableCountPerDay("New companies", "companies", "created_at", days),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	client.TravelTo(now)
	for _, at := range times {
		if err := model.Create(client.Context(), &Company{Name: "A", City: "Bursa", CreatedAt: at.UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

// A day on which the clocks change has 23 or 25 hours; it is one bar all the
// same, and a time falls on its day where the app is, not in UTC.
func TestCountsPerDayAreCalendarDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zones here:", err)
	}
	// The app's day is the server's: date.Now gives the local zone, whatever
	// zone the clock was set in.
	local := time.Local
	time.Local = berlin
	t.Cleanup(func() { time.Local = local })
	for _, now := range []time.Time{time.Date(2026, 3, 31, 9, 0, 0, 0, berlin), time.Date(2026, 10, 27, 9, 0, 0, 0, berlin)} {
		t.Run(now.Format(time.DateOnly), func(t *testing.T) {
			y, m, d := now.Date()
			times := []time.Time{time.Date(y, m, d-5, 23, 59, 0, 0, berlin)} // the day before the first
			for i := range 5 {
				times = append(times, time.Date(y, m, d-i, 0, 1, 0, 0, berlin), time.Date(y, m, d-i, 23, 30, 0, 0, berlin))
			}
			res := countingApp(t, now, 5, times).GetJSON("/admin/api/widgets").AssertOK()
			for _, w := range []string{"widgets.2", "widgets.3"} {
				res.AssertJSONCount(w+".data.values", 5)
				for i := range 5 {
					day := time.Date(y, m, d-4+i, 0, 0, 0, 0, berlin).Format(time.DateOnly)
					res.AssertJSONPath(fmt.Sprintf("%s.data.labels.%d", w, i), day).AssertJSONPath(fmt.Sprintf("%s.data.values.%d", w, i), 2)
				}
			}
		})
	}
}

// The trend is twelve weeks back from this moment and the change compares
// 30 days with the 30 before, which end inside a week.
func TestACountsTrendAndChange(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	ago := func(days, minutes int) time.Time {
		return now.Add(-time.Duration(days)*24*time.Hour - time.Duration(minutes)*time.Minute)
	}
	times := []time.Time{
		ago(0, 1), ago(7, -1), // this week
		ago(7, 1),              // the week before
		ago(28, 1), ago(30, 1), // one week, on both sides of the 30 days
		ago(56, 1), ago(60, 1), // and of the 60
		ago(84, -1), ago(84, 1), // the last minute of the twelve weeks, and past it
	}
	res := countingApp(t, now, 5, times).GetJSON("/admin/api/widgets").AssertOK()
	for _, w := range []string{"widgets.0.data", "widgets.1.data"} {
		res.AssertJSONPath(w+".value", len(times)).AssertJSONCount(w+".trend", 12)
		for i, n := range []int{1, 0, 0, 2, 0, 0, 0, 2, 0, 0, 1, 2} {
			res.AssertJSONPath(fmt.Sprintf("%s.trend.%d", w, i), n)
		}
		// Four in the last 30 days, two in the 30 before.
		res.AssertJSONPath(w+".delta", 100)
	}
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
