package admin_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
)

// Trip has the kinds of columns Company lacks: a calendar day, a number
// with decimals, an amount and a moment.
type Trip struct {
	ID     int64
	Name   string
	LeftOn date.Date
	Hours  *float64
	Fare   int64
	MetAt  *time.Time
}

func createTrips(ctx context.Context) error {
	return schema.Create(ctx, "trips", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Date("left_on")
		table.Double("hours").Nullable()
		table.BigInteger("fare")
		table.DateTime("met_at").Nullable()
	})
}

type Trips struct{ admin.Base[Trip] }

func (Trips) Meta() admin.Meta { return admin.Meta{Slug: "trips"} }
func (Trips) Table() []column.Column {
	return []column.Column{
		column.Text("name"), column.Date("left_on"), column.Number("hours"), column.Money("fare").Currency("EUR"),
	}
}

// A condition's Text is read as what its column holds: the same words
// RowSet.Text gives find the record again.
func TestAConditionAsPeopleWriteIt(t *testing.T) {
	client, made := firmsApp(t)
	category := idKey(*made["Old Mill"].CategoryID)
	mill := idKey(made["Old Mill"].ID)
	const all = "New Dock, New Oven, Old Mill"

	// Old Mill was made at 09:00 UTC on 2 January, New Oven a minute later
	// and New Dock two; in Istanbul that is 12:00 and on.
	for _, c := range []struct {
		column, op, text, want string
	}{
		{"name", "=", "New Oven", "New Oven"},
		{"name", "!=", "New Oven", "New Dock, Old Mill"},
		{"name", ">", "New Dock", "New Oven, Old Mill"},
		{"id", "=", mill, "Old Mill"},
		{"published", "=", "Live", "Old Mill"},
		{"published", "=", "draft", "New Dock, New Oven"},
		{"published", "!=", "true", "New Dock, New Oven"},
		{"category_id", "=", category, "New Oven, Old Mill"},
		{"founded_on", "=", "2001-03-04", "Old Mill"},
		{"founded_on", ">", "2001-03-04", "New Oven"},
		{"founded_on", ">=", "2001-03-04", "New Oven, Old Mill"},
		{"founded_on", "<=", "2001-03-04", "Old Mill"},
		{"founded_on", "<", "2001-03-04", ""},
		{"founded_on", "!=", "2001-03-04", "New Dock, New Oven"}, // one without a day is not on that day
		{"created_at", "=", "2026-01-02", all},
		{"created_at", "<=", "2026-01-02", all},
		{"created_at", ">=", "2026-01-02", all},
		{"created_at", ">", "2026-01-02", ""},
		{"created_at", "<", "2026-01-02", ""},
		{"created_at", "=", "2026-01-02 12:01", "New Oven"},
		{"created_at", ">", "2026-01-02 12:01", "New Dock"},
		{"created_at", ">=", "2026-01-02T12:01:00", "New Dock, New Oven"},
		{"created_at", "<", "2026-01-02 12:01", "Old Mill"},
		{"created_at", "<=", "2026-01-02T09:01:00Z", "New Oven, Old Mill"},
	} {
		res := client.WithToken("user@example.com").PostJSON("/admin/plugins/asker/rows/firms?tz=Europe/Istanbul", map[string]any{
			"Columns": []string{"name", c.column}, "Sort": "name", "Where": []map[string]any{{"Column": c.column, "Op": c.op, "Text": c.text}},
		})
		var set readSet
		if res.Status == 200 {
			decode(t, res.Body, &set)
		}
		if res.Status != 200 || set.names() != c.want {
			t.Errorf("%s %s %q = %q (%d), want %q: %s", c.column, c.op, c.text, set.names(), res.Status, c.want, res.Body)
		}
	}

	// In Honolulu it was still the 1st.
	for day, want := range map[string]float64{"2026-01-01": 3, "2026-01-02": 0} {
		client.WithToken("user@example.com").PostJSON("/admin/plugins/asker/rows/firms?tz=Pacific/Honolulu", map[string]any{
			"Columns": []string{"created_at"}, "Where": []map[string]any{{"Column": "created_at", "Op": "=", "Text": day}},
		}).AssertOK().AssertJSONPath("Total", want)
	}

	for _, c := range []struct{ column, op, text, want string }{
		{"published", "=", "maybe", "is true or false"},
		{"category_id", "=", "Bakery", "takes the id of the record"},
		{"id", "=", "1 or 1=1", "holds whole numbers"},
		{"founded_on", "=", "last spring", "holds days such as"},
		{"founded_on", "=", "2001-03-04 10:00", "holds days such as"},
		{"created_at", ">", "yesterday", "holds times such as"},
		{"created_at", "!=", "2026-01-02", "not !="},
		{"name", "=", "a\x00b", "zero bytes"},
		{"logo", "=", "logos/mill.png", "cannot be compared"},
	} {
		client.WithToken("user@example.com").PostJSON("/admin/plugins/asker/rows/firms", map[string]any{
			"Columns": []string{"name", c.column}, "Where": []map[string]any{{"Column": c.column, "Op": c.op, "Text": c.text}},
		}).AssertStatus(400).AssertSee(c.column + " ").AssertSee(c.want)
	}
}

