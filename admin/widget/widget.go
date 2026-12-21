// Package widget describes the numbers and charts on the panel's dashboard.
//
//	c.Widgets = []widget.Widget{
//		widget.Count("Companies", "companies"),
//		widget.CountPerDay("New companies", "companies", "created_at", 30),
//		widget.Bar("Companies by city", companiesByCity).Half(),
//	}
//
// A widget's function runs on every dashboard load, with the request, so
// it can scope what it counts to the signed-in user.
package widget

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
	"github.com/tungstengo/tungsten/admin/internal/scope"
)

// Stat is a headline number. Delta is the change against the previous
// period in percent (nil hides it); Trend is a short series drawn as a
// sparkline, oldest first.
type Stat struct {
	Value float64   `json:"value"`
	Delta *float64  `json:"delta,omitempty"`
	Hint  string    `json:"hint,omitempty"`
	Trend []float64 `json:"trend,omitempty"`
}

// Chart is a value per label, in the order drawn. Values is one series;
// Series draws several instead, side by side as bars or as lines, each in
// its own colour with its name in a legend: this year and last, or one
// house beside another. A chart has one of the two.
type Chart struct {
	Labels []string  `json:"labels"`
	Values []float64 `json:"values"`
	Series []Series  `json:"series,omitempty"`
}

// Series is one named run of values, a value for each of the chart's
// labels. Its colour follows its place in Chart.Series: keep the same
// order from one chart to the next and a series keeps its colour.
type Series struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}

// MaxSeries is how many series a chart draws. Its colours stay apart for
// colour-blind readers up to that many; past it, fold the rest into one
// ("Other") or draw a chart for each.
const MaxSeries = 6

// check tells what is wrong with the chart, or nil.
func (c Chart) check() error {
	if len(c.Series) == 0 {
		return nil
	}
	if len(c.Values) > 0 {
		return errors.New("widget: a chart has Values or Series, not both")
	}
	if len(c.Series) > MaxSeries {
		return fmt.Errorf("widget: %d series, more than the %d a chart draws", len(c.Series), MaxSeries)
	}
	for _, s := range c.Series {
		if s.Name == "" {
			return errors.New("widget: a series has no name")
		}
		if len(s.Values) != len(c.Labels) {
			return fmt.Errorf("widget: series %q has %d values for %d labels", s.Name, len(s.Values), len(c.Labels))
		}
	}
	return nil
}

// Widget is one dashboard tile. Build it with Count, CountPerDay,
// TableCount, TableCountPerDay, NewStat, Line, Bar or Custom.
type Widget struct {
	spec   Spec
	stat   func(*web.Request) (Stat, error)
	chart  func(*web.Request) (Chart, error)
	custom func(*web.Request) (any, error)
}

