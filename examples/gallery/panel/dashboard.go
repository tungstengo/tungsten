package panel

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/widget"

	"gallery/models"
)

// Widgets are the dashboard: what is on the lot, what it is worth, what
// sold, and the questions waiting for an answer.
func Widgets() []widget.Widget {
	return []widget.Widget{
		widget.NewStat("Cars for sale", forSale).CacheFor(time.Minute),
		widget.NewStat("Stock value", stockValue).Currency(currency).CacheFor(time.Minute),
		widget.NewStat("Sold, 30 days", sold30).CacheFor(time.Minute),
		widget.NewStat("Questions to answer", newQuestions).DownIsGood().CacheFor(time.Minute),
		widget.PerDay("Questions per day", "inquiries", "created_at", 30).Half().CacheFor(time.Minute),
		widget.Bar("Cars for sale by make", byMake).Half().CacheFor(time.Minute),
	}
}

func onLot() *db.Query { return db.Table("cars").WhereEq("status", models.Available) }

func forSale(r *web.Request) (widget.Stat, error) {
	n, err := onLot().Count(r)
	return widget.Stat{Value: float64(n), Hint: "available, on the site or not"}, err
}

func stockValue(r *web.Request) (widget.Stat, error) {
	total, err := onLot().Sum[*int64](r, "price")
	if err != nil || total == nil {
		return widget.Stat{}, err
	}
	return widget.Stat{Value: float64(*total), Hint: "asking prices of the cars for sale"}, nil
}

func sold30(r *web.Request) (widget.Stat, error) {
	now := time.Now()
	n, err := db.Table("cars").WhereEq("status", models.Sold).WhereGe("sold_at", now.AddDate(0, 0, -30)).Count(r)
	if err != nil {
		return widget.Stat{}, err
	}
	before, err := db.Table("cars").WhereEq("status", models.Sold).
		WhereGe("sold_at", now.AddDate(0, 0, -60)).WhereLt("sold_at", now.AddDate(0, 0, -30)).Count(r)
	if err != nil {
		return widget.Stat{}, err
	}
	stat := widget.Stat{Value: float64(n), Hint: "vs the 30 days before"}
	if before > 0 {
		d := float64(n-before) * 100 / float64(before)
		stat.Delta = &d
	}
	return stat, nil
}

func newQuestions(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("inquiries").WhereEq("status", models.InquiryNew).Count(r)
	return widget.Stat{Value: float64(n), Hint: "sent from the site, not answered yet"}, err
}

func byMake(r *web.Request) (widget.Chart, error) {
	type row struct {
		Label string `db:"label"`
		N     int64  `db:"n"`
	}
	rows, err := onLot().Join("makes", "makes.id", "=", "cars.make_id").
		Select("makes.name as label").SelectRaw("count(*) as n").
		GroupBy("makes.name").OrderByRaw("count(*) desc").Get[row](r)
	if err != nil {
		return widget.Chart{}, err
	}
	c := widget.Chart{}
	for _, x := range rows {
		c.Labels = append(c.Labels, x.Label)
		c.Values = append(c.Values, float64(x.N))
	}
	return c, nil
}
