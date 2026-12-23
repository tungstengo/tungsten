package admin_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
)

// totalled is a TotalSet as "text=count totals", group by group.
func totalled(set admin.TotalSet) string {
	var out []string
	for _, g := range set.Groups {
		s := fmt.Sprintf("%s=%d", g.Text, g.Count)
		if len(g.Totals) > 0 {
			s += " " + strings.Join(g.Totals, "/")
		}
		out = append(out, s)
	}
	if set.More {
		out = append(out, "...")
	}
	return strings.Join(out, ", ")
}

func askTotals(t *testing.T, client *laraveltest.Client, path string, q map[string]any) (admin.TotalSet, string) {
	t.Helper()
	res := client.PostJSON("/admin/plugins/asker/totals/"+path, q)
	var set admin.TotalSet
	if res.Status != http.StatusOK {
		return set, fmt.Sprintf("%d %s", res.Status, res.Body)
	}
	decode(t, res.Body, &set)
	return set, ""
}

// Figures are of every record that matches, written as people write them,
// together or for each value of a column.
func TestTotalsOfAmountsAndNumbers(t *testing.T) {
	client := newAuthApp(t, withAsker(keyed), func(c *admin.Config) { c.Resources = []admin.Resource{Trips{}} })
	hours := func(h float64) *float64 { return &h }
	for _, trip := range []Trip{
		{Name: "Rome", LeftOn: date.Date{Year: 2025, Month: 12, Day: 31}, Hours: hours(0.1), Fare: 1250},
		{Name: "Rome", LeftOn: date.Date{Year: 2026, Month: 1, Day: 1}, Hours: hours(0.2), Fare: 1001},
		{Name: "Oslo", LeftOn: date.Date{Year: 2026, Month: 1, Day: 5}, Fare: 5_000_000_000_000_001},
		{Name: "Bern", LeftOn: date.Date{Year: 2026, Month: 5, Day: 3}, Hours: hours(4), Fare: -5},
	} {
		if err := model.Create(client.Context(), &trip); err != nil {
			t.Fatal(err)
		}
	}
	as := client.WithToken("admin@example.com")
	of := func(totals ...string) []map[string]any {
		var out []map[string]any
		for _, s := range totals {
			f, c, _ := strings.Cut(s, " ")
			out = append(out, map[string]any{"Func": f, "Column": c})
		}
		return out
	}
	for _, c := range []struct {
		name string
		q    map[string]any
		want string
	}{
		{"a count", map[string]any{}, "=4"},
		{"every figure of an amount, to the last cent", map[string]any{"Totals": of("sum fare", "min fare", "max fare")}, "=4 50000000000022.47/-0.05/50000000000000.01"},
		{"an average to the cent", map[string]any{"Totals": of("avg fare"), "Where": []map[string]any{{"Column": "name", "Op": "=", "Text": "Rome"}}}, "=2 11.26"},
		{"numbers without the noise of a float", map[string]any{"Totals": of("sum hours", "max hours"), "Where": []map[string]any{{"Column": "name", "Op": "=", "Text": "Rome"}}}, "=2 0.3/0.2"},
		{"nothing matches", map[string]any{"Totals": of("sum fare", "avg fare"), "Where": []map[string]any{{"Column": "name", "Op": "=", "Text": "Nowhere"}}}, "=0 0.00/"},
		{"the largest group first", map[string]any{"By": "name", "Totals": of("sum fare")}, "Oslo=1 50000000000000.01, Rome=2 22.51, Bern=1 -0.05"},
		{"by the count without a figure", map[string]any{"By": "name"}, "Rome=2, Bern=1, Oslo=1"},
		{"a group without a value last", map[string]any{"By": "name", "Totals": of("avg hours")}, "Bern=1 4, Rome=2 0.15, Oslo=1 "},
		{"and the other way around", map[string]any{"By": "name", "Totals": of("avg hours"), "Sort": "total"}, "Rome=2 0.15, Bern=1 4, Oslo=1 "},
		{"in the groups' order", map[string]any{"By": "name", "Sort": "-group"}, "Rome=2, Oslo=1, Bern=1"},
		{"cut", map[string]any{"By": "name", "Sort": "group", "Limit": 2}, "Bern=1, Oslo=1, ..."},
		{"not cut", map[string]any{"By": "name", "Sort": "group", "Limit": 3}, "Bern=1, Oslo=1, Rome=2"},
		{"an amount to group by", map[string]any{"By": "fare", "Sort": "group", "Limit": 1}, "-0.05=1, ..."},
		{"a number to group by, and none", map[string]any{"By": "hours", "Sort": "group"}, "0.1=1, 0.2=1, 4=1, =1"},
		{"days", map[string]any{"By": "left_on", "Every": "day"}, "2025-12-31=1, 2026-01-01=1, 2026-01-05=1, 2026-05-03=1"},
		{"weeks from Monday", map[string]any{"By": "left_on", "Every": "week"}, "2025-12-29=2, 2026-01-05=1, 2026-04-27=1"},
		{"months, latest first", map[string]any{"By": "left_on", "Every": "month", "Sort": "-group"}, "2026-05=1, 2026-01=2, 2025-12=1"},
		{"years, the most first", map[string]any{"By": "left_on", "Every": "year", "Sort": "-total"}, "2026=3, 2025=1"},
	} {
		// A day is the same day everywhere.
		for _, zone := range []string{"UTC", "Pacific/Honolulu"} {
			set, refused := askTotals(t, as, "trips?tz="+zone, c.q)
			if got := totalled(set); refused != "" || got != c.want {
				t.Errorf("%s = %q, want %q %s", c.name, got, c.want, refused)
			}
		}
	}
}

