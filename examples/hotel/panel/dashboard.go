package panel

import (
	"fmt"
	"math"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"

	"hotel/models"
)

// Widgets are the morning's questions in one house: who comes, who leaves,
// how full it is and will be. Each asks for the house itself: the panel
// narrows its own lists, not the queries an app writes.
func Widgets() []widget.Widget {
	desk := admin.CanView("reservations")
	return append([]widget.Widget{
		widget.NewStat("Arriving today", arriving).VisibleTo(desk),
		widget.NewStat("Leaving today", leaving).VisibleTo(desk),
		widget.NewStat("Rooms taken tonight", tonight).VisibleTo(admin.CanView("rooms")),
		widget.NewStat("Rooms to do", toDo).DownIsGood().VisibleTo(admin.CanView("cleanings")),
		widget.NewStat("Open repairs", broken).DownIsGood().VisibleTo(admin.CanView("faults")),
		widget.NewStat("Room revenue this month", month).Currency(currency).VisibleTo(admin.CanView("seasons")),
		widget.NewStat("Review score", mark).VisibleTo(admin.CanView("reviews")),
		widget.NewStat("Reviews to read", unread).DownIsGood().VisibleTo(admin.CanView("reviews")),
		widget.NewStat("Questions to answer", unanswered).DownIsGood().VisibleTo(admin.CanView("inquiries")),
		widget.Bar("Rooms taken, next 21 nights", ahead).VisibleTo(admin.CanView("rooms")),
	}, Charts()...)
}

// mark is the average of the reviews written in the last 90 days, all of
// them, shown or not: the house's own measure.
func mark(r *web.Request) (widget.Stat, error) {
	recent := func() *db.Query {
		return db.Table("reviews").WhereEq("hotel_id", house(r)).WhereGe("created_at", date.Now(r).AddDate(0, 0, -90))
	}
	n, err := recent().Count(r)
	if err != nil || n == 0 {
		return widget.Stat{Hint: "no review in the last 90 days"}, err
	}
	sum, err := recent().Sum[int64](r, "rating")
	return widget.Stat{Value: math.Round(float64(sum)*10/float64(n)) / 10, Hint: fmt.Sprintf("of 5, from %d reviews in 90 days", n)}, err
}

func unread(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("reviews").WhereEq("hotel_id", house(r)).WhereEq("state", models.ReviewWaiting).Count(r)
	return widget.Stat{Value: float64(n), Hint: "before the site shows them"}, err
}

func unanswered(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("inquiries").WhereEq("hotel_id", house(r)).WhereEq("state", models.InquiryNew).Count(r)
	return widget.Stat{Value: float64(n), Hint: "sent from the house's page"}, err
}

func arriving(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("reservations").WhereEq("hotel_id", house(r)).WhereEq("arrival", date.Today(r)).
		WhereIn("status", []string{models.Confirmed, models.InHouse}).Count(r)
	return widget.Stat{Value: float64(n), Hint: "checked in or still to come"}, err
}

func leaving(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("reservations").WhereEq("hotel_id", house(r)).WhereEq("departure", date.Today(r)).
		WhereIn("status", []string{models.InHouse, models.Departed}).Count(r)
	return widget.Stat{Value: float64(n), Hint: "checked out or still here"}, err
}

func tonight(r *web.Request) (widget.Stat, error) {
	rooms, err := db.Table("rooms").WhereEq("hotel_id", house(r)).WhereEq("in_service", true).Count(r)
	if err != nil {
		return widget.Stat{}, err
	}
	n, err := db.Table("room_nights").WhereEq("hotel_id", house(r)).WhereEq("night", date.Today(r)).Count(r)
	return widget.Stat{Value: float64(n), Hint: fmt.Sprintf("of %d rooms", rooms)}, err
}

func toDo(r *web.Request) (widget.Stat, error) {
	left := func() *db.Query {
		return db.Table("cleanings").WhereEq("hotel_id", house(r)).WhereNe("state", models.CleaningDone)
	}
	n, err := left().Count(r)
	if err != nil {
		return widget.Stat{}, err
	}
	waiting, err := left().WhereEq("urgent", true).Count(r)
	return widget.Stat{Value: float64(n), Hint: fmt.Sprintf("a guest waits for %d of them", waiting)}, err
}

func broken(r *web.Request) (widget.Stat, error) {
	open := func() *db.Query {
		return db.Table("faults").WhereEq("hotel_id", house(r)).WhereEq("state", models.FaultOpen)
	}
	n, err := open().Count(r)
	if err != nil {
		return widget.Stat{}, err
	}
	closed, err := open().WhereEq("blocks", true).Count(r)
	hint := "none keeps a room closed"
	switch {
	case closed == 1:
		hint = "one keeps a room closed"
	case closed > 1:
		hint = fmt.Sprintf("%d keep a room closed", closed)
	}
	return widget.Stat{Value: float64(n), Hint: hint}, err
}

// thisMonth is the first night of the month and of the next one.
func thisMonth(r *web.Request) (first, next date.Date) {
	today := date.Today(r)
	first = date.Of(time.Date(today.Year, today.Month, 1, 0, 0, 0, 0, time.UTC))
	return first, first.AddMonths(1)
}

