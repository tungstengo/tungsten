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
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
	"github.com/tungstengo/tungsten/admin/internal/scope"
)

// Stat is a headline number. Delta is a change in percent (nil hides it)
// and Hint the words beside it, which say against what: "since Monday".
// Trend is a short series drawn as a sparkline, oldest first.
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
	spec   def.Widget
	stat   func(*web.Request) (Stat, error)
	chart  func(*web.Request) (Chart, error)
	custom func(*web.Request) (any, error)
}

// NewStat is a headline number computed by fn.
func NewStat(label string, fn func(*web.Request) (Stat, error)) Widget {
	return Widget{spec: def.Widget{Type: "stat", Label: label}, stat: fn}
}

// Line is a line chart, for a value over time.
func Line(label string, fn func(*web.Request) (Chart, error)) Widget {
	return Widget{spec: def.Widget{Type: "line", Label: label}, chart: fn}
}

// Bar is a column chart, for comparing a few categories.
func Bar(label string, fn func(*web.Request) (Chart, error)) Widget {
	return Widget{spec: def.Widget{Type: "bar", Label: label}, chart: fn}
}

// Custom is a widget drawn by the app's own React component, registered
// with window.Admin.register("widget", component, fn) in one of
// Config.Scripts; the component gets fn's result as its data prop.
// Anything fn returns is sent to the browser, so return only what the
// widget shows.
func Custom(label, component string, fn func(*web.Request) (any, error)) Widget {
	return Widget{spec: def.Widget{Type: "custom", Label: label, Component: component}, custom: fn}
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

// The panel reads a widget's definition through def.Bridges; it is not
// the apps' API.
func init() {
	def.Bridges.Widget = func(w Widget) def.Widget { return w.spec }
}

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
		return countStat(r, date.Now(r), total.N, from, args)
	})
	w.spec.Resource, w.spec.Column, w.spec.Past30 = resource, "created_at", true
	return w
}

// CountPerDay charts how many records of a resource the user may see got
// their column (a time or a day) on each of the last days days, today
// included; as Count, only for users who may view the resource.
func CountPerDay(label, resource, column string, days int) Widget {
	w := Line(label, func(r *web.Request) (Chart, error) {
		from, args, err := scopedFrom(r, resource)
		if err != nil {
			return Chart{}, err
		}
		panel, err := scope.Of(r)
		if err != nil {
			return Chart{}, err
		}
		holdsDays, err := panel.HoldsDays(r, resource, column)
		if err != nil {
			return Chart{}, err
		}
		return perDay(r, startOfDay(date.Now(r)), days, from, args, column, holdsDays)
	})
	w.spec.Resource, w.spec.Column = resource, column
	return w
}

// scopedFrom is " FROM (the user's rows) src" for a resource.
func scopedFrom(r *web.Request, resource string) (string, []any, error) {
	panel, err := scope.Of(r)
	if err != nil {
		return "", nil, err
	}
	sub, args, err := panel.Rows(r, resource)
	if err != nil {
		return "", nil, err
	}
	return " FROM (" + sub + ") " + lg.Quote(r, "src"), args, nil
}

// tableFrom is " FROM (the current tenant's rows) src" for a table.
func tableFrom(ctx context.Context, table string) (string, []any, error) {
	q, err := lg.InTenant(ctx, db.Table(table), table)
	if err != nil {
		return "", nil, err
	}
	sub, args, err := q.ToSQL(ctx)
	if err != nil {
		return "", nil, err
	}
	return " FROM (" + sub + ") " + lg.Quote(ctx, "src"), args, nil
}

// countsSince counts the rows of from whose column is at since (SQL, as
// sqlTime writes it) or later, by key, an SQL expression over src. The database counts: a busy table has
// more rows in a few weeks than the app should read. The times go into the
// SQL as text the panel wrote, as the bindings are already numbered for the
// subquery.
func countsSince(ctx context.Context, from string, args []any, column, key, since string) (map[string]float64, error) {
	type group struct {
		Bucket string
		N      int64
	}
	rows, err := db.Select[group](ctx, "SELECT "+key+" AS "+lg.Quote(ctx, "bucket")+", count(*) AS "+lg.Quote(ctx, "n")+from+
		" WHERE "+lg.Quote(ctx, "src."+column)+" >= "+since+" GROUP BY 1", args...)
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(rows))
	for _, row := range rows {
		out[row.Bucket] = float64(row.N)
	}
	return out, nil
}

// sqlTime is t as a stored timestamp reads.
func sqlTime(t time.Time) string { return "'" + t.UTC().Format(time.DateTime) + "'" }

// sqlDay is t's day as a column that holds days without a time reads.
func sqlDay(t time.Time) string { return "'" + t.Format(time.DateOnly) + "'" }

