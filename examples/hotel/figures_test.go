package main

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

type shown struct {
	Label string `json:"label"`
	Data  struct {
		Value  float64   `json:"value"`
		Labels []string  `json:"labels"`
		Values []float64 `json:"values"`
		Series []struct {
			Name   string    `json:"name"`
			Values []float64 `json:"values"`
		} `json:"series"`
	} `json:"data"`
	Failed bool `json:"failed"`
}

// dashboard is the widgets the user sees, by label.
func dashboard(t *testing.T, who *laraveltest.Client, path string) map[string]shown {
	t.Helper()
	var got struct {
		Widgets []shown `json:"widgets"`
	}
	if err := json.Unmarshal([]byte(who.GetJSON(path).AssertOK().Body), &got); err != nil {
		t.Fatal(err)
	}
	out := map[string]shown{}
	for _, w := range got.Widgets {
		if w.Failed {
			t.Errorf("%s failed", w.Label)
		}
		out[w.Label] = w
	}
	return out
}

func sum(values []float64) float64 {
	total := 0.0
	for _, v := range values {
		total += v
	}
	return total
}

// The manager's figures are the house's own, worked out here again in the
// plainest way.
func TestTheManagersFigures(t *testing.T) {
	client := newHotel(t)
	ctx := client.Context()
	house := houseCalled(t, client, "pilot-station")
	// A stay booked long ago is no part of the last 90 days.
	if _, err := db.Table("reservations").WhereEq("id", someID(t, client, "reservations", house.ID)).Update(ctx, db.Values{"created_at": time.Now().AddDate(0, 0, -100)}); err != nil {
		t.Fatal(err)
	}
	got := dashboard(t, as(t, client, "manager@example.com"), "/admin/api/widgets")

	today := date.Today(ctx)
	this := date.Of(time.Date(today.Year, today.Month, 1, 0, 0, 0, 0, time.UTC))
	first := this.AddMonths(-11)
	nights := func(from, to date.Date) *db.Query {
		return db.Table("room_nights").WhereEq("hotel_id", house.ID).WhereGe("night", from).WhereLt("night", to)
	}
	paid, err := nights(first, this.AddMonths(1)).Sum[int64](ctx, "price")
	if err != nil {
		t.Fatal(err)
	}
	byMonth := got["Room revenue, last 12 months"].Data
	if len(byMonth.Values) != 12 || int64(sum(byMonth.Values)) != paid {
		t.Errorf("nights sold by month: %v, want 12 months adding up to %d", byMonth.Values, paid)
	}

	rooms, err := db.Table("rooms").WhereEq("hotel_id", house.ID).WhereEq("in_service", true).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sold, err := nights(this, this.AddMonths(1)).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	full := float64(sold) * 100 / float64(rooms*this.DaysUntil(this.AddMonths(1)))
	if v := got["Rooms full this month, %"].Data.Value; math.Abs(v-full) > 0.05 {
		t.Errorf("rooms full this month: %v, want %.2f", v, full)
	}
	if line := got["Rooms full, last 12 months (%)"].Data.Values; len(line) != 12 || math.Abs(line[11]-full) > 0.05 {
		t.Errorf("the year's line ends at %v, want %.2f", line, full)
	}
	thisPaid, err := nights(this, this.AddMonths(1)).Sum[int64](ctx, "price")
	if err != nil {
		t.Fatal(err)
	}
	if v := got["Average night this month"].Data.Value; sold == 0 || math.Abs(v-float64(thisPaid)/float64(sold)) > 0.5 {
		t.Errorf("average night: %v, want %d / %d", v, thisPaid, sold)
	}

	booked, err := db.Table("reservations").WhereEq("hotel_id", house.ID).WhereGe("created_at", time.Now().AddDate(0, 0, -90)).Count(ctx)
	if err != nil || booked == 0 {
		t.Fatalf("%d stays booked in 90 days (%v)", booked, err)
	}
	for _, label := range []string{"How guests booked, last 90 days", "How far ahead, last 90 days"} {
		if n := sum(got[label].Data.Values); int(n) != booked {
			t.Errorf("%s adds up to %v, want %d", label, n, booked)
		}
	}

	// The desk and housekeeping see none of the money.
	for _, email := range []string{"desk@example.com", "rooms@example.com"} {
		mine := dashboard(t, as(t, client, email), "/admin/api/widgets")
		for _, label := range []string{"Room revenue, last 12 months", "Average night this month", "Rooms full, last 12 months (%)", "How guests booked, last 90 days"} {
			if _, ok := mine[label]; ok {
				t.Errorf("%s sees %q", email, label)
			}
		}
	}
	// Another house's manager sees that house.
	press := houseCalled(t, client, "night-press")
	theirs, err := db.Table("room_nights").WhereEq("hotel_id", press.ID).WhereGe("night", first).WhereLt("night", this.AddMonths(1)).Sum[int64](ctx, "price")
	if err != nil {
		t.Fatal(err)
	}
	if v := sum(dashboard(t, as(t, client, "press@example.com"), "/admin/api/widgets")["Room revenue, last 12 months"].Data.Values); int64(v) != theirs {
		t.Errorf("the Night Press's year: %v, want %d", v, theirs)
	}
}

