package admin_test

import (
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
}
