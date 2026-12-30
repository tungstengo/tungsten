package admin_test

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// timedTrips have a date and time in their form.
type timedTrips struct{ Trips }

func (timedTrips) Meta() admin.Meta { return admin.Meta{Slug: "trips", Import: true} }

func (timedTrips) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Date("met_at")}
}

func (timedTrips) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.DateTime("met_at"), field.Date("left_on").Default("2026-12-24")}
}

// A date and time is one moment, whatever zone it is written in: the panel's
// form names one, and a file is on the clock of who brings it, as an export
// is. What a program sends without a zone is UTC.
func TestADateAndTimeIsOneMoment(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{timedTrips{}} })
	signIn(t, client, "admin@example.com")
	met := func(id int64, want any) {
		t.Helper()
		client.GetJSON(recordURL("trips", id)).AssertOK().AssertJSONPath("data.met_at", want)
	}
	const want = "2026-12-24T07:20:00Z"
	for _, sent := range []string{want, "2026-12-24T10:20:00+03:00", "2026-12-24T07:20"} {
		met(jsonID(t, client.PostJSON("/admin/api/r/trips", map[string]any{"name": sent, "fare": 1, "met_at": sent}).AssertCreated()), want)
	}

	// A file's times come back as an export of the same browser wrote them.
	file := "name,met_at\nA,2026-12-24 10:20\nB,24.12.2026\nC,2026-12-24T10:20:00+01:00\nD,\n"
	client.Upload("/admin/api/r/trips/import?tz=Europe/Istanbul", nil, csvFile(file)).AssertOK().AssertJSONPath("imported", 4)
	for i, want := range []any{want, "2026-12-23T21:00:00Z", "2026-12-24T09:20:00Z", nil} {
		met(int64(4+i), want)
	}
	client.Get("/admin/api/r/trips/export?tz=Europe/Istanbul").AssertOK().AssertSee("A,2026-12-24 10:20").AssertSee("C,2026-12-24 12:20")
	client.Upload("/admin/api/r/trips/import?tz=Europe/Istanbul", nil, csvFile("name,met_at\nE,soon\n")).AssertUnprocessable()

	// Seconds are written where there are any, and read back.
	client.PostJSON("/admin/api/r/trips", map[string]any{"name": "F", "fare": 1, "met_at": "2026-12-24T07:20:45Z"}).AssertCreated()
	client.Get("/admin/api/r/trips/export?tz=Europe/Istanbul").AssertOK().AssertSee("F,2026-12-24 10:20:45")
	client.Upload("/admin/api/r/trips/import?tz=Europe/Istanbul", nil, csvFile("name,met_at\nG,2026-12-24 10:20:45\n")).AssertOK().AssertJSONPath("imported", 1)
	client.GetJSON("/admin/api/r/trips?search=G").AssertSee(`"met_at":"2026-12-24T07:20:45Z"`)
}

// The hour that a clock set back shows twice goes out and comes back as the
// one it was.
func TestTheHourThatComesTwiceReadsBack(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{timedTrips{}} })
	signIn(t, client, "admin@example.com")
	// In New York 01:30 comes at 05:30 and at 06:30 UTC that day; in March
	// the clock leaps over 02:30.
	times := []string{"2026-11-01T05:30:00Z", "2026-11-01T06:30:00Z", "2026-11-01T06:30:15Z", "2026-11-01T07:30:00Z", "2026-03-08T07:30:00Z"}
	for _, at := range times {
		client.PostJSON("/admin/api/r/trips", map[string]any{"name": at, "fare": 1, "met_at": at}).AssertCreated()
	}
	file := client.Get("/admin/api/r/trips/export?columns=name,met_at&sort=id&tz=America/New_York").AssertOK().Body
	client.Upload("/admin/api/r/trips/import?tz=America/New_York", nil, csvFile(file)).AssertOK().AssertJSONPath("imported", len(times))
	for i := range times {
		var got struct {
			Data struct {
				Name  string
				MetAt string `json:"met_at"`
			}
		}
		decode(t, client.GetJSON(recordURL("trips", int64(len(times)+1+i))).AssertOK().Body, &got)
		if got.Data.MetAt != got.Data.Name {
			t.Errorf("%s came back as %s from\n%s", got.Data.Name, got.Data.MetAt, file)
		}
	}
	// Every other time is written as people read it.
	if !strings.Contains(file, ",2026-11-01 02:30\n") || strings.Count(file, "T01:30") != 2 {
		t.Errorf("the file:\n%s", file)
	}
}
