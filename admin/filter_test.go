package admin_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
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
		// Values that do not fit a filter are dropped, as if unset...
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
