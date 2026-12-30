package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
	"github.com/tungstengo/tungsten/admin/widget"
)

// Dashboards users build themselves from the panel's resources. Every
// number is the resource's own
// query, scope, tenant and tab included, aggregated as a subquery with
// the viewer's rights: a dashboard never shows what its viewer may not see.

// DashboardsMigration names the dashboards table's migration, added with
// Config.Dashboards.
const DashboardsMigration = "2026_12_06_000009_create_admin_dashboards_table"

const (
	dashboardsTable  = "admin_dashboards"
	maxWidgets       = 24
	maxGroups        = 12
	dashboardCacheTT = time.Minute
)

func createDashboardsTable(ctx context.Context) error {
	return schema.Create(ctx, dashboardsTable, func(table *schema.Blueprint) {
		table.ID()
		table.String("user_id")
		table.String("tenant").Default("")
		table.String("name")
		table.Text("widgets")
		table.Boolean("shared").Default(false)
		table.Timestamps()
		table.Index("user_id")
		table.Index("tenant")
	})
}

// dashboardTenant is the tenant a dashboard belongs to: under tenancy the
// current one, so a shared dashboard is shared within its tenant only.
func dashboardTenant(ctx context.Context) string {
	if t, ok := CurrentTenant(ctx); ok {
		return fmt.Sprint(t.ID)
	}
	return ""
}

type dashboardRow struct {
	ID      int64  `db:"id" json:"id"`
	UserID  string `db:"user_id" json:"-"`
	Name    string `db:"name" json:"name"`
	Widgets string `db:"widgets" json:"-"`
	Shared  bool   `db:"shared" json:"shared"`
}

// DashboardWidget is one tile of a user's dashboard, as saved.
type DashboardWidget struct {
	ID string `json:"id"`
	// Label is the tile's heading. (Stored as "title", as the panel's
	// dashboards were saved from the start.)
	Label string `json:"title"`
	// Type is stat, line, bar or table.
	Type     string `json:"type"`
	Resource string `json:"resource"`
	// Metric is count, sum, avg, min or max; Column is what sum to avg
	// measure, a Number or Money column.
	Metric string `json:"metric"`
	Column string `json:"column,omitempty"`
	// Date is a Date column; with Days, only rows of the last days count.
	// Interval (day, week, month) charts them over time.
	Date     string `json:"date,omitempty"`
	Days     int    `json:"days,omitempty"`
	Interval string `json:"interval,omitempty"`
	// Group splits the rows by a column's values (top 12).
	Group string `json:"group,omitempty"`
	// Tab narrows the rows to one of the resource's tabs.
	Tab  string `json:"tab,omitempty"`
	Size string `json:"size,omitempty"` // half or full
}

var (
	widgetTypes = []string{"stat", "line", "bar", "table"}
	metrics     = []string{"count", "sum", "avg", "min", "max"}
	intervals   = []string{"day", "week", "month"}
)

// source is what the editor may build from one resource: the columns this
// user sees, sorted by what they can do.
type source struct {
	Slug    string      `json:"slug"`
	Label   string      `json:"label"`
	Numbers []sourceCol `json:"numbers"`
	Dates   []sourceCol `json:"dates"`
	Groups  []sourceCol `json:"groups"`
	Tabs    []tabSpec   `json:"tabs"`
}

type sourceCol struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Currency string `json:"currency,omitempty"`
}

func groupable(c def.Column) bool {
	return slices.Contains([]string{"text", "badge", "relation", "boolean", "toggle"}, c.Type) && c.Shared == ""
}

