package main

import (
	"encoding/json"
	"fmt"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"hotel/booking"
	"hotel/desk"
	"hotel/models"
	"hotel/timeline"
)

const chart = "/admin/plugins/timeline-chart/data"

func chartOf(t *testing.T, who *laraveltest.Client, query string) timeline.Data {
	t.Helper()
	var d timeline.Data
	if err := json.Unmarshal([]byte(who.GetJSON(chart+query).AssertOK().Body), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// The chart has every room of the house and none of another's, and its bars
// cover exactly the nights that are sold.
func TestTheChartIsTheNightsSold(t *testing.T) {
	client := newHotel(t)
	ctx := client.Context()
	boss := as(t, client, "manager@example.com")
	house := houseCalled(t, client, "pilot-station")
	from := date.Today(ctx).AddDays(-10)
	d := chartOf(t, boss, fmt.Sprintf("?from=%s&days=40", from))
	if len(d.Rows) != 34 || d.Days != 40 || d.From != from {
		t.Fatalf("%d rooms, %d days from %s", len(d.Rows), d.Days, d.From)
	}
	// Each tone a bar can have is in the legend.
	keys := map[string]bool{}
	for _, k := range d.Legend {
		keys[k.Tone] = true
	}
	for _, b := range d.Bars {
		if tone := b.Tone; !keys[tone] && (tone != "" || !keys["neutral"]) {
			t.Errorf("no legend for a %q bar", tone)
		}
	}
	drawn := map[string]int64{}
	for _, b := range d.Bars {
		for day := b.From; day.Before(b.To); day = day.AddDays(1) {
			key := fmt.Sprint(b.Row, " on ", day)
			if other, ok := drawn[key]; ok {
				t.Errorf("room %s has both %d and %d", key, other, b.ID)
			}
			drawn[key] = b.ID
		}
	}
	nights, err := model.Query[models.RoomNight]().WhereEq("hotel_id", house.ID).WhereGe("night", from).WhereLt("night", from.AddDays(40)).Get(ctx)
	if err != nil || len(nights) == 0 {
		t.Fatal(len(nights), err)
	}
	for _, n := range nights {
		if drawn[fmt.Sprint(n.RoomID, " on ", n.Night)] != n.ReservationID {
			t.Errorf("room %d on %s is sold to %d and drawn for %d", n.RoomID, n.Night, n.ReservationID, drawn[fmt.Sprint(n.RoomID, " on ", n.Night)])
		}
	}
	for _, b := range d.Bars {
		r := mustFind[models.Reservation](t, client, b.ID)
		if r.HotelID != house.ID {
			t.Errorf("stay %d of house %d is on the chart", b.ID, r.HotelID)
		}
	}
}

// A guest who moved has a bar in each room, also when they come back to the
// first one.
func TestAMovedGuestHasTwoBars(t *testing.T) {
	client := newHotel(t)
	ctx := client.Context()
	from, _ := far(client, 1)
	kind, err := model.Query[models.RoomType]().WhereEq("slug", "sea-room").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	res, err := booking.Book(ctx, booking.Request{RoomType: kind, Arrival: from, Departure: from.AddDays(5), Guests: 1, Source: models.FromDesk, Name: "Ada", Email: "ada@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := model.Query[models.Room]().WhereEq("room_type_id", kind.ID).WhereNe("id", res.RoomID).OrderBy("id").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("room_nights").WhereEq("reservation_id", res.ID).WhereEq("night", from.AddDays(2)).Update(ctx, db.Values{"room_id": other.ID}); err != nil {
		t.Fatal(err)
	}
	var got []string
	// Asked from the middle of the stay: the bars still begin where they begin.
	for _, b := range chartOf(t, as(t, client, "desk@example.com"), "?days=7&from="+from.AddDays(3).String()).Bars {
		if b.ID == res.ID {
			got = append(got, fmt.Sprintf("%d: %d-%d", b.Row, from.DaysUntil(b.From), from.DaysUntil(b.To)))
		}
	}
	want := fmt.Sprintf("[%d: 0-2 %d: 2-3 %d: 3-5]", res.RoomID, other.ID, res.RoomID)
	if fmt.Sprint(got) != want {
		t.Errorf("bars %v, want %s", got, want)
	}
	if err := desk.Move(ctx, res.ID, other.ID); err != nil { // what a drag does
		t.Error(err)
	}
}

// Who may not see stays does not see the chart, and odd questions get an
// ordinary answer.
func TestWhoSeesTheChart(t *testing.T) {
	client := newHotel(t)
	client.GetJSON(chart).AssertUnauthorized()
	as(t, client, "rooms@example.com").GetJSON(chart).AssertForbidden()
	as(t, client, "rooms@example.com").GetJSON("/admin/api/pages/chart").AssertForbidden()
	desk := as(t, client, "desk@example.com")
	desk.GetJSON("/admin/api/pages/chart").AssertOK().AssertSee("timeline-chart")
	for query, days := range map[string]int{"?from=soon&days=many": 21, "?days=100000": 62, "?days=-4": 7, "?from=0001-01-01": 21, "?from=9999-12-31": 21} {
		if d := chartOf(t, desk, query); d.Days != days {
			t.Errorf("%s shows %d days", query, d.Days)
		}
	}
	today := date.Today(client.Context())
	for _, far := range []string{"0001-01-01", "9999-12-31", today.AddYears(11).String()} {
		if d := chartOf(t, desk, "?from="+far); d.From != today.AddDays(-2) {
			t.Errorf("?from=%s starts the chart on %s", far, d.From)
		}
	}
	if d := chartOf(t, desk, "?from="+today.AddYears(1).String()); d.From != today.AddYears(1) {
		t.Errorf("a year ahead starts the chart on %s", d.From)
	}
}
