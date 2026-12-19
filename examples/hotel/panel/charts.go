package panel

import (
	"fmt"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/widget"

	"hotel/models"
)

// This file is the manager's figures: how full the house has been, what a
// night sold for, and how guests book. Nights are counted from room_nights,
// one row a room a night, so a figure is what was sold, not what was asked.

// months are the first days of the last twelve months, this one last.
func months(r *web.Request) []date.Date {
	today := date.Today(r)
	this := date.Of(time.Date(today.Year, today.Month, 1, 0, 0, 0, 0, time.UTC))
	out := make([]date.Date, 12)
	for i := range out {
		out[i] = this.AddMonths(i - 11)
	}
	return out
}

// monthSold is what one month sold: its nights and their price.
type monthSold struct {
	First        date.Date
	Nights, Paid int64 // rooms a night, cents
	Rooms        int64 // in service now: the house's size
}

// Full is the share of the month's room-nights sold, in percent.
func (m monthSold) Full() float64 {
	all := m.Rooms * int64(m.First.DaysUntil(m.First.AddMonths(1)))
	if all == 0 {
		return 0
	}
	return math.Round(float64(m.Nights)*1000/float64(all)) / 10
}

// Rate is the average price of a night sold, in cents.
func (m monthSold) Rate() float64 {
	if m.Nights == 0 {
		return 0
	}
	return math.Round(float64(m.Paid) / float64(m.Nights))
}

// soldByMonth adds up the house's last twelve months, this one with the
// nights already booked in it.
func soldByMonth(r *web.Request) ([]monthSold, error) { return soldIn(r, house(r)) }

func soldIn(r *web.Request, hotel int64) ([]monthSold, error) {
	firsts := months(r)
	rooms, err := db.Table("rooms").WhereEq("hotel_id", hotel).WhereEq("in_service", true).Count(r)
	if err != nil {
		return nil, err
	}
	type night struct {
		Night date.Date `db:"night"`
		N     int64     `db:"n"`
		Paid  int64     `db:"paid"`
	}
	rows, err := db.Table("room_nights").WhereEq("hotel_id", hotel).WhereGe("night", firsts[0]).WhereLt("night", firsts[11].AddMonths(1)).
		Select("night").SelectRaw("count(*) as n, cast(sum(price) as bigint) as paid").GroupBy("night").Get[night](r)
	if err != nil {
		return nil, err
	}
	out := make([]monthSold, len(firsts))
	at := map[[2]int]int{}
	for i, f := range firsts {
		out[i] = monthSold{First: f, Rooms: int64(rooms)}
		at[[2]int{f.Year, int(f.Month)}] = i
	}
	for _, n := range rows {
		if i, ok := at[[2]int{n.Night.Year, int(n.Night.Month)}]; ok {
			out[i].Nights += n.N
			out[i].Paid += n.Paid
		}
	}
	return out, nil
}

func monthLabel(d date.Date) string {
	if d.Month == time.January {
		return d.Format("Jan 2006")
	}
	return d.Format("Jan")
}

// Charts are the manager's: how the house has done over the year.
func Charts() []widget.Widget {
	money := runsHouse
	return []widget.Widget{
		widget.NewStat("Rooms full this month, %", fullNow).Description("Booked so far").VisibleTo(money),
		widget.NewStat("Average night this month", rateNow).Currency(currency).Description("After offer codes").VisibleTo(money),
		widget.Line("Rooms full, last 12 months (%)", fullByMonth).Half().VisibleTo(money),
		widget.Bar("Room revenue, last 12 months", paidByMonth).Currency(currency).Half().VisibleTo(money),
		widget.Bar("How guests booked, last 90 days", bookedBy).Half().VisibleTo(money),
		widget.Bar("How far ahead, last 90 days", bookedAhead).Half().VisibleTo(money),
	}
}

func fullNow(r *web.Request) (widget.Stat, error) {
	sold, err := soldByMonth(r)
	if err != nil {
		return widget.Stat{}, err
	}
	s := widget.Stat{Value: sold[11].Full(), Hint: "the line is the last 12 months"}
	for _, m := range sold {
		s.Trend = append(s.Trend, m.Full())
	}
	return s, nil
}

func rateNow(r *web.Request) (widget.Stat, error) {
	sold, err := soldByMonth(r)
	if err != nil {
		return widget.Stat{}, err
	}
	s := widget.Stat{Value: sold[11].Rate(), Hint: fmt.Sprintf("%d nights sold in %s", sold[11].Nights, sold[11].First.Format("January"))}
	for _, m := range sold {
		s.Trend = append(s.Trend, m.Rate())
	}
	return s, nil
}

