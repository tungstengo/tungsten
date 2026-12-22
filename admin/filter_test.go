package admin_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/filter"
)

// directory seeds six companies across two categories, cities and months.
func directory(t *testing.T, client *laraveltest.Client) (cafe, garage int64) {
	t.Helper()
	cafe, garage = category(t, client, "Cafe"), category(t, client, "Garage")
	nov := func(d int) time.Time { return time.Date(2026, 11, d, 12, 0, 0, 0, time.UTC) }

	for _, c := range []Company{
		{Name: "Ada Cafe", City: "İzmir", CategoryID: &cafe, Published: true, CreatedAt: nov(1)},
		{Name: "Bora Cafe", City: "İzmir", CategoryID: &cafe, Published: false, CreatedAt: nov(10)},
		{Name: "Cem Cafe", City: "Ankara", CategoryID: &cafe, Published: true, CreatedAt: nov(20)},
		{Name: "Deniz Oto", City: "Bursa", CategoryID: &garage, Published: true, CreatedAt: nov(20)},
		{Name: "Efe Oto", City: "Ankara", CategoryID: &garage, Published: false, CreatedAt: nov(30)},
		{Name: "Fırat", City: "Bursa", Published: true, CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)},
	} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	return cafe, garage
}

func TestSchemaHasFilters(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONCount("resources.0.filters", 4).
		AssertJSONPath("resources.0.filters.0.type", "select").
		AssertJSONPath("resources.0.filters.1.true_label", "Live").
		AssertJSONPath("resources.0.filters.2.resource", "categories").
		AssertJSONPath("resources.0.filters.3.type", "date_range").
		AssertJSONCount("resources.1.filters", 0)
}

func TestFilters(t *testing.T) {
	client := newApp(t, allow)
	cafe, _ := directory(t, client)

	tests := map[string]int{
		"":                                  6,
		"filter[city]=%C4%B0zmir":           2,
		"filter[published]=1":               4,
		"filter[published]=0":               2,
		"filter[category_id]=" + itoa(cafe): 3,
		"filter[city]=Ankara&filter[published]=1":                               1,
		"filter[created_at][from]=2026-11-10":                                   5,
		"filter[created_at][to]=2026-11-20":                                     4,
		"filter[created_at][from]=2026-11-10&filter[created_at][to]=2026-11-20": 3,
		// Values that do not fit a filter are dropped, as if unset.
		"filter[city]=Paris":            6,
		"filter[published]=maybe":       6,
		"filter[created_at][from]=soon": 6,
		"filter[api_token]=tok_secret":  6,
	}
	for query, want := range tests {
		client.GetJSON("/admin/api/r/companies?"+query).AssertOK().AssertJSONPath("total", want)
	}
}

func TestRelationColumnLabels(t *testing.T) {
	client := newApp(t, allow)
	cafe, garage := directory(t, client)

	client.GetJSON("/admin/api/r/companies").AssertOK().
		AssertJSONPath("labels.category_id."+itoa(cafe), "Cafe").
		AssertJSONPath("labels.category_id."+itoa(garage), "Garage")
}

func TestFilterOptions(t *testing.T) {
	client := newApp(t, allow)
	directory(t, client)

	client.GetJSON("/admin/api/r/companies/options/category_id?q=gar").AssertOK().
		AssertJSONCount("data", 1).
		AssertJSONPath("data.0.label", "Garage")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

type DatedCompanies struct{ admin.Base[Company] }

func (DatedCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (DatedCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Date("created_at"), column.Date("founded_on")}
}
func (DatedCompanies) Filters() []filter.Filter {
	return []filter.Filter{filter.DateRange("created_at"), filter.DateRange("founded_on")}
}

// A date filter's day is the day the list shows: one in the browser's time
// zone. A DATE column has no time, so its days are the same everywhere.
func TestDateFilterTakesTheViewersDays(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{DatedCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	founded := time.Date(2020, 5, 17, 0, 0, 0, 0, time.UTC)
	// 01:30 on 22 December in Istanbul, 17:30 on the 21st in New York.
	night := Company{Name: "Night", FoundedOn: &founded, CreatedAt: time.Date(2026, 12, 21, 22, 30, 0, 0, time.UTC)}
	if err := model.Create(client.Context(), &night); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		column, day, zone string
		total             int
	}{
		{"created_at", "2026-12-22", "Europe/Istanbul", 1},
		{"created_at", "2026-12-21", "Europe/Istanbul", 0},
		{"created_at", "2026-12-21", "America/New_York", 1},
		{"created_at", "2026-12-22", "America/New_York", 0},
		// Without a zone, or with one nobody knows, the server's.
		{"created_at", night.CreatedAt.Local().Format(time.DateOnly), "", 1},
		{"created_at", night.CreatedAt.Local().Format(time.DateOnly), "Nowhere/Land", 1},
		{"founded_on", "2020-05-17", "Europe/Istanbul", 1},
		{"founded_on", "2020-05-17", "America/New_York", 1},
		{"founded_on", "2020-05-16", "America/New_York", 0},
		{"founded_on", "2020-05-18", "Europe/Istanbul", 0},
	} {
		query := "filter[" + c.column + "][from]=" + c.day + "&filter[" + c.column + "][to]=" + c.day + "&tz=" + c.zone
		t.Run(c.column+" "+c.day+" "+c.zone, func(t *testing.T) {
			client.GetJSON("/admin/api/r/companies?"+query).AssertOK().AssertJSONPath("total", c.total)
			rows := strings.Count(client.Get("/admin/api/r/companies/export?"+query).AssertOK().Body, "Night")
			if rows != c.total {
				t.Errorf("the export has %d rows, the list %d", rows, c.total)
			}
		})
	}

	// The page cannot know the browser's zone, so it leaves the list to it.
	if body := client.Get("/admin/r/companies?filter[created_at][from]=2026-12-22").AssertOK().Body; strings.Contains(body, "Night") || strings.Contains(body, "&#34;list&#34;") {
		t.Error("the page came with a list filtered by days of another zone")
	}
	if body := client.Get("/admin/r/companies").AssertOK().Body; !strings.Contains(body, "Night") {
		t.Error("without a date filter the page comes with its list")
	}
}
