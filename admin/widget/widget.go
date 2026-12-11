// Package widget describes the numbers and charts on the panel's dashboard.
//
//	c.Widgets = []widget.Widget{
//		widget.CountStat("Companies", "companies"),
//		widget.PerDay("New companies", "companies", "created_at", 30),
//		widget.Bar("Companies by city", companiesByCity).Half(),
//	}
//
// A widget's function runs on every dashboard load, with the request, so
// it can scope what it counts to the signed-in user.
package widget

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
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

// Chart is one series: a value per label, in the order drawn.
type Chart struct {
	Labels []string  `json:"labels"`
	Values []float64 `json:"values"`
}

// Widget is one dashboard tile. Build it with NewStat, Line, Bar or the
// helpers CountStat and PerDay.
type Widget struct {
	spec   Spec
	stat   func(*web.Request) (Stat, error)
	chart  func(*web.Request) (Chart, error)
	custom func(*web.Request) (any, error)
}

// Spec is the widget as the frontend receives it, before its data.
type Spec struct {
	Type string `json:"type"` // stat, line, bar or custom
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
		return w.chart(r)
	}
	if w.custom != nil {
		return w.custom(r)
	}
	return nil, fmt.Errorf("widget %q has no data function", w.spec.Label)
}

// CountStat counts every row of a table, trashed ones included. Its delta compares rows created in the
// last 30 days with the 30 before, and its trend is the last 12 weeks'
// new rows; both read the created_at column.
func CountStat(label, table string) Widget {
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
		return s, nil
	})
}

// PerDay charts how many rows of table got their column (a timestamp) on
// each of the last days days, today included.
func PerDay(label, table, column string, days int) Widget {
	return Line(label, func(r *web.Request) (Chart, error) {
		today := startOfDay(date.Now(r))
		first := today.AddDate(0, 0, -(days - 1))
		times, err := createdSince(r, table, column, first)
		if err != nil {
			return Chart{}, err
		}
		c := Chart{Labels: make([]string, days), Values: make([]float64, days)}
		for i := range days {
			c.Labels[i] = first.AddDate(0, 0, i).Format("2006-01-02")
		}
		for _, t := range times {
			if i := int(startOfDay(t.In(today.Location())).Sub(first) / (24 * time.Hour)); i >= 0 && i < days {
				c.Values[i]++
			}
		}
		return c, nil
	})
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