// sourcesFor lists the resources this user may view, with their columns.
func (p *Panel) sourcesFor(r *web.Request) []source {
	var out []source
	for _, res := range p.cfg.Resources {
		if res.permits(r, res, OpView) != nil {
			continue
		}
		s := source{Slug: res.Meta().Slug, Label: res.Meta().Label, Numbers: []sourceCol{}, Dates: []sourceCol{}, Groups: []sourceCol{}, Tabs: sayAll(r, tabSpecs(tabsFor(r, res)), sayTab)}
		if s.Label == "" {
			s.Label = def.Humanize(s.Slug)
		}
		say(r, &s.Label)
		for _, c := range sayAll(r, tableFor(r, res), sayColumn) {
			if !lg.HasColumn(res.modelType(), c.Name) {
				continue
			}
			col := sourceCol{Name: c.Name, Label: c.Label, Currency: c.Currency}
			if col.Label == "" {
				col.Label = def.Humanize(c.Name)
				say(r, &col.Label)
			}
			switch {
			case c.Type == "number" || c.Type == "money":
				s.Numbers = append(s.Numbers, col)
			case c.Type == "date":
				s.Dates = append(s.Dates, col)
			case groupable(c):
				s.Groups = append(s.Groups, col)
			}
		}
		out = append(out, s)
	}
	return out
}

// checkWidget reports what is wrong with a widget for this user, or "".
func (p *Panel) checkWidget(r *web.Request, w DashboardWidget) string {
	if !slices.Contains(widgetTypes, w.Type) || !slices.Contains(metrics, w.Metric) {
		return "widget_type"
	}
	if utf8.RuneCountInString(w.Label) > 80 || utf8.RuneCountInString(w.ID) > 40 {
		return "max_length"
	}
	var src *source
	for _, s := range p.sourcesFor(r) {
		if s.Slug == w.Resource {
			src = &s
		}
	}
	if src == nil {
		return "widget_source"
	}
	has := func(cols []sourceCol, name string) bool {
		return slices.ContainsFunc(cols, func(c sourceCol) bool { return c.Name == name })
	}
	switch {
	case w.Metric != "count" && !has(src.Numbers, w.Column),
		w.Date != "" && !has(src.Dates, w.Date),
		w.Group != "" && !has(src.Groups, w.Group),
		w.Tab != "" && !slices.ContainsFunc(src.Tabs, func(t tabSpec) bool { return t.Name == w.Tab }),
		w.Interval != "" && (!slices.Contains(intervals, w.Interval) || w.Date == ""),
		w.Days < 0 || w.Days > 3660,
		w.Type == "line" && w.Interval == "",
		(w.Type == "bar" || w.Type == "table") && w.Interval == "" && w.Group == "",
		w.Interval != "" && w.Group != "":
		return "widget_shape"
	}
	return ""
}

