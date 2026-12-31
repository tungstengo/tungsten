package calendar_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"

	"github.com/tungstengo/tungsten/plugins/calendar"
)

// Visit is a stay from Arrival to Departure.
type Visit struct {
	ID        int64  `json:"id"`
	Guest     string `json:"guest"`
	Arrival   string `json:"arrival"`
	Departure string `json:"departure"`
	Status    string `json:"status"`
}

func (Visit) TableName() string { return "visits" }

// Visits leaves out the visits of "Hidden" (its Query), and may be created.
type Visits struct{ admin.Base[Visit] }

func (Visits) Meta() admin.Meta { return admin.Meta{Slug: "visits", Label: "Visits"} }
func (Visits) Table() []column.Column {
	return []column.Column{
		column.Text("guest"), column.Date("arrival"), column.Date("departure"), column.Badge("status"),
	}
}
func (Visits) Form() []field.Field {
	return []field.Field{field.Text("guest").Required(), field.Date("arrival"), field.Date("departure")}
}
func (Visits) Query(_ *web.Request, q *model.Builder[Visit]) *model.Builder[Visit] {
	return q.Where("guest", "!=", "Hidden")
}

// Private is the same table, for no one.
type Private struct{ Visits }

func (Private) Meta() admin.Meta                         { return admin.Meta{Slug: "private", Label: "Private"} }
func (Private) Can(*web.Request, admin.Op, *Visit) error { return auth.Deny("no") }

var visitsTable = db.Migration{Name: "2027_01_01_000000_create_visits_table", Run: func(ctx context.Context) error {
	return schema.Create(ctx, "visits", func(t *schema.Blueprint) {
		t.ID()
		t.String("guest")
		t.Date("arrival")
		t.Date("departure")
		t.String("status")
		t.BigInteger("price").Nullable()
	})
}}

func newApp(t *testing.T, plugin *calendar.Plugin, resources ...admin.Resource) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    drivers,
		Migrations: []db.Migration{visitsTable},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return nil }
			c.Resources = resources
			c.Plugins = []admin.Plugin{plugin}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(t)}), laraveltest.RefreshDatabase)
}

type event struct{ Source, ID, Title, Start, End, Tone, URL string }

type answer struct {
	Events    []event `json:"events"`
	Truncated bool    `json:"truncated"`
}