// The director's page puts the houses side by side.
func TestTheGroupsFigures(t *testing.T) {
	client := newHotel(t)
	ctx := client.Context()
	var page struct {
		Blocks []struct {
			Widgets []shown `json:"widgets"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(as(t, client, "director@example.com").GetJSON("/admin/api/pages/group").AssertOK().Body), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Blocks) != 2 || len(page.Blocks[1].Widgets) != 4 {
		t.Fatalf("the page's blocks: %+v", page.Blocks)
	}
	year, full, paid := page.Blocks[1].Widgets[0].Data, page.Blocks[1].Widgets[1].Data, page.Blocks[1].Widgets[2].Data
	booked := page.Blocks[1].Widgets[3].Data
	total, err := db.Table("reservations").WhereGe("created_at", time.Now().AddDate(0, 0, -90)).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n := sum(booked.Series[0].Values) + sum(booked.Series[1].Values) + sum(booked.Series[2].Values); len(booked.Series) != 3 || len(booked.Labels) != 4 || int(n) != total {
		t.Errorf("how guests booked: %d series over %v, %v in all, want %d", len(booked.Series), booked.Labels, n, total)
	}
	if len(year.Series) != 4 || len(year.Labels) != 12 {
		t.Fatalf("the year by house: %d series over %d months", len(year.Series), len(year.Labels))
	}
	today := date.Today(ctx)
	this := date.Of(time.Date(today.Year, today.Month, 1, 0, 0, 0, 0, time.UTC))
	days := int64(this.DaysUntil(this.AddMonths(1)))
	for i, slug := range []string{"pilot-station", "night-press", "weather-house", "candle-barn"} {
		h := houseCalled(t, client, slug)
		month := db.Table("room_nights").WhereEq("hotel_id", h.ID).WhereGe("night", this).WhereLt("night", this.AddMonths(1))
		sold, err := month.Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		money, err := db.Table("room_nights").WhereEq("hotel_id", h.ID).WhereGe("night", this).WhereLt("night", this.AddMonths(1)).Sum[int64](ctx, "price")
		if err != nil {
			t.Fatal(err)
		}
		rooms, err := db.Table("rooms").WhereEq("hotel_id", h.ID).WhereEq("in_service", true).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if line := year.Series[i]; line.Name != h.Name || len(line.Values) != 12 || math.Abs(line.Values[11]-float64(sold)*100/float64(int64(rooms)*days)) > 0.05 {
			t.Errorf("%s's line: %s ending at %v", slug, line.Name, line.Values)
		}
		if full.Labels[i] != h.Name || int64(full.Values[i]) != int64(sold)*100/(int64(rooms)*days) || int64(paid.Values[i]) != money {
			t.Errorf("%s: shown %s %v%% %v, want %d%% and %d", slug, full.Labels[i], full.Values[i], paid.Values[i], int64(sold)*100/(int64(rooms)*days), money)
		}
	}
}