// Spec is the widget as the frontend receives it, before its data.
type Spec struct {
	Type string `json:"type"` // stat, line, bar or custom
	// Resource is the slug of the resource a Count or CountPerDay widget
	// counts; the panel shows it only to users who may see that resource.
	Resource string `json:"resource,omitempty"`
	// Column is the timestamp column of that resource's model the widget
	// reads: created_at for Count, the one CountPerDay names. The panel
	// checks it at startup.
	Column string `json:"-"`
	// Component is a custom widget's React component.
	Component   string `json:"component,omitempty"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Half makes a chart take half the row on wide screens.
	Half bool `json:"half,omitempty"`
	// DownIsGood colours a falling Stat green, e.g. for open complaints.
	DownIsGood bool `json:"down_is_good,omitempty"`
	// Currency shows the widget's values as amounts of it; the values are
	// minor units (cents), as a Money field stores them.
	Currency string `json:"currency,omitempty"`
	// Visible, when set, decides per request whether the user sees the
	// widget at all; the browser never needs it.
	Visible func(r *web.Request) bool `json:"-"`
	// Cache keeps the widget's data this long (CacheFor); zero computes it
	// on every load.
	Cache time.Duration `json:"-"`
}

// NewStat is a headline number computed by fn.
func NewStat(label string, fn func(*web.Request) (Stat, error)) Widget {
	return Widget{spec: Spec{Type: "stat", Label: label}, stat: fn}
}

// Line is a line chart, for a value over time.
func Line(label string, fn func(*web.Request) (Chart, error)) Widget {
	return Widget{spec: Spec{Type: "line", Label: label}, chart: fn}
}

// Bar is a column chart, for comparing a few categories.
func Bar(label string, fn func(*web.Request) (Chart, error)) Widget {
	return Widget{spec: Spec{Type: "bar", Label: label}, chart: fn}
}

// Custom is a widget drawn by the app's own React component, registered
// with window.Admin.register("widget", component, fn) in one of
// Config.Scripts; the component gets fn's result as its data prop.
// Anything fn returns is sent to the browser, so return only what the
// widget shows.
func Custom(label, component string, fn func(*web.Request) (any, error)) Widget {
	return Widget{spec: Spec{Type: "custom", Label: label, Component: component}, custom: fn}
}

// Description adds a line under the label, e.g. "Last 30 days".
func (w Widget) Description(text string) Widget { w.spec.Description = text; return w }

// Half lets a chart share its row with another half-width chart.
func (w Widget) Half() Widget { w.spec.Half = true; return w }

// VisibleTo shows the widget only to users for whom allow returns true,
// e.g. a count of users only to admins. A widget's numbers are not checked
// against any resource's Can, so hide the ones not every user may know.
func (w Widget) VisibleTo(allow func(r *web.Request) bool) Widget { w.spec.Visible = allow; return w }

// Currency shows a Stat's value, or a chart's values, as amounts of the
// ISO 4217 currency: give them in minor units (cents), as a Money field
// stores them, and the dashboard writes "€1,234.56".
func (w Widget) Currency(code string) Widget { w.spec.Currency = strings.ToUpper(code); return w }

// CacheFor keeps the widget's numbers for d, per user and tenant, instead
// of computing them on every dashboard load: for counts over large tables
// that need not be to the second. A write through the panel does not clear
// it; pick d with that in mind.
func (w Widget) CacheFor(d time.Duration) Widget { w.spec.Cache = d; return w }

// DownIsGood marks a Stat whose value should fall.
func (w Widget) DownIsGood() Widget { w.spec.DownIsGood = true; return w }

// Spec returns the widget's description.
func (w Widget) Spec() Spec { return w.spec }

// Data runs the widget's function.
func (w Widget) Data(r *web.Request) (any, error) {
	if w.stat != nil {
		return w.stat(r)
	}
	if w.chart != nil {
		c, err := w.chart(r)
		if err == nil {
			err = c.check()
		}
		return c, err
	}
	if w.custom != nil {
		return w.custom(r)
	}
	return nil, fmt.Errorf("widget %q has no data function", w.spec.Label)
}

// Count counts the records of a resource, by its slug, that the user may
// see: the rows its list shows, with its Query, tenant and Can applied, so
// a user sees the count of their own records only where the list shows
// only those. Users who may not view the resource do not get the widget.
// Its delta and trend are those of TableCount, from created_at.
//
//	widget.Count("Companies", "companies")
func Count(label, resource string) Widget {
	w := NewStat(label, func(r *web.Request) (Stat, error) {
		from, args, err := scopedFrom(r, resource)
		if err != nil {
			return Stat{}, err
		}
		total, err := db.SelectOne[struct{ N int64 }](r, "SELECT count(*) AS "+lg.Quote(r, "n")+from, args...)
		if err != nil {
			return Stat{}, err
		}
		now := date.Now(r)
		times, err := scopedTimes(r, from, args, "created_at", now.AddDate(0, 0, -84))
		if err != nil {
			return Stat{}, err
		}
		return countStat(now, total.N, times), nil
	})
	w.spec.Resource, w.spec.Column = resource, "created_at"
	return w
}

// CountPerDay charts how many records of a resource the user may see got
// their column (a timestamp) on each of the last days days, today
// included; as Count, only for users who may view the resource.
func CountPerDay(label, resource, column string, days int) Widget {
	w := Line(label, func(r *web.Request) (Chart, error) {
		from, args, err := scopedFrom(r, resource)
		if err != nil {
			return Chart{}, err
		}
		today := startOfDay(date.Now(r))
		first := today.AddDate(0, 0, -(days - 1))
		times, err := scopedTimes(r, from, args, column, first)
		if err != nil {
			return Chart{}, err
		}
		return perDay(today, first, days, times), nil
	})
	w.spec.Resource, w.spec.Column = resource, column
	return w
}

// scopedFrom is " FROM (the user's rows) src" for a resource.
func scopedFrom(r *web.Request, resource string) (string, []any, error) {
	rows, err := scope.Of(r)
	if err != nil {
		return "", nil, err
	}
	sub, args, err := rows(r, resource)
	if err != nil {
		return "", nil, err
	}
	return " FROM (" + sub + ") " + lg.Quote(r, "src"), args, nil
}

// scopedTimes are the column's times since since, of the rows from selects.
// The time goes into the SQL as text the panel wrote, as the bindings are
// already numbered for the subquery.
func scopedTimes(r *web.Request, from string, args []any, column string, since time.Time) ([]time.Time, error) {
	col := lg.Quote(r, "src."+column)
	rows, err := db.Select[struct{ T time.Time }](r, "SELECT "+col+" AS "+lg.Quote(r, "t")+from+
		" WHERE "+col+" >= '"+since.UTC().Format("2006-01-02 15:04:05")+"'", args...)
	if err != nil {
		return nil, err
	}
	out := make([]time.Time, len(rows))
	for i, row := range rows {
		out[i] = row.T
	}
	return out, nil
}

// TableCount counts every row of a table in the current tenant, trashed
// ones included. It reads the table itself, not a resource: rows a
// resource's Query or Can hides from a user count too, so give it
// VisibleTo, or use Count. Its delta compares rows created in the last 30
// days with the 30 before, and its trend is the last 12 weeks' new rows;
// both read the created_at column.
func TableCount(label, table string) Widget {
	return NewStat(label, func(r *web.Request) (Stat, error) {
		q, err := lg.InTenant(r, db.Table(table), table)
		if err != nil {
			return Stat{}, err
		}
		total, err := q.Count(r)
		if err != nil {
			return Stat{}, err
		}
		now := date.Now(r)
		times, err := createdSince(r, table, "created_at", now.AddDate(0, 0, -84))
		if err != nil {
			return Stat{}, err
		}
		return countStat(now, int64(total), times), nil
	})
}

// countStat is a count with its delta (the last 30 days' new rows against
// the 30 before) and trend (the last 12 weeks' new rows), from the creation
// times of the last 12 weeks.
func countStat(now time.Time, total int64, times []time.Time) Stat {
	trend := make([]float64, 12)
	var last30, prev30 float64
	for _, t := range times {
		age := now.Sub(t)
		if week := 11 - int(age/(7*24*time.Hour)); week >= 0 && week < 12 {
			trend[week]++
		}
		switch {
		case age < 30*24*time.Hour:
			last30++
		case age < 60*24*time.Hour:
			prev30++
		}
	}
	s := Stat{Value: float64(total), Trend: trend}
	if prev30 > 0 {
		d := (last30 - prev30) / prev30 * 100
		s.Delta = &d
	}
	return s
}

// TableCountPerDay charts how many rows of table, in the current tenant,
// got their column (a timestamp) on each of the last days days, today
// included. Like TableCount it reads the table, not a resource: give it
// VisibleTo, or use CountPerDay.
func TableCountPerDay(label, table, column string, days int) Widget {
	return Line(label, func(r *web.Request) (Chart, error) {
		today := startOfDay(date.Now(r))
		first := today.AddDate(0, 0, -(days - 1))
		times, err := createdSince(r, table, column, first)
		if err != nil {
			return Chart{}, err
		}
		return perDay(today, first, days, times), nil
	})
}

func perDay(today, first time.Time, days int, times []time.Time) Chart {
	c := Chart{Labels: make([]string, days), Values: make([]float64, days)}
	for i := range days {
		c.Labels[i] = first.AddDate(0, 0, i).Format("2006-01-02")
	}
	for _, t := range times {
		if i := int(startOfDay(t.In(today.Location())).Sub(first) / (24 * time.Hour)); i >= 0 && i < days {
			c.Values[i]++
		}
	}
	return c
}

func createdSince(ctx context.Context, table, column string, since time.Time) ([]time.Time, error) {
	q, err := lg.InTenant(ctx, db.Table(table), table)
	if err != nil {
		return nil, err
	}
	return q.WhereGe(column, since).Pluck[time.Time](ctx, column)
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// CountStat is TableCount.
//
// Deprecated: use TableCount, whose name says it reads a whole table, or
// Count, which reads what a resource's list shows. CountStat goes before 0.1.
func CountStat(label, table string) Widget { return TableCount(label, table) }

// PerDay is TableCountPerDay.
//
// Deprecated: use TableCountPerDay, or CountPerDay, which reads what a
// resource's list shows. PerDay goes before 0.1.
func PerDay(label, table, column string, days int) Widget {
	return TableCountPerDay(label, table, column, days)
}