// widgetData computes a widget for this user: widget.Stat for a stat,
// widget.Chart for a line or bar, rows of {label, value} for a table.
func (p *Panel) widgetData(r *web.Request, w DashboardWidget) (any, error) {
	if p.checkWidget(r, w) != "" {
		return nil, auth.Deny(tell(r, "This widget shows what you may not see."))
	}
	res := p.bySlug[w.Resource]
	sub, args, err := res.scopedSQL(r, res, listQuery{Where: tabConditions(r, res, w.Tab)})
	if err != nil {
		return nil, err
	}
	from := " FROM (" + sub + ") " + lg.Quote(r, "src")
	agg := "count(*)"
	if w.Metric != "count" {
		agg = w.Metric + "(" + lg.Quote(r, "src."+w.Column) + ")"
	}
	now := date.Now(r)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	days := w.Days
	if w.Interval != "" && days == 0 {
		days = map[string]int{"day": 30, "week": 84, "month": 365}[w.Interval]
	}
	// since narrows the rows to a stretch of days; window gives the bounds
	// it asks for, as arguments: no value goes into the SQL as text.
	since := func(to time.Time) string {
		if w.Date == "" || days == 0 {
			return ""
		}
		col := lg.Quote(r, "src."+w.Date)
		cond := " WHERE " + col + " >= ?"
		if !to.IsZero() {
			cond += " AND " + col + " < ?"
		}
		return cond
	}
	holdsDays := false
	if w.Date != "" {
		if holdsDays, err = p.holdsDays(r, w.Resource, w.Date); err != nil {
			return nil, err
		}
	}
	bound := func(t time.Time) any {
		if holdsDays {
			return t.Format(time.DateOnly)
		}
		return t.UTC().Format(time.DateTime)
	}
	window := func(from, to time.Time) []any {
		if w.Date == "" || days == 0 {
			return nil
		}
		bounds := []any{bound(from)}
		if !to.IsZero() {
			bounds = append(bounds, bound(to))
		}
		return bounds
	}
	start := today.AddDate(0, 0, 1-days)
	// Rows dated after today (planned, mistyped) count nowhere, as the charts
	// end today.
	tomorrow := today.AddDate(0, 0, 1)
	type aggRow struct {
		K *string  `db:"k"`
		V *float64 `db:"v"`
		N *float64 `db:"n"`
	}
	run := func(sql string, bounds []any) ([]aggRow, error) {
		all := slices.Concat(args, bounds)
		return rememberedFor(r, dashboardCacheTT, true, res.Meta().Slug, "dashboard", sql, all, func() ([]aggRow, error) {
			return db.Select[aggRow](r, sql, all...)
		})
	}

	switch {
	case w.Type == "stat":
		rows, err := run("SELECT "+agg+" AS "+lg.Quote(r, "v")+from+since(tomorrow), window(start, tomorrow))
		if err != nil {
			return nil, err
		}
		stat := widget.Stat{}
		if len(rows) > 0 && rows[0].V != nil {
			stat.Value = *rows[0].V
		}
		if w.Date != "" && days > 0 {
			before, err := run("SELECT "+agg+" AS "+lg.Quote(r, "v")+from+since(start), window(start.AddDate(0, 0, -days), start))
			if err != nil {
				// The number itself is right: it is shown without its change.
				slog.WarnContext(r, "admin: a dashboard's number could not be compared with the days before", "resource", w.Resource, "error", err)
			} else if len(before) > 0 && before[0].V != nil && *before[0].V != 0 {
				// Against its size: from a loss to a gain is a rise.
				d := (stat.Value - *before[0].V) / math.Abs(*before[0].V) * 100
				stat.Delta = &d
			}
		}
		return stat, nil

	case w.Interval != "":
		// The first bar is a whole week or month, not the part of one the
		// last days reach into.
		start = bucketStart(start, w.Interval)
		// Rows are bucketed in local time. Where the zone's offset changes
		// (summer time), each stretch is asked with its own offset and the
		// parts are merged; an average comes back as a total and a count. A
		// day without a time is the same in every zone.
		spans := offsetSpans(start, tomorrow)
		if holdsDays {
			spans = []offsetSpan{{from: start, to: tomorrow}}
		}
		value, count := agg, "count(*)"
		if w.Metric == "avg" {
			value, count = "sum("+lg.Quote(r, "src."+w.Column)+")", "count("+lg.Quote(r, "src."+w.Column)+")"
		}
		type part struct{ v, n float64 }
		byKey := map[string]part{}
		seen := map[string]bool{}
		for _, span := range spans {
			key := lg.TimeBucket(r, "src."+w.Date, w.Interval, span.offset/60)
			rows, err := run("SELECT "+key+" AS "+lg.Quote(r, "k")+", "+value+" AS "+lg.Quote(r, "v")+", "+count+" AS "+lg.Quote(r, "n")+
				from+since(span.to)+" GROUP BY 1 ORDER BY 1", window(span.from, span.to))
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				if row.K == nil || row.V == nil {
					continue
				}
				k, v, n := *row.K, *row.V, 0.0
				if row.N != nil {
					n = *row.N
				}
				was, ok := byKey[k], seen[k]
				switch {
				case !ok:
					was = part{v, n}
				case w.Metric == "min":
					was.v = min(was.v, v)
				case w.Metric == "max":
					was.v = max(was.v, v)
				default: // count, sum, and avg's total
					was.v += v
				}
				if ok {
					was.n += n
				}
				byKey[k], seen[k] = was, true
			}
		}
		chart := widget.Chart{}
		for _, k := range bucketKeys(start, today, w.Interval) {
			v := byKey[k].v
			if w.Metric == "avg" {
				v = 0
				if byKey[k].n > 0 {
					v = byKey[k].v / byKey[k].n
				}
			}
			chart.Labels = append(chart.Labels, k)
			chart.Values = append(chart.Values, v)
		}
		return p.shaped(w, chart), nil

	default: // grouped by a column's values
		key := lg.Quote(r, "src."+w.Group)
		rows, err := run("SELECT "+key+" AS "+lg.Quote(r, "k")+", "+agg+" AS "+lg.Quote(r, "v")+from+since(tomorrow)+
			" GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT "+strconv.Itoa(maxGroups), window(start, tomorrow))
		if err != nil {
			return nil, err
		}
		labels, err := p.groupLabels(r, res, w.Group, rows, func(a aggRow) *string { return a.K })
		if err != nil {
			return nil, err
		}
		chart := widget.Chart{}
		for _, row := range rows {
			k := ""
			if row.K != nil {
				k = *row.K
			}
			v := 0.0
			if row.V != nil {
				v = *row.V
			}
			chart.Labels = append(chart.Labels, labels(k))
			chart.Values = append(chart.Values, v)
		}
		return p.shaped(w, chart), nil
	}
}