func events(t *testing.T, client *laraveltest.Client, query string) answer {
	t.Helper()
	var a answer
	body := client.GetJSON("/admin/plugins/calendar/events?" + query).AssertOK().Body
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// The calendar shows the visits that touch the days asked for, as the list
// shows them: one by Query left out, the tone of each by its status.
func TestEventsAreTheListsRecordsOnTheirDays(t *testing.T) {
	plugin := calendar.New().Show("visits", "arrival").Until("departure").Title("guest").
		Tone("status", map[string]string{"confirmed": "positive", "cancelled": "danger"})
	client := newApp(t, plugin, Visits{})
	for _, v := range []Visit{
		{Guest: "Ada", Arrival: "2026-12-30", Departure: "2027-01-02", Status: "confirmed"}, // spans the new year
		{Guest: "Ben", Arrival: "2027-01-10", Departure: "2027-01-11", Status: "cancelled"},
		{Guest: "Cem", Arrival: "2027-02-10", Departure: "2027-02-12", Status: "odd"},          // after the days asked
		{Guest: "Hidden", Arrival: "2027-01-05", Departure: "2027-01-06", Status: "confirmed"}, // left out by Query
	} {
		if err := model.Create(client.Context(), &v); err != nil {
			t.Fatal(err)
		}
	}
	got := events(t, client, "from=2027-01-01&to=2027-02-01")
	if len(got.Events) != 2 {
		t.Fatalf("events = %+v, want Ada (from last year) and Ben", got.Events)
	}
	ada, ben := got.Events[0], got.Events[1]
	if ada.Title != "Ada" || ada.Start != "2026-12-30" || ada.End != "2027-01-02" || ada.Tone != "positive" || ada.URL != "/admin/r/visits/"+ada.ID {
		t.Errorf("Ada = %+v", ada)
	}
	if ben.Title != "Ben" || ben.Tone != "danger" {
		t.Errorf("Ben = %+v", ben)
	}
	// A status no tone names is neutral.
	if cem := events(t, client, "from=2027-02-01&to=2027-03-01").Events; len(cem) != 1 || cem[0].Tone != "neutral" {
		t.Errorf("Cem = %+v", cem)
	}
}

// Job is a repair: it has no last day until it is done.
type Job struct {
	ID      int64      `json:"id"`
	Device  string     `json:"device"`
	Arrived date.Date  `json:"arrived"`
	Ready   *date.Date `json:"ready"`
}

type Jobs struct{ admin.Base[Job] }

func (Jobs) Meta() admin.Meta { return admin.Meta{Slug: "jobs", Label: "Jobs"} }
func (Jobs) Table() []column.Column {
	return []column.Column{column.Text("device"), column.Date("arrived"), column.Date("ready")}
}

// A record whose end is still empty stands on the day it starts: with an
// Until column it was left out without a word.
func TestARecordWithoutItsEndIsOnTheDayItStarts(t *testing.T) {
	client := newApp(t, calendar.New().Show("jobs", "arrived").Until("ready").Title("device"), Jobs{})
	if err := schema.Create(client.Context(), "jobs", func(t *schema.Blueprint) {
		t.ID()
		t.String("device")
		t.Date("arrived")
		t.Date("ready").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	day := func(s string) date.Date {
		d, err := date.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	done := day("2027-01-12")
	for _, j := range []Job{
		{Device: "Phone", Arrived: day("2027-01-10"), Ready: &done},
		{Device: "Radio", Arrived: day("2027-01-11")},
		{Device: "Laptop", Arrived: day("2026-11-02")}, // waits too, but its day is not on the screen
		{Device: "Watch", Arrived: day("2027-03-02")},
		{Device: "Tablet", Arrived: day("2026-12-20"), Ready: &done}, // began before, goes on
	} {
		if err := model.Create(client.Context(), &j); err != nil {
			t.Fatal(err)
		}
	}
	got := events(t, client, "from=2027-01-01&to=2027-02-01").Events
	if len(got) != 3 || got[0].Title != "Tablet" || got[1].Title != "Phone" || got[1].End != "2027-01-12" {
		t.Fatalf("events = %+v, want Tablet, Phone and Radio", got)
	}
	if radio := got[2]; radio.Title != "Radio" || radio.Start != "2027-01-11" || radio.End != "" {
		t.Errorf("Radio = %+v, want its one day", radio)
	}
}

// A span that is not two days in order, or longer than two months, is
// refused; a resource the user may not view is left out, and the page is
// not theirs when they may view none.
func TestEventsRefuseWhatTheyShouldNot(t *testing.T) {
	client := newApp(t, calendar.New().Show("visits", "arrival").Show("private", "arrival"), Visits{}, Private{})
	for _, q := range []string{"", "from=2027-01-10&to=2027-01-01", "from=2027-01-01&to=2027-06-01", "from=x&to=y"} {
		client.GetJSON("/admin/plugins/calendar/events?" + q).AssertStatus(422)
	}
	v := Visit{Guest: "Ada", Arrival: "2027-01-03", Departure: "2027-01-04"}
	if err := model.Create(client.Context(), &v); err != nil {
		t.Fatal(err)
	}
	// The same visit through Private is not on the calendar.
	if got := events(t, client, "from=2027-01-01&to=2027-02-01").Events; len(got) != 1 || got[0].Source != "visits" {
		t.Errorf("events = %+v", got)
	}

	page := client.GetJSON("/admin/api/pages/calendar").AssertOK().Body
	if !strings.Contains(page, `"create":"/admin/r/visits/create"`) || strings.Contains(page, `"private"`) {
		t.Errorf("the page's sources: %s", page)
	}

	none := newApp(t, calendar.New().Show("private", "arrival"), Visits{}, Private{})
	none.GetJSON("/admin/api/pages/calendar").AssertForbidden()
}

// A setup mistake stops the app at startup with what to fix.
func TestMistakesStopTheApp(t *testing.T) {
	for name, plugin := range map[string]*calendar.Plugin{
		"nothing to show": calendar.New(),
		"before any Show": calendar.New().Until("departure"),
		"use accent":      calendar.New().Show("visits", "arrival").Tone("status", map[string]string{"x": "purple"}),
		"is not a":        calendar.New().Show("visits", "arrival; drop"),
	} {
		err := plugin.Register(&admin.Registry{})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A resource the panel lacks, or a column its list lacks, stops the app at
// startup with the option to fix: the calendar reads only list columns.
func TestUnknownNamesStopTheAppAtStartup(t *testing.T) {
	start := func(plugin *calendar.Plugin) error {
		_, err := laravel.New(laravel.Options{
			Drivers: drivers,
			Packages: []laravel.Package{admin.New(func(c *admin.Config) {
				c.CanAccess = func(*web.Request) error { return nil }
				c.Resources = []admin.Resource{Visits{}}
				c.Plugins = []admin.Plugin{plugin}
			})},
		})
		return err
	}
	if err := start(calendar.New().Show("visits", "arrival").Until("departure").Title("guest").Tone("status", nil)); err != nil {
		t.Errorf("list columns: %v", err)
	}
	for want, plugin := range map[string]*calendar.Plugin{
		`Show("nothing"): the panel has no resource`:  calendar.New().Show("nothing", "arrival"),
		`Show("starts"): visits's list has no column`: calendar.New().Show("visits", "starts"),
		`Until("leaves")`: calendar.New().Show("visits", "arrival").Until("leaves"),
		`Title("name")`:   calendar.New().Show("visits", "arrival").Title("name"),
	} {
		if err := start(plugin); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// shyVisits hides one of its columns from everyone.
type shyVisits struct {
	Visits
	hidden string
}

func (s shyVisits) Table() []column.Column {
	out := []column.Column{column.Text("guest"), column.Date("arrival"), column.Date("departure"), column.Text("status")}
	for i, name := range []string{"guest", "arrival", "departure", "status"} {
		if name == s.hidden {
			out[i] = out[i].VisibleTo(func(*web.Request) bool { return false })
		}
	}
	return out
}

// second is another source, all of it open.
type second struct{ Visits }

func (second) Meta() admin.Meta { return admin.Meta{Slug: "second", Label: "Second"} }

// A column hidden from the user leaves the calendar without what it says,
// and the rest as it is: a source whose day is hidden is left out.
func TestAHiddenColumnLeavesTheRest(t *testing.T) {
	full := event{Source: "visits", Title: "Ada", Start: "2027-01-10", End: "2027-01-13", Tone: "positive"}
	for hidden, want := range map[string]*event{
		"guest":     {Source: "visits", Start: full.Start, End: full.End, Tone: full.Tone},
		"status":    {Source: "visits", Title: full.Title, Start: full.Start, End: full.End, Tone: "accent"},
		"departure": {Source: "visits", Title: full.Title, Start: full.Start, Tone: full.Tone},
		"arrival":   nil,
		"":          &full,
	} {
		t.Run(hidden, func(t *testing.T) {
			plugin := calendar.New().Show("visits", "arrival").Until("departure").Title("guest").
				Tone("status", map[string]string{"confirmed": "positive"}).Show("second", "arrival")
			client := newApp(t, plugin, shyVisits{hidden: hidden}, second{})
			v := Visit{Guest: "Ada", Arrival: "2027-01-10", Departure: "2027-01-13", Status: "confirmed"}
			if err := model.Create(client.Context(), &v); err != nil {
				t.Fatal(err)
			}
			got := events(t, client, "from=2027-01-01&to=2027-02-01").Events
			if n := len(got); (want != nil && n != 2) || (want == nil && n != 1) || got[n-1].Source != "second" {
				t.Fatalf("events: %+v", got)
			}
			if want == nil {
				return
			}
			want.ID, want.URL = got[0].ID, got[0].URL
			if hidden == "guest" {
				want.Title = "Visits #" + got[0].ID
			}
			if got[0] != *want {
				t.Errorf("without %q: %+v, want %+v", hidden, got[0], *want)
			}
			client.GetJSON("/admin/api/pages/calendar").AssertOK()
		})
	}
}

// A title with bytes that are not text, which SQLite keeps, takes no record
// off the calendar.
func TestATitleThatIsNotTextIsShown(t *testing.T) {
	if testServer != "" {
		t.Skip("PostgreSQL and MySQL refuse such a text; SQLite takes it")
	}
	client := newApp(t, calendar.New().Show("visits", "arrival").Title("guest"), Visits{})
	for _, guest := range []string{"Ada\xff", "Bo"} {
		if err := model.Create(client.Context(), &Visit{Guest: guest, Arrival: "2027-01-10", Departure: "2027-01-13", Status: "confirmed"}); err != nil {
			t.Fatal(err)
		}
	}
	got := events(t, client, "from=2027-01-01&to=2027-02-01").Events
	if len(got) != 2 || got[0].Title != "Ada\uFFFD" || got[1].Title != "Bo" {
		t.Errorf("events: %+v", got)
	}
}

// Bill is a visit with what it costs.
type Bill struct {
	ID        int64     `json:"id"`
	Guest     string    `json:"guest"`
	Price     int64     `json:"price"`
	Arrival   date.Date `json:"arrival"`
	Departure date.Date `json:"departure"`
	Status    string    `json:"status"`
}

func (Bill) TableName() string { return "visits" }

type Priced struct{ admin.Base[Bill] }

func (Priced) Meta() admin.Meta { return admin.Meta{Slug: "priced", Label: "Priced"} }
func (Priced) Table() []column.Column {
	return []column.Column{
		column.Money("price").Currency("EUR"), column.Date("arrival"), column.Date("departure"),
		column.Badge("status").Map(map[any]string{"odd": "Offen"}),
	}
}
func (Priced) Form() []field.Field { return []field.Field{field.Date("arrival")} }

// A title is written as the list shows the column, not as it is stored:
// 125000 for an amount of 1,250.00, and a badge's own value.
func TestATitleIsWhatTheListShows(t *testing.T) {
	for title, want := range map[string]string{"price": "1250.00", "status": "Offen", "departure": "2027-01-13"} {
		client := newApp(t, calendar.New().Show("priced", "arrival").Title(title), Priced{})
		if err := model.Create(client.Context(), &Bill{Price: 125000, Arrival: date.Date{Year: 2027, Month: 1, Day: 10}, Departure: date.Date{Year: 2027, Month: 1, Day: 13}, Status: "odd"}); err != nil {
			t.Fatal(err)
		}
		if got := events(t, client, "from=2027-01-01&to=2027-02-01").Events; len(got) != 1 || got[0].Title != want {
			t.Errorf("Title(%s): %+v, want %s", title, got, want)
		}
	}
}

// A date-time is on its day in the browser's time zone, up to a day away
// from the server's: the days beside the ones asked for come along, and the
// script leaves out what is off its screen. "There are more" is said only
// when there are.
func TestTheDaysBesideComeAlong(t *testing.T) {
	client := newApp(t, calendar.New().Show("visits", "arrival").Title("guest"), Visits{})
	add := func(guest, day string, n int) {
		t.Helper()
		rows := make([]db.Values, n)
		for i := range rows {
			rows[i] = db.Values{"guest": guest, "arrival": day, "departure": day, "status": "confirmed"}
		}
		for some := range slices.Chunk(rows, 100) {
			if err := db.Table("visits").Insert(client.Context(), some...); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("Two before", "2027-01-02", 1)
	add("Before", "2027-01-03", 1)
	add("After", "2027-01-11", 1)
	add("Two after", "2027-01-12", 1)
	const week = "from=2027-01-04&to=2027-01-11"
	got := events(t, client, week)
	if len(got.Events) != 2 || got.Events[0].Title != "Before" || got.Events[1].Title != "After" || got.Truncated {
		t.Errorf("events = %+v", got)
	}
	add("Guest", "2027-01-05", admin.MaxRows-2)
	if got := events(t, client, week); len(got.Events) != admin.MaxRows || got.Truncated {
		t.Errorf("%d events, more: %v", len(got.Events), got.Truncated)
	}
	// A day longer takes in one more.
	if got := events(t, client, "from=2027-01-04&to=2027-01-12"); len(got.Events) != admin.MaxRows || !got.Truncated {
		t.Errorf("%d events, more: %v", len(got.Events), got.Truncated)
	}
}

// Call is an appointment: On is its day, At its time.
type Call struct {
	ID int64     `json:"id"`
	On time.Time `json:"on"`
	At time.Time `json:"at"`
}

type Calls struct{ admin.Base[Call] }

func (Calls) Meta() admin.Meta       { return admin.Meta{Slug: "calls", Label: "Calls"} }
func (Calls) Table() []column.Column { return []column.Column{column.Date("on"), column.Date("at")} }

// An appointment at 16:00 in Los Angeles is midnight UTC of the next day. It
// went to the browser as that day, and stood on the wrong one without its
// time. A column of days still gives days.
func TestATimeAtMidnightUTCIsNoDay(t *testing.T) {
	client := newApp(t, calendar.New().Show("calls", "at").Until("at"), Calls{})
	days := newApp(t, calendar.New().Show("calls", "on").Until("on"), Calls{})
	for _, c := range []*laraveltest.Client{client, days} {
		if err := schema.Create(c.Context(), "calls", func(t *schema.Blueprint) {
			t.ID()
			t.Date("on")
			t.Timestamp("at")
		}); err != nil {
			t.Fatal(err)
		}
		midnight := time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC)
		if err := model.Create(c.Context(), &Call{On: midnight, At: midnight}); err != nil {
			t.Fatal(err)
		}
	}
	for want, c := range map[string]*laraveltest.Client{"2027-01-06T00:00:00Z": client, "2027-01-06": days} {
		got := events(t, c, "from=2027-01-01&to=2027-02-01").Events
		if len(got) != 1 || got[0].Start != want || got[0].End != want {
			t.Errorf("events = %+v, want one at %s", got, want)
		}
	}
}

// A record whose title is empty is named as one without a title column: it
// was a bar without a word.
func TestAnEventWithoutATitleIsNamed(t *testing.T) {
	client := newApp(t, calendar.New().Show("visits", "arrival").Title("guest"), Visits{})
	if err := model.Create(client.Context(), &Visit{Guest: " ", Arrival: "2027-01-10", Departure: "2027-01-13", Status: "confirmed"}); err != nil {
		t.Fatal(err)
	}
	got := events(t, client, "from=2027-01-01&to=2027-02-01").Events
	if len(got) != 1 || got[0].Title != "Visits #"+got[0].ID {
		t.Errorf("events: %+v", got)
	}
}