// Times fall in the day of the reader's zone, summer time included, in the
// first and last hours of a month too.
func TestTotalsByTimeInTheZone(t *testing.T) {
	client, made := firmsApp(t)
	for name, at := range map[string]time.Time{
		"Old Mill": time.Date(2026, 3, 28, 23, 30, 0, 0, time.UTC),  // 29 March 00:30 in Berlin, +1
		"New Oven": time.Date(2026, 6, 30, 22, 30, 0, 0, time.UTC),  // 1 July 00:30, +2
		"New Dock": time.Date(2025, 12, 31, 22, 30, 0, 0, time.UTC), // 23:30, +1
	} {
		if _, err := model.Query[Company]().WhereEq("id", made[name].ID).Update(client.Context(), map[string]any{"created_at": at}); err != nil {
			t.Fatal(err)
		}
	}
	as := client.WithToken("user@example.com")
	for _, c := range []struct{ zone, every, want string }{
		{"Europe/Berlin", "day", "2025-12-31=1, 2026-03-29=1, 2026-07-01=1"},
		{"Europe/Berlin", "month", "2025-12=1, 2026-03=1, 2026-07=1"},
		{"Europe/Istanbul", "year", "2026=3"},
		{"UTC", "month", "2025-12=1, 2026-03=1, 2026-06=1"},
		{"America/New_York", "week", "2025-12-29=1, 2026-03-23=1, 2026-06-29=1"},
	} {
		set, refused := askTotals(t, as, "firms?tz="+c.zone, map[string]any{"By": "created_at", "Every": c.every})
		if got := totalled(set); refused != "" || got != c.want {
			t.Errorf("by %s in %s = %q, want %q %s", c.every, c.zone, got, c.want, refused)
		}
	}
	// A mistyped year does not make a query as long as the centuries.
	if _, err := model.Query[Company]().WhereEq("id", made["New Dock"].ID).Update(client.Context(), map[string]any{"created_at": time.Date(1202, 5, 6, 12, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	set, refused := askTotals(t, as, "firms?tz=Europe/Berlin", map[string]any{"By": "created_at", "Every": "year"})
	if got := totalled(set); refused != "" || got != "1202=1, 2026=2" {
		t.Errorf("with a mistyped year = %q %s", got, refused)
	}
}

// Totals counts what the list shows this user and nothing else: what the
// resource's Query leaves out is in no figure, and a column they may not
// see is not there to ask about.
func TestTotalsKeepToWhatTheListShows(t *testing.T) {
	client, made := firmsApp(t)
	user, boss := client.WithToken("user@example.com"), client.WithToken("admin@example.com")
	category := idKey(*made["Old Mill"].CategoryID)

	set, refused := askTotals(t, user, "firms", map[string]any{"By": "category_id"})
	if got := totalled(set); refused != "" || got != "Bakery=2, =1" || fmt.Sprint(set.Groups[0].Value) != category || set.Groups[1].Value != nil {
		t.Errorf("by category = %q, values %v and %v %s", got, set.Groups[0].Value, set.Groups[1].Value, refused)
	}
	set, refused = askTotals(t, user, "firms", map[string]any{"By": "published"})
	if got := totalled(set); refused != "" || got != "Draft=2, Live=1" || set.Groups[0].Value != false {
		t.Errorf("by a badge over true and false = %q, value %v %s", got, set.Groups[0].Value, refused)
	}
	set, refused = askTotals(t, user, "firms", map[string]any{"Search": "new", "Where": []map[string]any{{"Column": "category_id", "Op": "="}}})
	if got := totalled(set); refused != "" || got != "=1" {
		t.Errorf("searched and without a category = %q %s", got, refused)
	}
	if set, refused := askTotals(t, boss, "firms", map[string]any{"By": "contact_email"}); refused != "" || totalled(set) != "=2, mill@example.com=1" {
		t.Errorf("an admin by e-mail = %q %s", totalled(set), refused)
	}

	where := func(column, op, text string) []map[string]any {
		return []map[string]any{{"Column": column, "Op": op, "Text": text}}
	}
	for _, c := range []struct {
		name string
		q    map[string]any
		want string
	}{
		{"by a hidden column", map[string]any{"By": "contact_email"}, `no list column "contact_email" this user may see`},
		{"where a hidden column", map[string]any{"Where": where("contact_email", "=", "mill@example.com")}, `no list column "contact_email"`},
		{"by the id, which the list does not show", map[string]any{"By": "id"}, `no list column "id"`},
		{"a total of ids", map[string]any{"Totals": []map[string]any{{"Func": "sum", "Column": "id"}}}, "id holds no numbers"},
		{"by a column of the page alone", map[string]any{"By": "city"}, `no list column "city"`},
		{"a total of words", map[string]any{"Totals": []map[string]any{{"Func": "sum", "Column": "name"}}}, "name holds no numbers"},
		{"a total of no column", map[string]any{"Totals": []map[string]any{{"Func": "sum", "Column": "price"}}}, `no list column "price"`},
		{"another function", map[string]any{"Totals": []map[string]any{{"Func": "count(*) --", "Column": "name"}}}, "a total is one of sum, avg, min, max"},
		{"times without every", map[string]any{"By": "created_at"}, "groups by created_at need every"},
		{"another every", map[string]any{"By": "created_at", "Every": "hour"}, "one of day, week, month, year"},
		{"every without times", map[string]any{"By": "name", "Every": "day"}, "every goes with"},
		{"every alone", map[string]any{"Every": "day"}, "every goes with"},
		{"a picture", map[string]any{"By": "logo"}, "logo has no single value"},
		{"another sort", map[string]any{"By": "name", "Sort": "name"}, "sorted by group or total"},
		{"another operator", map[string]any{"Where": where("name", "like", "x")}, `unknown operator "like"`},
	} {
		if set, refused := askTotals(t, user, "firms", c.q); !strings.HasPrefix(refused, "400 ") || !strings.Contains(strings.ReplaceAll(refused, `\"`, `"`), c.want) {
			t.Errorf("%s: %q %v, want %q", c.name, refused, set, c.want)
		}
	}
	if _, refused := askTotals(t, user, "nothing", nil); !strings.HasPrefix(refused, "404") {
		t.Errorf("a resource that is not there = %s", refused)
	}
}

// The matrix of roles holds for totals as for rows.
func TestTotalsKeepToTheRole(t *testing.T) {
	client := newAuthApp(t, withRoles, withAsker(keyed))
	seed(t, client, 2)
	user := client.WithToken("user@example.com")
	if set, refused := askTotals(t, user, "companies", nil); refused != "" || totalled(set) != "=2" {
		t.Errorf("a resource of the role = %q %s", totalled(set), refused)
	}
	if _, refused := askTotals(t, user, "categories", nil); !strings.HasPrefix(refused, "403") {
		t.Errorf("a resource out of the role = %s", refused)
	}
}

// So does the tenant.
func TestTotalsKeepToTheTenant(t *testing.T) {
	client := newAuthApp(t, withCityTenants, withAsker(keyed))
	seed(t, client, 6) // two companies in each of three cities
	in := client.WithToken("admin@example.com").WithHeader("X-Tenant", "İzmir")
	if set, refused := askTotals(t, in, "companies", nil); refused != "" || totalled(set) != "=2" {
		t.Errorf("in one tenant = %q %s", totalled(set), refused)
	}
	if _, refused := askTotals(t, client.WithToken("admin@example.com").WithHeader("X-Tenant", "Bursa"), "companies", nil); !strings.HasPrefix(refused, "403") {
		t.Errorf("in a tenant that is not theirs = %s", refused)
	}
}