// shaped is a chart as a table's rows when the widget is a table.
func (p *Panel) shaped(w DashboardWidget, c widget.Chart) any {
	if w.Type != "table" {
		return c
	}
	rows := make([]map[string]any, len(c.Labels))
	for i := range c.Labels {
		rows[i] = map[string]any{"label": c.Labels[i], "value": c.Values[i]}
	}
	return rows
}

// groupLabels names a grouping column's values: a relation's display, a
// badge's map, yes/no, or the value itself.
func (p *Panel) groupLabels[R any](r *web.Request, res Resource, name string, rows []R, key func(R) *string) (func(string) string, error) {
	var spec def.Column
	for _, c := range tableFor(r, res) {
		if c.Name == name {
			spec = c
		}
	}
	names := map[string]string{}
	switch spec.Type {
	case "relation":
		related, ok := p.bySlug[spec.Resource]
		if !ok {
			break
		}
		var ids []string
		for _, row := range rows {
			if k := key(row); k != nil {
				ids = append(ids, *k)
			}
		}
		opts, err := related.options(r, related, spec.Display, "", ids, len(ids))
		if err != nil {
			return nil, err
		}
		for _, o := range opts {
			names[fmt.Sprint(o.Value)] = o.Label
		}
	case "badge":
		sayColumn(r, &spec)
		names = spec.Map
	}
	return func(k string) string {
		if k != "" {
			// true is "1" in some databases, and "true" in a badge's map.
			k = fmt.Sprint(groupValue(res, name, k))
		}
		switch {
		case k == "":
			return "—"
		case names[k] != "":
			return names[k]
		case spec.Type == "boolean" || spec.Type == "toggle":
			if k == "1" || k == "true" {
				return answers[interfaceLocale(r)].yes
			}
			return answers[interfaceLocale(r)].no
		}
		return displayText(r, k)
	}, nil
}

// bucketStart is the first day of the week (Monday) or month day falls in;
// a day for daily charts.
func bucketStart(day time.Time, interval string) time.Time {
	switch interval {
	case "week":
		return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	case "month":
		return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	}
	return day
}

// offsetSpan is a stretch of time in which the zone's offset from UTC
// stays the same.
type offsetSpan struct {
	from, to time.Time
	offset   int // seconds east of UTC
}