func month(r *web.Request) (widget.Stat, error) {
	first, next := thisMonth(r)
	total, err := db.Table("room_nights").WhereEq("hotel_id", house(r)).WhereGe("night", first).WhereLt("night", next).Sum[*int64](r, "price")
	if err != nil || total == nil {
		return widget.Stat{}, err
	}
	return widget.Stat{Value: float64(*total), Hint: first.Format("January") + ", all nights of the month"}, nil
}

func ahead(r *web.Request) (widget.Chart, error) {
	type row struct {
		Night date.Date `db:"night"`
		N     int64     `db:"n"`
	}
	const nights = 21
	today := date.Today(r)
	rows, err := db.Table("room_nights").WhereEq("hotel_id", house(r)).WhereGe("night", today).WhereLt("night", today.AddDays(nights)).
		Select("night").SelectRaw("count(*) as n").GroupBy("night").Get[row](r)
	if err != nil {
		return widget.Chart{}, err
	}
	sold := map[date.Date]int64{}
	for _, x := range rows {
		sold[x.Night] = x.N
	}
	c := widget.Chart{}
	for i := range nights {
		d := today.AddDays(i)
		c.Labels = append(c.Labels, d.Format("2 Jan"))
		c.Values = append(c.Values, float64(sold[d]))
	}
	return c, nil
}

// Group is the director's page: the houses side by side.
func Group() page.Page {
	return page.New("group", "All houses").Icon("layers").Group("The group").
		Description("Tonight and this month, house by house.").
		Can(func(r *web.Request) error {
			u := models.CurrentUser(r)
			return auth.Allow(u != nil && u.Role == models.Director)
		}).
		Blocks(
			page.Table("The houses", sideBySide).With(
				column.Text("name").Label("House"),
				column.Number("rooms").Label("Rooms"),
				column.Number("tonight").Label("Taken tonight"),
				column.Number("arriving").Label("Arriving today"),
				column.Number("month").Label("Full this month, %"),
				column.Money("revenue").Label("Room revenue this month").Currency(currency),
			),
			page.Widgets(
				widget.Line("Rooms full, last 12 months, by house (%)", fullYearByHouse),
				widget.Bar("Rooms full this month, by house (%)", fullByHouse).Half(),
				widget.Bar("Room revenue this month, by house", revenueByHouse).Currency(currency).Half(),
				widget.Bar("How guests booked, last 90 days, by house", bookedByHouse),
			),
		)
}

// tally is a house and a number of it.
type tally struct {
	HotelID int64 `db:"hotel_id"`
	N       int64 `db:"n"`
}

// perHouse is a count or a sum of each house.
func perHouse(r *web.Request, q *db.Query, what string) (map[int64]int64, error) {
	rows, err := q.Select("hotel_id").SelectRaw(what + " as n").GroupBy("hotel_id").Get[tally](r)
	out := map[int64]int64{}
	for _, t := range rows {
		out[t.HotelID] = t.N
	}
	return out, err
}

func sideBySide(r *web.Request) ([]map[string]any, error) {
	today := date.Today(r)
	first, next := thisMonth(r)
	inMonth := func() *db.Query {
		return db.Table("room_nights").WhereGe("night", first).WhereLt("night", next)
	}
	var figures [5]map[int64]int64
	for i, f := range []struct {
		q    *db.Query
		what string
	}{
		{db.Table("rooms").WhereEq("in_service", true), "count(*)"},
		{db.Table("room_nights").WhereEq("night", today), "count(*)"},
		{db.Table("reservations").WhereEq("arrival", today).WhereIn("status", []string{models.Confirmed, models.InHouse}), "count(*)"},
		{inMonth(), "count(*)"},
		{inMonth(), "cast(sum(price) as bigint)"},
	} {
		var err error
		if figures[i], err = perHouse(r, f.q, f.what); err != nil {
			return nil, err
		}
	}
	out := []map[string]any{}
	for _, h := range housesOf(r) {
		id := h.ID.(int64)
		full := int64(0)
		if nights := figures[0][id] * int64(first.DaysUntil(next)); nights > 0 {
			full = figures[3][id] * 100 / nights
		}
		out = append(out, map[string]any{"name": h.Name, "rooms": figures[0][id], "tonight": figures[1][id], "arriving": figures[2][id], "month": full, "revenue": figures[4][id]})
	}
	return out, nil
}

func revenueByHouse(r *web.Request) (widget.Chart, error) {
	rows, err := sideBySide(r)
	c := widget.Chart{}
	for _, row := range rows {
		c.Labels = append(c.Labels, row["name"].(string))
		c.Values = append(c.Values, float64(row["revenue"].(int64)))
	}
	return c, err
}

func fullByHouse(r *web.Request) (widget.Chart, error) {
	rows, err := sideBySide(r)
	c := widget.Chart{}
	for _, row := range rows {
		c.Labels = append(c.Labels, row["name"].(string))
		c.Values = append(c.Values, float64(row["month"].(int64)))
	}
	return c, err
}