func TestAConditionOnAmountsAndDays(t *testing.T) {
	client := newAuthApp(t, withAsker(keyed), func(c *admin.Config) {
		c.Resources, c.ContentLocales = []admin.Resource{Trips{}, Prices{}}, []string{"en", "tr"}
	})
	half := 1.5
	for _, trip := range []Trip{
		{Name: "Short", LeftOn: date.Date{Year: 2026, Month: 5, Day: 1}, Hours: &half, Fare: 1250},
		{Name: "Long", LeftOn: date.Date{Year: 2026, Month: 5, Day: 2}, Fare: 99900},
	} {
		if err := model.Create(client.Context(), &trip); err != nil {
			t.Fatal(err)
		}
	}
	ask := func(slug, column, op, text string) (int, string) {
		res := client.WithToken("admin@example.com").PostJSON("/admin/plugins/asker/rows/"+slug, map[string]any{
			"Columns": []string{"name", column}, "Sort": "name", "Where": []map[string]any{{"Column": column, "Op": op, "Text": text}},
		})
		var set readSet
		if res.Status == 200 {
			decode(t, res.Body, &set)
			return res.Status, set.names()
		}
		return res.Status, res.Body
	}
	for _, c := range []struct{ column, op, text, want string }{
		{"fare", "=", "12.50", "Short"}, {"fare", "=", "12.5", "Short"}, {"fare", ">", "12.50", "Long"}, {"fare", "<=", "999", "Long, Short"},
		{"hours", "=", "1.5", "Short"}, {"hours", ">", "2", ""},
		{"left_on", "=", "2026-05-02", "Long"}, {"left_on", "<", "2026-05-02", "Short"}, {"left_on", "!=", "2026-05-02", "Short"},
	} {
		if status, got := ask("trips", c.column, c.op, c.text); status != 200 || got != c.want {
			t.Errorf("%s %s %s = %d %q, want %q", c.column, c.op, c.text, status, got, c.want)
		}
	}
	for _, c := range []struct{ slug, column, text, want string }{
		{"trips", "fare", "a lot", "holds amounts such as 12.50"},
		{"trips", "hours", "NaN", "holds numbers"},
		{"trips", "left_on", "May", "holds days such as"},
		// Every language is in one column, and rich text is HTML.
		{"prices", "name", "Tea", "cannot be compared"},
		{"prices", "features", "Strong", "cannot be compared"},
	} {
		if status, got := ask(c.slug, c.column, "=", c.text); status != 400 || !strings.Contains(got, c.want) {
			t.Errorf("%s = %q is answered with %d %s, want %q", c.column, c.text, status, got, c.want)
		}
	}
}