// offsetSpans splits [from, to) where the zone's offset changes.
func offsetSpans(from, to time.Time) []offsetSpan {
	_, offset := from.Zone()
	out := []offsetSpan{{from: from, to: to, offset: offset}}
	for {
		last := &out[len(out)-1]
		// A zone may also change its name alone, and go on.
		at := lg.ZoneEnd(from)
		if at.IsZero() || !at.Before(to) {
			return out
		}
		if _, o := at.Zone(); o != last.offset {
			last.to = at
			out = append(out, offsetSpan{from: at, to: to, offset: o})
		}
		from = at
	}
}

// bucketKeys are the labels of every day, week or month from start to
// today, so a chart has no gaps.
func bucketKeys(start, today time.Time, interval string) []string {
	var out []string
	switch interval {
	case "month":
		for m := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, start.Location()); !m.After(today); m = m.AddDate(0, 1, 0) {
			out = append(out, m.Format("2006-01"))
		}
	case "week":
		monday := start.AddDate(0, 0, -((int(start.Weekday()) + 6) % 7))
		for d := monday; !d.After(today); d = d.AddDate(0, 0, 7) {
			out = append(out, d.Format("2006-01-02"))
		}
	default:
		for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
			out = append(out, d.Format("2006-01-02"))
		}
	}
	return out
}

// The dashboards API.

func (p *Panel) ownDashboard(r *web.Request) (dashboardRow, *web.Response) {
	id, err := strconv.ParseInt(r.PathValue("dashboard"), 10, 64)
	if err != nil {
		return dashboardRow{}, web.Abort(http.StatusNotFound)
	}
	rows, err := db.Table(dashboardsTable).WhereEq("id", id).WhereEq("tenant", dashboardTenant(r)).Get[dashboardRow](r)
	if err != nil {
		return dashboardRow{}, web.Fail(err)
	}
	if len(rows) == 0 || (rows[0].UserID != auth.ID(r) && !rows[0].Shared) {
		return dashboardRow{}, web.Abort(http.StatusNotFound)
	}
	return rows[0], nil
}

// dashboards answers GET {path}/api/dashboards: the user's own and those
// shared with everyone, and the sources to build widgets from.
func (p *Panel) dashboards(r *web.Request) *web.Response {
	rows, err := db.Table(dashboardsTable).WhereEq("tenant", dashboardTenant(r)).WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereEq("user_id", auth.ID(r)).OrWhereEq("shared", true)
	}).OrderBy("name").OrderBy("id").Get[dashboardRow](r)
	if err != nil {
		return web.Fail(err)
	}
	type item struct {
		dashboardRow
		Mine bool `json:"mine"`
	}
	out := make([]item, len(rows))
	for i, row := range rows {
		out[i] = item{row, row.UserID == auth.ID(r)}
	}
	return lg.JSON(map[string]any{"data": out, "sources": p.sourcesFor(r)})
}

type dashboardInput struct {
	Name    *string            `json:"name"`
	Shared  *bool              `json:"shared"`
	Widgets *[]DashboardWidget `json:"widgets"`
}

// readDashboard reads what a dashboard is made or changed to. A widget it
// has already, unchanged, is not checked again: one its owner may no longer
// see would keep them from changing the others as long as it is there.
func (p *Panel) readDashboard(r *web.Request, has []DashboardWidget) (dashboardInput, *web.Response) {
	var in dashboardInput
	if err := decodeObject(r.Body, 256<<10, &in); err != nil {
		return in, invalid(fieldErrors{"name": {{Rule: "json"}}})
	}
	errs := fieldErrors{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		in.Name = &name
		if name == "" {
			errs.add("name", "required", nil)
		} else if utf8.RuneCountInString(name) > 80 {
			errs.add("name", "max_length", 80)
		}
	}
	if in.Widgets != nil {
		if len(*in.Widgets) > maxWidgets {
			errs.add("widgets", "max_items", maxWidgets)
		}
		for _, w := range *in.Widgets {
			if slices.Contains(has, w) {
				continue
			}
			if rule := p.checkWidget(r, w); rule != "" {
				errs.add("widgets", rule, w.ID)
				break
			}
		}
	}
	if len(errs) > 0 {
		return in, invalid(errs)
	}
	return in, nil
}

