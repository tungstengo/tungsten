package admin_test

import (
	"testing"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// plannedTrips have a form over a column of the framework's own day type.
type plannedTrips struct{ Trips }

func (plannedTrips) Meta() admin.Meta { return admin.Meta{Slug: "trips", Import: true} }

func (plannedTrips) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Date("left_on").Required(), field.Number("fare")}
}

// A Date field fills a date.Date, the type Laravel for Go has for a DATE
// column, as it fills a time.Time.
func TestADateFieldFillsTheFrameworksDay(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Resources = []admin.Resource{plannedTrips{}}
		c.ActivityLog = true
	})
	signIn(t, client, "admin@example.com")

	trip := recordURL("trips", jsonID(t, client.PostJSON("/admin/api/r/trips", map[string]any{"name": "Rome", "left_on": "2026-03-29", "fare": 100}).AssertCreated()))
	client.GetJSON(trip).AssertOK().AssertSee(`"left_on":"2026-03-29"`)

	// The same day again is no change; another one is.
	client.PatchJSON(trip, map[string]any{"name": "Roma", "left_on": "2026-03-29"}).AssertOK()
	client.GetJSON("/admin/api/activity").AssertOK().AssertSee(`"Roma"`).AssertDontSee(`"left_on":{`)
	client.PatchJSON(trip, map[string]any{"left_on": "2026-12-31"}).AssertOK()
	client.GetJSON(trip).AssertOK().AssertSee(`"left_on":"2026-12-31"`)
	client.GetJSON("/admin/api/activity").AssertOK().AssertSee(`"left_on":{"from":"2026-03-29T00:00:00Z","to":"2026-12-31T00:00:00Z"}`)

	client.PatchJSON(trip, map[string]any{"left_on": nil}).AssertUnprocessable()
	client.PatchJSON(trip, map[string]any{"left_on": "31/12"}).AssertUnprocessable()
	client.GetJSON("/admin/api/r/trips?filter[left_on]=2026-12-31").AssertOK().AssertSee("Roma")
}

type filteredTrips struct{ plannedTrips }

func (filteredTrips) Filters() []filter.Filter { return []filter.Filter{filter.DateRange("left_on")} }

// SQLite keeps a date.Date as the text of its day, which stands before that
// day's midnight: a range compared with times lost its first day and took in
// the day after its last.
func TestADateRangeTakesTheFrameworksDays(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{filteredTrips{}} })
	signIn(t, client, "admin@example.com")
	for _, day := range []string{"2026-03-28", "2026-03-29", "2026-03-30", "2026-03-31"} {
		client.PostJSON("/admin/api/r/trips", map[string]any{"name": "Trip " + day, "fare": 1, "left_on": day}).AssertCreated()
	}
	for query, total := range map[string]int{
		"filter[left_on][from]=2026-03-29&filter[left_on][to]=2026-03-30": 2,
		"filter[left_on][from]=2026-03-29&filter[left_on][to]=2026-03-29": 1,
		"filter[left_on][from]=2026-03-31":                                1,
		"filter[left_on][to]=2026-03-28":                                  1,
		"filter[left_on][to]=2026-03-27":                                  0,
	} {
		for _, zone := range []string{"Europe/Istanbul", "America/New_York"} {
			client.GetJSON("/admin/api/r/trips?"+query+"&tz="+zone).AssertOK().AssertJSONPath("total", total)
		}
	}
}

type undatedTrips struct{ Trips }

func (undatedTrips) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Date("left_on"), field.Number("fare")}
}

// A plain date.Date has no empty value: the framework would write 0000-00-00,
// which it cannot read again, and with it the whole list. The form asks for
// the day even where the field forgot Required.
func TestAPlainDayIsNeverLeftEmpty(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{undatedTrips{}} })
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/r/trips", map[string]any{"name": "Rome", "fare": 1}).AssertUnprocessable().AssertSee(`"left_on":[{"rule":"required"`)
	client.PostJSON("/admin/api/r/trips", map[string]any{"name": "Rome", "fare": 1, "left_on": "2026-03-29"}).AssertCreated()
	client.GetJSON("/admin/api/r/trips").AssertOK().AssertSee("Rome")
}