// TableCount counts every row of a table in the current tenant, trashed
// ones included. It reads the table itself, not a resource: rows a
// resource's Query or Can hides from a user count too, so give it
// VisibleTo, or use Count. Its delta compares rows created in the last 30
// days with the 30 before, and its trend is the last 12 weeks' new rows;
// both read the created_at column.
func TableCount(label, table string) Widget {
	w := NewStat(label, func(r *web.Request) (Stat, error) {
		q, err := lg.InTenant(r, db.Table(table), table)
		if err != nil {
			return Stat{}, err
		}
		total, err := q.Count(r)
		if err != nil {
			return Stat{}, err
		}
		from, args, err := tableFrom(r, table)
		if err != nil {
			return Stat{}, err
		}
		return countStat(r, date.Now(r), int64(total), from, args)
	})
	w.spec.Table, w.spec.Column, w.spec.Past30 = table, "created_at", true
	return w
}

// countStat is a count with its delta (the last 30 days' new rows against
// the 30 before) and trend (the last 12 weeks' new rows), from when the rows
// of from were created.
func countStat(ctx context.Context, now time.Time, total int64, from string, args []any) (Stat, error) {
	// Each row falls in the first of these ages, in days, that it is
	// younger than: the ends of the weeks and of the two months.
	ages := []int{7, 14, 21, 28, 30, 35, 42, 49, 56, 60, 63, 70, 77, 84}
	var key strings.Builder
	key.WriteString("CASE")
	for _, days := range ages {
		fmt.Fprintf(&key, " WHEN %s > %s THEN '%d'", lg.Quote(ctx, "src.created_at"), sqlTime(now.Add(-time.Duration(days)*24*time.Hour)), days)
	}
	key.WriteString(" ELSE '' END")
	counts, err := countsSince(ctx, from, args, "created_at", key.String(), sqlTime(now.Add(-84*24*time.Hour)))
	if err != nil {
		return Stat{}, err
	}
	trend := make([]float64, 12)
	var last30, prev30 float64
	for _, days := range ages {
		n := counts[strconv.Itoa(days)]
		trend[11-(days-1)/7] += n
		switch {
		case days <= 30:
			last30 += n
		case days <= 60:
			prev30 += n
		}
	}
	s := Stat{Value: float64(total), Trend: trend}
	if prev30 > 0 {
		d := (last30 - prev30) / prev30 * 100
		s.Delta = &d
	}
	return s, nil
}

// TableCountPerDay charts how many rows of table, in the current tenant,
// got their column (a time or a day) on each of the last days days, today
// included. Like TableCount it reads the table, not a resource: give it
// VisibleTo, or use CountPerDay.
func TableCountPerDay(label, table, column string, days int) Widget {
	w := Line(label, func(r *web.Request) (Chart, error) {
		from, args, err := tableFrom(r, table)
		if err != nil {
			return Chart{}, err
		}
		holdsDays, err := lg.HoldsDays(r, nil, table, column)
		if err != nil {
			return Chart{}, err
		}
		return perDay(r, startOfDay(date.Now(r)), days, from, args, column, holdsDays)
	})
	w.spec.Table, w.spec.Column = table, column
	return w
}

// perDay counts the rows of from by the day their column falls on, in
// today's time zone, for the days days up to today. A column that holdsDays
// has no time to move into that zone.
func perDay(ctx context.Context, today time.Time, days int, from string, args []any, column string, holdsDays bool) (Chart, error) {
	first := lg.AddDays(today, -(days - 1))
	shifts, since := dayShifts(first, lg.AddDays(today, 1)), sqlTime(first)
	if holdsDays {
		shifts, since = []lg.Shift{{}}, sqlDay(first)
	}
	counts, err := countsSince(ctx, from, args, column, lg.ZonedBucket(ctx, "src."+column, "day", shifts), since)
	if err != nil {
		return Chart{}, err
	}
	c := Chart{Labels: make([]string, days), Values: make([]float64, days)}
	for i := range days {
		c.Labels[i] = lg.AddDays(first, i).Format(time.DateOnly)
		c.Values[i] = counts[c.Labels[i]]
	}
	return c, nil
}

// dayShifts are the zone's offsets from UTC between from and to: where the
// clocks change, a day has 23 or 25 hours.
func dayShifts(from, to time.Time) []lg.Shift {
	var out []lg.Shift
	for {
		_, offset := from.Zone()
		end := lg.ZoneEnd(from)
		if end.IsZero() || !end.Before(to) {
			return append(out, lg.Shift{Minutes: offset / 60})
		}
		out = append(out, lg.Shift{Until: end, Minutes: offset / 60})
		from = end
	}
}

func startOfDay(t time.Time) time.Time {
	return lg.AddDays(t, 0)
}