// maxDashboards is how many dashboards a user may make; a shared one is in
// everybody's list.
const maxDashboards = 50

func (p *Panel) storeDashboard(r *web.Request) *web.Response {
	in, resp := p.readDashboard(r, nil)
	if resp != nil {
		return resp
	}
	if in.Name == nil {
		return invalid(fieldErrors{"name": {{Rule: "required"}}})
	}
	widgets := "[]"
	if in.Widgets != nil {
		b, _ := json.Marshal(*in.Widgets)
		widgets = string(b)
	}
	now := time.Now()
	id, err := db.Table(dashboardsTable).InsertGetID(r, db.Values{"user_id": auth.ID(r), "tenant": dashboardTenant(r), "name": *in.Name, "widgets": widgets,
		"shared": in.Shared != nil && *in.Shared, "created_at": now, "updated_at": now})
	if err != nil {
		return web.Fail(err)
	}
	// Counted with the new one in: of requests sent together the last to
	// count sees them all, so no burst leaves more than there may be.
	made, err := db.Table(dashboardsTable).WhereEq("user_id", auth.ID(r)).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if made > maxDashboards {
		if _, err := db.Table(dashboardsTable).WhereEq("id", id).Delete(r); err != nil {
			return web.Fail(err)
		}
		return invalid(fieldErrors{"name": {{Rule: "max_dashboards", Value: maxDashboards}}})
	}
	return lg.JSON(map[string]any{"id": id}).WithStatus(http.StatusCreated)
}

func (p *Panel) showDashboard(r *web.Request) *web.Response {
	row, resp := p.ownDashboard(r)
	if resp != nil {
		return resp
	}
	widgets := readStored[[]DashboardWidget](r, row.Widgets, "dashboard", row.ID)
	if widgets == nil {
		widgets = []DashboardWidget{}
	}
	// A shared dashboard may read a resource or a column this viewer may not
	// see: of such a widget they get its place and the title its owner gave it.
	if row.UserID != auth.ID(r) {
		for i, w := range widgets {
			if p.checkWidget(r, w) != "" {
				widgets[i] = DashboardWidget{ID: w.ID, Label: w.Label, Type: w.Type, Size: w.Size}
			}
		}
	}
	return lg.JSON(map[string]any{"id": row.ID, "name": row.Name, "shared": row.Shared, "mine": row.UserID == auth.ID(r), "widgets": widgets})
}

func (p *Panel) updateDashboard(r *web.Request) *web.Response {
	row, resp := p.ownDashboard(r)
	if resp != nil {
		return resp
	}
	if row.UserID != auth.ID(r) {
		return web.Fail(auth.Deny(tell(r, "Only its owner changes a dashboard.")))
	}
	in, resp := p.readDashboard(r, readStored[[]DashboardWidget](r, row.Widgets, "dashboard", row.ID))
	if resp != nil {
		return resp
	}
	values := db.Values{"updated_at": time.Now()}
	if in.Name != nil {
		values["name"] = *in.Name
	}
	if in.Shared != nil {
		values["shared"] = *in.Shared
	}
	if in.Widgets != nil {
		b, _ := json.Marshal(*in.Widgets)
		values["widgets"] = string(b)
	}
	if _, err := db.Table(dashboardsTable).WhereEq("id", row.ID).Update(r, values); err != nil {
		return web.Fail(err)
	}
	return lg.JSON(map[string]any{"id": row.ID})
}

