package admin

import (
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// TotalsQuery asks Totals for figures over some of a resource's records.
type TotalsQuery struct {
	// Totals are the figures. How many records there are is always given.
	Totals []Total
	// Where and Search narrow the records, as in a RowsQuery. A condition
	// may be on any list column the user may see.
	Where  []Where
	Search string
	// By gives the figures for each value of this list column, such as each
	// city, in place of all records together.
	By string
	// Every is "day", "week", "month" or "year" when By is a column of days
	// or times, and empty when it is not.
	Every string
	// Sort is "group" or "total", with "-" before it for descending. total
	// is the first figure, or the count without one. Empty, days and times
	// are in their order and other groups have the largest total first.
	Sort string
	// Limit is how many groups at most; 0 or more than MaxRows means MaxRows.
	Limit int
}

// Total is a figure over a Number or Money column: Func is "sum", "avg",
// "min" or "max".
type Total struct {
	Func   string
	Column string
}

// TotalSet is what Totals returns.
type TotalSet struct {
	// Groups are the groups that have records, and one without By.
	Groups []TotalGroup
	// More reports that there are groups past the limit.
	More bool
}

// TotalGroup is the figures of one group.
type TotalGroup struct {
	// Value is the group's value as the column stores it, nil for the
	// records without one. Of days and times it is the text.
	Value any
	// Text is Value as people read it: a BelongsTo's name, a badge's label,
	// "2026-12-24" for a day and for the week that starts on it, "2026-12"
	// for a month, "2026" for a year.
	Text string
	// Count is how many records are in the group.
	Count int
	// Totals are the figures in the order they were asked for, as people
	// write them: "12.50" for an amount. "" is the average, the least or
	// the most of no values.
	Totals []string
}

// totalFuncs are the figures there are; units what days and times go by.
var (
	totalFuncs = []string{"sum", "avg", "min", "max"}
	units      = []string{"day", "week", "month", "year"}
)

// Totals works out figures over a resource's records for a plugin, in the
// database and in one reading, by the rules of Rows: the records are those
// the signed-in user may see, and a column they may not see can be neither
// totalled, grouped by nor filtered on. The errors are those of Rows too.
//
//	set, err := admin.Totals(r, "reservations", admin.TotalsQuery{
//		Totals: []admin.Total{{Func: "sum", Column: "price"}},
//		By:     "arrival", Every: "month",
//	})
func Totals(r *web.Request, slug string, q TotalsQuery) (TotalSet, error) {
	p, res, err := panelResource(r, slug)
	if err != nil {
		return TotalSet{}, err
	}
	if err := res.permits(r, res, OpView); err != nil {
		return TotalSet{}, err
	}
	bad := func(format string, args ...any) (TotalSet, error) {
		return TotalSet{}, badQuery("Totals", format, args...)
	}
	all := tableFor(r, res)
	seen := func(name string) (def.Column, bool) {
		i := slices.IndexFunc(all, func(c def.Column) bool { return c.Name == name })
		if i < 0 {
			return def.Column{}, false
		}
		return all[i], true
	}
	asked := func(use, column string) error {
		if _, ok := seen(column); !ok && column != "id" {
			return badQuery("Totals", "%s has no list column %q this user may see", slug, column)
		}
		if !lg.HasColumn(res.modelType(), column) {
			return badQuery("Totals", "%s %q, which is not a column of its table", use, column)
		}
		return nil
	}

	totals := make([]lg.Total, len(q.Totals))
	for i, t := range q.Totals {
		if !slices.Contains(totalFuncs, t.Func) {
			return bad("a total is one of %s, not %q", strings.Join(totalFuncs, ", "), t.Func)
		}
		if err := asked("a total of", t.Column); err != nil {
			return TotalSet{}, err
		}
		if c, _ := seen(t.Column); c.Type != "number" && c.Type != "money" {
			return bad("%s holds no numbers to total", t.Column)
		}
		totals[i] = lg.Total{Func: t.Func, Column: t.Column}
	}
	lq := listQuery{Search: q.Search, SearchIn: all}
	if strings.TrimSpace(q.Search) != "" && len(searchColumns(all, metaFor(r, res))) == 0 {
		return bad("%s has no column to search in", slug)
	}
	if lq.Where, err = askedWhere(r, res, "Totals", all, q.Where, asked); err != nil {
		return TotalSet{}, err
	}
	switch q.Sort {
	case "", "group", "-group", "total", "-total":
	default:
		return bad("groups are sorted by group or total, not %q", q.Sort)
	}

	sub, args, err := res.scopedSQL(r, res, lq)
	if err != nil {
		return TotalSet{}, err
	}
	read := func(key string, totals []lg.Total, order string, limit int) ([]lg.Group, error) {
		sql, err := lg.Grouped(r, sub, key, totals, order, limit)
		if err != nil {
			return nil, err
		}
		return remembered(r, slug, "grouped", sql, args, func() ([]lg.Group, error) {
			return lg.RunGrouped(r, sql, args, key != "", len(totals))
		})
	}

	// What to group by: the column itself, or the stretch of time it is in.
	var by def.Column
	var key string
	timed := false
	if q.By != "" {
		if err := asked("groups by", q.By); err != nil {
			return TotalSet{}, err
		}
		// asked lets the id through, for conditions; as a group it has to be
		// in the list like any other.
		var shown bool
		if by, shown = seen(q.By); !shown {
			return bad("%s has no list column %q this user may see", slug, q.By)
		}
		if slices.Contains(uncompared, by.Type) || slices.Contains(translatableNames(formOf(res)), by.Name) {
			return bad("%s has no single value to group by", by.Name)
		}
		t, _ := lg.FieldType(res.modelType(), by.Name)
		timed = t == reflect.TypeFor[time.Time]() || t == reflect.TypeFor[date.Date]()
		key = lg.Quote(r, "src."+by.Name)
	}
	switch {
	case timed && !slices.Contains(units, q.Every):
		return bad("groups by %s need every: one of %s", by.Name, strings.Join(units, ", "))
	case !timed && q.Every != "":
		return bad("every goes with groups by a column of days or times")
	case timed:
		shifts, err := shiftsOf(r, res, by.Name, func() ([]int, error) {
			return remembered(r, slug, "years of "+by.Name, sub, args, func() ([]int, error) { return lg.Years(r, sub, args, by.Name) })
		})
		if err != nil {
			return TotalSet{}, err
		}
		key = lg.ZonedBucket(r, "src."+by.Name, q.Every, shifts)
	}

	order := map[string]string{"group": "key", "-group": "-key", "total": "value", "-total": "-value"}[q.Sort]
	if order == "" {
		if order = "-value"; timed {
			order = "key"
		}
	}
	limit := MaxRows
	if q.Limit > 0 && q.Limit < MaxRows {
		limit = q.Limit
	}
	groups, err := read(key, totals, order, limit+1)
	if err != nil {
		return TotalSet{}, err
	}
	set := TotalSet{Groups: make([]TotalGroup, min(len(groups), limit)), More: len(groups) > limit}
	for i := range set.Groups {
		g := TotalGroup{Count: groups[i].Count, Totals: make([]string, len(totals))}
		for j, v := range groups[i].Values {
			c, _ := seen(totals[j].Column)
			g.Totals[j] = figureText(v, c)
		}
		if k := groups[i].Key; k != nil && timed {
			g.Value, g.Text = *k, *k
		} else if k != nil {
			g.Value = asText(groupValue(res, by.Name, *k))
		}
		set.Groups[i] = g
	}
	if q.By != "" && !timed {
		return set, p.nameGroups(r, res, by, set.Groups)
	}
	return set, nil
}

// nameGroups writes the groups' values as Rows would write them.
func (p *Panel) nameGroups(r *web.Request, res Resource, by def.Column, groups []TotalGroup) error {
	rows := make([]map[string]any, len(groups))
	for i, g := range groups {
		rows[i] = map[string]any{by.Name: g.Value}
	}
	named, err := p.rowSet(r, res, []def.Column{by}, rows, len(rows), true)
	if err != nil {
		return err
	}
	for i := range groups {
		groups[i].Text = named.Text[i][by.Name]
	}
	return nil
}

// groupValue is a group's key, which databases write differently, as the
// model's field for column holds it.
func groupValue(res Resource, column, key string) any {
	t, ok := lg.FieldType(res.modelType(), column)
	if !ok {
		return key
	}
	switch t.Kind() {
	case reflect.Bool:
		if v, err := strconv.ParseBool(key); err == nil {
			return v
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v, err := strconv.ParseInt(key, 10, 64); err == nil {
			return v
		}
	case reflect.Float32, reflect.Float64:
		if v, err := strconv.ParseFloat(key, 64); err == nil {
			return v
		}
	}
	return key
}

// figureText is a figure as people write it: an amount in its currency's
// digits, any other number with six after the point at most.
func figureText(v *string, c def.Column) string {
	if v == nil {
		return ""
	}
	n, ok := new(big.Rat).SetString(*v)
	if !ok {
		return *v
	}
	if c.Type == "money" {
		digits := def.MinorDigits(c.Currency)
		units := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
		return n.Quo(n, new(big.Rat).SetInt(units)).FloatString(digits)
	}
	text := strings.TrimRight(strings.TrimRight(n.FloatString(6), "0"), ".")
	if text == "-0" {
		return "0"
	}
	return text
}

// shiftsOf is how far the reader's zone is from UTC over the years column
// has times in, for lg.ZonedBucket; a day is the same day in every zone.
func shiftsOf(r *web.Request, res Resource, column string, years func() ([]int, error)) ([]lg.Shift, error) {
	if t, _ := lg.FieldType(res.modelType(), column); t == reflect.TypeFor[date.Date]() {
		return []lg.Shift{{}}, nil
	}
	dateOnly, err := lg.DateColumns(r, res.tableName(r))
	if err != nil {
		return nil, err
	}
	if dateOnly[column] {
		return []lg.Shift{{}}, nil
	}
	now := time.Now().In(viewerZone(r))
	have, err := years()
	if err != nil {
		return nil, err
	}
	from, to := now.Year(), now.Year()
	for _, y := range have {
		from, to = min(from, y), max(to, y)
	}
	// A mistyped year such as 0202 must not make a query of a thousand
	// stretches: past a century either way, the nearest offset serves.
	from, to = max(from, now.Year()-100), min(to, now.Year()+100)
	spans := offsetSpans(time.Date(from, 1, 1, 0, 0, 0, 0, now.Location()), time.Date(to+1, 1, 2, 0, 0, 0, 0, now.Location()))
	shifts := make([]lg.Shift, len(spans))
	for i, s := range spans {
		shifts[i] = lg.Shift{Until: s.to, Minutes: s.offset / 60}
	}
	return shifts, nil
}