func fullByMonth(r *web.Request) (widget.Chart, error) {
	sold, err := soldByMonth(r)
	c := widget.Chart{}
	for _, m := range sold {
		c.Labels = append(c.Labels, monthLabel(m.First))
		c.Values = append(c.Values, m.Full())
	}
	return c, err
}

func paidByMonth(r *web.Request) (widget.Chart, error) {
	sold, err := soldByMonth(r)
	c := widget.Chart{}
	for _, m := range sold {
		c.Labels = append(c.Labels, monthLabel(m.First))
		c.Values = append(c.Values, float64(m.Paid))
	}
	return c, err
}

// lately are the house's stays booked in the last 90 days, cancelled ones
// too: they were booked all the same.
func lately(r *web.Request) *db.Query {
	return db.Table("reservations").WhereEq("hotel_id", house(r)).WhereGe("created_at", date.Now(r).AddDate(0, 0, -90))
}

func bookedBy(r *web.Request) (widget.Chart, error) {
	type row struct {
		Source string `db:"source"`
		N      int64  `db:"n"`
	}
	rows, err := lately(r).Select("source").SelectRaw("count(*) as n").GroupBy("source").Get[row](r)
	n := map[string]int64{}
	for _, x := range rows {
		n[x.Source] = x.N
	}
	c := widget.Chart{}
	for _, s := range []struct{ key, label string }{{models.FromSite, "The site"}, {models.FromPhone, "Phone"}, {models.FromDesk, "At the desk"}} {
		c.Labels = append(c.Labels, s.label)
		c.Values = append(c.Values, float64(n[s.key]))
	}
	return c, err
}

// aheadBands are how long before arriving guests book, in days.
var aheadBands = []struct {
	label string
	upTo  int // the last day of the band; -1 for no end
}{{"Same day", 0}, {"1–7 days", 7}, {"8–30", 30}, {"31–90", 90}, {"More", -1}}

func bookedAhead(r *web.Request) (widget.Chart, error) {
	type row struct {
		Arrival   date.Date `db:"arrival"`
		CreatedAt time.Time `db:"created_at"`
	}
	rows, err := lately(r).Select("arrival", "created_at").Get[row](r)
	if err != nil {
		return widget.Chart{}, err
	}
	counts := make([]float64, len(aheadBands))
	for _, x := range rows {
		days := date.Of(x.CreatedAt.In(date.Now(r).Location())).DaysUntil(x.Arrival)
		for i, b := range aheadBands {
			if b.upTo < 0 || days <= b.upTo {
				counts[i]++
				break
			}
		}
	}
	c := widget.Chart{Values: counts}
	for _, b := range aheadBands {
		c.Labels = append(c.Labels, b.label)
	}
	return c, nil
}

// fullYearByHouse draws each house's last twelve months, one line a house,
// in the houses' order so that each keeps its colour.
func fullYearByHouse(r *web.Request) (widget.Chart, error) {
	c := widget.Chart{}
	for _, h := range housesOf(r) {
		sold, err := soldIn(r, h.ID.(int64))
		if err != nil {
			return c, err
		}
		s := widget.Series{Name: h.Name}
		for _, m := range sold {
			s.Values = append(s.Values, m.Full())
		}
		c.Series = append(c.Series, s)
		if c.Labels == nil {
			for _, m := range sold {
				c.Labels = append(c.Labels, monthLabel(m.First))
			}
		}
	}
	return c, nil
}

// bookedByHouse is how each house's guests booked in the last 90 days: a
// column for each way, side by side, a group for each house.
func bookedByHouse(r *web.Request) (widget.Chart, error) {
	type row struct {
		HotelID int64  `db:"hotel_id"`
		Source  string `db:"source"`
		N       int64  `db:"n"`
	}
	rows, err := db.Table("reservations").WhereGe("created_at", date.Now(r).AddDate(0, 0, -90)).
		Select("hotel_id", "source").SelectRaw("count(*) as n").GroupBy("hotel_id", "source").Get[row](r)
	if err != nil {
		return widget.Chart{}, err
	}
	n := map[[2]any]int64{}
	for _, x := range rows {
		n[[2]any{x.HotelID, x.Source}] = x.N
	}
	ways := []struct{ key, label string }{{models.FromSite, "The site"}, {models.FromPhone, "Phone"}, {models.FromDesk, "At the desk"}}
	c := widget.Chart{Series: make([]widget.Series, len(ways))}
	for j, w := range ways {
		c.Series[j].Name = w.label
	}
	for _, h := range housesOf(r) {
		c.Labels = append(c.Labels, h.Name)
		for j, w := range ways {
			c.Series[j].Values = append(c.Series[j].Values, float64(n[[2]any{h.ID.(int64), w.key}]))
		}
	}
	return c, nil
}