func (p *Panel) destroyDashboard(r *web.Request) *web.Response {
	row, resp := p.ownDashboard(r)
	if resp != nil {
		return resp
	}
	if row.UserID != auth.ID(r) {
		return web.Fail(auth.Deny(tell(r, "Only its owner deletes a dashboard.")))
	}
	if _, err := db.Table(dashboardsTable).WhereEq("id", row.ID).Delete(r); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// dashboardData answers GET {path}/api/dashboards/{dashboard}/data: each
// widget computed for the viewer; one that fails or is not theirs to see
// is marked, the others still come. A failure is logged: to the viewer it
// says only that it could not be loaded.
func (p *Panel) dashboardData(r *web.Request) *web.Response {
	row, resp := p.ownDashboard(r)
	if resp != nil {
		return resp
	}
	widgets := readStored[[]DashboardWidget](r, row.Widgets, "dashboard", row.ID)
	type out struct {
		ID       string `json:"id"`
		Data     any    `json:"data,omitempty"`
		Currency string `json:"currency,omitempty"`
		// Failed has no data; Denied says that it is because of the viewer's
		// rights, not of a failure.
		Failed bool `json:"failed,omitempty"`
		Denied bool `json:"denied,omitempty"`
	}
	result := make([]out, len(widgets))
	for i, w := range widgets {
		result[i] = out{ID: w.ID}
		var data any
		err := sheltered(func() (err error) {
			data, err = p.widgetData(r, w)
			return err
		})
		if err != nil {
			result[i].Failed = true
			if _, result[i].Denied = errors.AsType[*auth.Denial](err); !result[i].Denied {
				slog.ErrorContext(r, "admin: widget failed", append([]any{"dashboard", row.ID, "widget", w.ID, "resource", w.Resource, "error", err}, stackOf(err)...)...)
			}
			continue
		}
		result[i].Data, result[i].Currency = data, p.currencyOf(r, w)
	}
	return lg.JSON(map[string]any{"data": result})
}

// currencyOf is the measured column's currency, for a Money column.
func (p *Panel) currencyOf(r *web.Request, w DashboardWidget) string {
	res, ok := p.bySlug[w.Resource]
	if !ok || w.Metric == "count" {
		return ""
	}
	for _, c := range tableFor(r, res) {
		if c.Name == w.Column && c.Type == "money" {
			return c.Currency
		}
	}
	return ""
}

// Dashboard is a user dashboard as CreateDashboard saves it.
type Dashboard struct {
	Name string
	// Shared shows it to everyone in its tenant, read-only.
	Shared  bool
	Widgets []DashboardWidget
}

// CreateDashboard saves a dashboard for the user with the given id (as
// auth.ID gives it), in the tenant ctx carries, and returns its id: a
// seeder's way to give a new app a dashboard to open. Each widget is
// checked as the panel's editor checks it when someone opens the
// dashboard, against the rights of whoever looks; here only its shape is.
//
//	admin.CreateDashboard(ctx, 1, admin.Dashboard{Name: "Sales", Shared: true, Widgets: []admin.DashboardWidget{
//	    {ID: "orders", Label: "Orders", Type: "stat", Resource: "orders", Metric: "count"},
//	}})
func CreateDashboard(ctx context.Context, userID any, d Dashboard) (int64, error) {
	name := strings.TrimSpace(d.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return 0, fmt.Errorf("admin: a dashboard needs a name of at most 80 characters")
	}
	if len(d.Widgets) > maxWidgets {
		return 0, fmt.Errorf("admin: a dashboard holds at most %d widgets", maxWidgets)
	}
	for _, w := range d.Widgets {
		if !slices.Contains(widgetTypes, w.Type) || !slices.Contains(metrics, w.Metric) || w.Resource == "" {
			return 0, fmt.Errorf("admin: widget %q needs a type (%s), a metric (%s) and a resource",
				w.ID, strings.Join(widgetTypes, ", "), strings.Join(metrics, ", "))
		}
	}
	widgets := d.Widgets
	if widgets == nil {
		widgets = []DashboardWidget{}
	}
	b, err := json.Marshal(widgets)
	if err != nil {
		return 0, err
	}
	now := date.Now(ctx)
	return db.Table(dashboardsTable).InsertGetID(ctx, db.Values{"user_id": fmt.Sprint(userID), "tenant": dashboardTenant(ctx),
		"name": name, "widgets": string(b), "shared": d.Shared, "created_at": now, "updated_at": now})
}
