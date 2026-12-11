package panel

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"

	"shop/models"
)

// Widgets are the dashboard: today's and the month's takings, what waits
// for staff, and the trend. Amounts are cents, shown in euros through
// Currency. Each is kept for a minute: the day's numbers need not be to
// the second.
func Widgets() []widget.Widget {
	return []widget.Widget{
		widget.NewStat("Revenue today", revenueToday).Currency(currency).CacheFor(time.Minute),
		widget.NewStat("Revenue, 30 days", revenue30).Currency(currency).Description("vs the 30 days before").CacheFor(time.Minute),
		widget.NewStat("Orders to ship", ordersToShip).DownIsGood().CacheFor(time.Minute),
		widget.NewStat("Low stock", lowStockCount).DownIsGood().CacheFor(time.Minute),
		widget.Line("Revenue per day", revenuePerDay).Currency(currency).Description("Last 30 days").CacheFor(time.Minute),
		widget.PerDay("Orders per day", "orders", "placed_at", 30).Half().CacheFor(time.Minute),
		widget.Bar("Revenue by category, 30 days", revenueByCategory).Currency(currency).Half().CacheFor(time.Minute),
	}
}

func sold() *db.Query { return db.Table("orders").WhereIn("status", models.Revenue) }

func sumSince(ctx context.Context, from, to time.Time) (int64, error) {
	total, err := sold().WhereGe("placed_at", from).WhereLt("placed_at", to).Sum[*int64](ctx, "total")
	if err != nil || total == nil {
		return 0, err
	}
	return *total, nil
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func revenueToday(r *web.Request) (widget.Stat, error) {
	today := midnight(time.Now())
	now, err := sumSince(r, today, today.AddDate(0, 0, 1))
	if err != nil {
		return widget.Stat{}, err
	}
	// Against yesterday up to the same hour, so the morning is not "down".
	before, err := sumSince(r, today.AddDate(0, 0, -1), time.Now().AddDate(0, 0, -1))
	if err != nil {
		return widget.Stat{}, err
	}
	return widget.Stat{Value: float64(now), Delta: change(now, before), Hint: "vs yesterday at this time"}, nil
}

func revenue30(r *web.Request) (widget.Stat, error) {
	days, err := dailyRevenue(r, 60)
	if err != nil {
		return widget.Stat{}, err
	}
	var now, before int64
	for i, v := range days.Values {
		if i >= 30 {
			now += int64(v)
		} else {
			before += int64(v)
		}
	}
	return widget.Stat{Value: float64(now), Delta: change(now, before), Trend: days.Values[30:]}, nil
}

func change(now, before int64) *float64 {
	if before == 0 {
		return nil
	}
	d := float64(now-before) * 100 / float64(before)
	return &d
}

func ordersToShip(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("orders").WhereEq("status", models.OrderPaid).Count(r)
	return widget.Stat{Value: float64(n), Hint: "paid, waiting to go out"}, err
}

func lowStockCount(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("products").WhereNull("deleted_at").WhereEq("status", models.ProductActive).WhereLt("stock", lowStock).Count(r)
	return widget.Stat{Value: float64(n), Hint: fmt.Sprintf("on sale with fewer than %d left", lowStock)}, err
}

func revenuePerDay(r *web.Request) (widget.Chart, error) { return dailyRevenue(r, 30) }

// dailyRevenue sums each of the last days in Go: a few thousand orders
// at most, and the same on every database, unlike SQL date functions.
func dailyRevenue(ctx context.Context, days int) (widget.Chart, error) {
	from := midnight(time.Now()).AddDate(0, 0, 1-days)
	type row struct {
		PlacedAt time.Time `db:"placed_at"`
		Total    int64     `db:"total"`
	}
	rows, err := sold().Select("placed_at", "total").WhereGe("placed_at", from).Get[row](ctx)
	if err != nil {
		return widget.Chart{}, err
	}
	c := widget.Chart{Labels: make([]string, days), Values: make([]float64, days)}
	for i := range days {
		c.Labels[i] = from.AddDate(0, 0, i).Format("2006-01-02")
	}
	for _, o := range rows {
		if i := int(midnight(o.PlacedAt.In(from.Location())).Sub(from).Hours() / 24); i >= 0 && i < days {
			c.Values[i] += float64(o.Total)
		}
	}
	return c, nil
}

type groupSum struct {
	Label string `db:"label"`
	Sum   int64  `db:"sum"`
	Qty   int64  `db:"qty"`
}

// lineSales is every line sold in the last days, joined to its product.
func lineSales(days int) *db.Query {
	return db.Table("order_items").
		Join("orders", "orders.id", "=", "order_items.order_id").
		Join("products", "products.id", "=", "order_items.product_id").
		WhereIn("orders.status", models.Revenue).
		WhereGe("orders.placed_at", midnight(time.Now()).AddDate(0, 0, -days))
}

func revenueByCategory(r *web.Request) (widget.Chart, error) {
	rows, err := lineSales(30).Join("categories", "categories.id", "=", "products.category_id").
		Select("categories.name as label").SelectRaw("sum(order_items.quantity * order_items.unit_price) as sum, sum(order_items.quantity) as qty").
		GroupBy("categories.name").Get[groupSum](r)
	if err != nil {
		return widget.Chart{}, err
	}
	slices.SortFunc(rows, func(a, b groupSum) int { return cmp.Compare(b.Sum, a.Sum) })
	c := widget.Chart{}
	for _, row := range rows {
		c.Labels = append(c.Labels, row.Label)
		c.Values = append(c.Values, float64(row.Sum))
	}
	return c, nil
}

// SalesReport is a page of its own: the month's figures and what sells.
func SalesReport() page.Page {
	return page.New("sales", "Sales report").Icon("chart").Group("Sales").
		Description("The last 30 days, from paid, shipped and delivered orders.").
		Can(func(r *web.Request) error { return nil }).
		Blocks(
			page.Widgets(
				widget.NewStat("Revenue, 30 days", revenue30).Currency(currency),
				widget.NewStat("Average order", averageOrder).Currency(currency),
				widget.NewStat("Orders, 30 days", orderCount),
			),
			page.Table("Best sellers", bestSellers).With(
				column.Text("product").Label("Product"),
				column.Number("qty").Label("Sold"),
				column.Money("revenue").Label("Revenue").Currency(currency),
			).Half(),
			page.Table("Revenue by city", revenueByCity).With(
				column.Text("city").Label("City"),
				column.Number("orders").Label("Orders"),
				column.Money("revenue").Label("Revenue").Currency(currency),
			).Half(),
		)
}

func last30() *db.Query {
	return sold().WhereGe("placed_at", midnight(time.Now()).AddDate(0, 0, -30))
}

func averageOrder(r *web.Request) (widget.Stat, error) {
	avg, err := last30().Avg[*float64](r, "total")
	if err != nil || avg == nil {
		return widget.Stat{}, err
	}
	return widget.Stat{Value: float64(int64(*avg))}, nil
}

func orderCount(r *web.Request) (widget.Stat, error) {
	n, err := last30().Count(r)
	return widget.Stat{Value: float64(n)}, err
}

func bestSellers(r *web.Request) ([]map[string]any, error) {
	rows, err := lineSales(30).
		Select("products.name as label").SelectRaw("sum(order_items.quantity * order_items.unit_price) as sum, sum(order_items.quantity) as qty").
		GroupBy("products.name").Get[groupSum](r)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b groupSum) int { return cmp.Or(cmp.Compare(b.Qty, a.Qty), cmp.Compare(b.Sum, a.Sum)) })
	out := []map[string]any{}
	for _, row := range rows[:min(10, len(rows))] {
		out = append(out, map[string]any{"product": admin.Translation(row.Label, "en"), "qty": row.Qty, "revenue": row.Sum})
	}
	return out, nil
}

func revenueByCity(r *web.Request) ([]map[string]any, error) {
	type cityRow struct {
		City    string `db:"city"`
		Orders  int64  `db:"orders"`
		Revenue int64  `db:"revenue"`
	}
	rows, err := last30().Join("customers", "customers.id", "=", "orders.customer_id").
		Select("customers.city as city").SelectRaw("count(*) as orders, sum(orders.total) as revenue").
		GroupBy("customers.city").Get[cityRow](r)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b cityRow) int { return cmp.Compare(b.Revenue, a.Revenue) })
	out := []map[string]any{}
	for _, row := range rows {
		out = append(out, map[string]any{"city": row.City, "orders": row.Orders, "revenue": row.Revenue})
	}
	return out, nil
}
