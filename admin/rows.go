package admin

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// RowsQuery asks Rows for some of a resource's records.
type RowsQuery struct {
	// Columns are the columns to read. Each must be one of the resource's
	// list columns that the user may see; "id" is always read.
	Columns []string
	// Where narrows the records; each column must be one of Columns.
	Where []Where
	// Search keeps the records the list's search box finds with this text,
	// in every column it looks in, read here or not.
	Search string
	// Sort sorts by one of Columns, "-" before it for descending, as
	// Meta.DefaultSort does.
	Sort string
	// Order is Sort.
	//
	// Deprecated: use Sort, the name Meta.DefaultSort uses too. Order goes
	// with 0.2; Sort wins when both are set.
	Order string
	// Limit is how many at most; 0 or more than MaxRows means MaxRows.
	Limit int
	// Page reads on past the first Limit records: 2 for the next ones. 0 is
	// the first page.
	Page int
	// Text fills RowSet.Text.
	Text bool
}

// Where is one condition of a RowsQuery: Column Op Value, where Op is "=",
// "!=", ">", ">=", "<" or "<=". With a nil Value, "=" keeps the records where
// the column is empty and "!=" those where it is not.
type Where struct {
	Column string
	Op     string
	// Value is compared with what the column stores: an amount in minor
	// units, a time in UTC.
	Value any
	// Text is, instead of Value, the value as people write it and as
	// RowSet.Text gives it: "12.50" for an amount, "2026-12-24" for a day,
	// "2026-12-24 14:30" for a time in the app's time zone, "true", a
	// badge's label or its stored value, the id of a BelongsTo's record. A
	// day compared with a column of times is the whole day. One the column
	// cannot hold is ErrBadQuery, as is any on a column of tags, files or
	// rich text.
	Text string
}

// RowSet is what Rows returns: the records, and for each BelongsTo column
// the text its list shows for each id (column → id → text).
//
// A Translatable column is its text in the panel's default content
// language, and rich text is cleaned HTML, as on the panel's pages.
type RowSet struct {
	Data   []map[string]any
	Labels map[string]map[string]string
	// Text is Data as people read it, when RowsQuery.Text asks for it and
	// from Record: each value as the list's export writes it. An amount is
	// "12.50" where Data has the 1250 the column holds, a BelongsTo the
	// related record's name, a badge its label, a time is in the app's time
	// zone, and an empty value is "". An image has none.
	Text []map[string]string
	// Total is how many records the query matches, on every page.
	Total int
	// Columns describes the columns read, in their order.
	Columns []ColumnInfo
}

// ColumnInfo describes a list or record page column to a plugin, so that it
// can tell what the values are.
type ColumnInfo struct {
	Name string
	// Label is in the user's language.
	Label string
	// Type is the kind of column, as its constructor is called: "text",
	// "number", "money", "boolean", "date", "badge" and so on; a BelongsTo
	// is "relation". A new release may bring new ones.
	Type string
	// Currency is a Money column's ISO 4217 code.
	Currency string
	// Resource is the slug of the resource a BelongsTo or BelongsToMany
	// column names.
	Resource string
	// Values is the text shown for each stored value, when the column has a
	// Map.
	Values map[string]string
}

// MaxRows is the most records one Rows call returns.
const MaxRows = 1000

// ErrNoResource is the answer of Rows and Record for a slug the panel does
// not have.
var ErrNoResource = errors.New("admin: no such resource")

// ErrNoRecord is Record's answer for an id the resource does not have, or
// has out of this user's sight: which of the two is not told.
var ErrNoRecord = errNotFound

// ErrBadQuery is what Rows refuses a RowsQuery with that the list could not
// answer, such as one with a column the user may not see. The error says
// what is wrong and holds nothing of the records, so a plugin may show it
// to whoever wrote the query.
var ErrBadQuery = errors.New("the list cannot answer this")

// Rows reads a resource's records for a plugin that shows them another way,
// such as a calendar or a map, as the signed-in user may see them in its
// list: the roles, the resource's Can and Query, the tenant and VisibleTo
// all apply, and a column the user may not see cannot be read or filtered
// on. A resource that is not there is ErrNoResource, a query the list could
// not answer ErrBadQuery, and one the user may not view is refused with an
// error that auth.Deny-aware callers answer with 403.
//
//	set, err := admin.Rows(r, "reservations", admin.RowsQuery{
//		Columns: []string{"arrival", "departure", "guest_id"},
//		Where:   []admin.Where{{Column: "arrival", Op: "<", Value: until}, {Column: "departure", Op: ">=", Value: from}},
//		Sort:    "arrival",
//	})
func Rows(r *web.Request, slug string, q RowsQuery) (RowSet, error) {
	p, res, err := panelResource(r, slug)
	if err != nil {
		return RowSet{}, err
	}
	if err := res.permits(r, res, OpView); err != nil {
		return RowSet{}, err
	}
	bad := func(format string, args ...any) (RowSet, error) {
		return RowSet{}, fmt.Errorf("admin: Rows: %w: %s", ErrBadQuery, fmt.Sprintf(format, args...))
	}
	all, meta := tableFor(r, res), metaFor(r, res)
	table := all[:0:0]
	for _, name := range q.Columns {
		if name == "id" {
			continue
		}
		i := slices.IndexFunc(all, func(c def.Column) bool { return c.Name == name })
		if i < 0 {
			return bad("%s has no list column %q this user may see", slug, name)
		}
		table = append(table, all[i])
	}
	// asked refuses a column that is not read, or that the database cannot
	// compare: a BelongsToMany's values are in another table.
	asked := func(use, column string) error {
		if column != "id" && !slices.Contains(q.Columns, column) {
			return fmt.Errorf("admin: Rows: %w: %s %q, which is not one of Columns", ErrBadQuery, use, column)
		}
		if !lg.HasColumn(res.modelType(), column) {
			return fmt.Errorf("admin: Rows: %w: %s %q, which is not a column of its table", ErrBadQuery, use, column)
		}
		return nil
	}

	lq := listQuery{Page: max(q.Page, 1), PerPage: MaxRows, Search: q.Search, SearchIn: all}
	if q.Limit > 0 && q.Limit < MaxRows {
		lq.PerPage = q.Limit
	}
	if strings.TrimSpace(q.Search) != "" && len(searchColumns(all, meta)) == 0 {
		return bad("%s has no column to search in", slug)
	}
	for _, w := range q.Where {
		if err := asked("a condition on", w.Column); err != nil {
			return RowSet{}, err
		}
		switch w.Op {
		case "=", "!=", ">", ">=", "<", "<=":
		default:
			return bad("unknown operator %q", w.Op)
		}
		if w.Text != "" {
			col := def.Column{Name: w.Column}
			if i := slices.IndexFunc(table, func(c def.Column) bool { return c.Name == w.Column }); i >= 0 {
				col = table[i]
			}
			typed, why, err := typedWhere(r, res, col, w)
			if err != nil {
				return RowSet{}, err
			} else if why != "" {
				return bad("%s", why)
			}
			lq.Where = append(lq.Where, typed...)
			continue
		}
		if w.Value == nil {
			switch w.Op {
			case "=":
				w.Op = "null"
			case "!=":
				w.Op = "not_null"
			default:
				return bad("%s %s needs a value", w.Column, w.Op)
			}
		}
		lq.Where = append(lq.Where, condition{w.Column, w.Op, w.Value})
	}
	if q.Sort == "" {
		q.Sort = q.Order
	}
	if q.Sort != "" {
		if err := asked("a sort by", strings.TrimPrefix(q.Sort, "-")); err != nil {
			return RowSet{}, err
		}
		lq.Order = q.Sort
	}
	page, err := res.list(r, res, lq, table, meta)
	if err != nil {
		return RowSet{}, err
	}
	return p.rowSet(r, res, table, page.Data, page.Total, q.Text)
}

// Record reads one record's page for a plugin, as the signed-in user may
// see it: the columns of the resource's Detail (its Table, without one), by
// the same rules as Rows. Text is filled, and Total is 1. An id the user
// cannot open is ErrNoRecord.
func Record(r *web.Request, slug, id string) (RowSet, error) {
	p, res, err := panelResource(r, slug)
	if err != nil {
		return RowSet{}, err
	}
	table := slices.DeleteFunc(detailFor(r, res), func(c def.Column) bool { return c.Type == "section" })
	values, err := res.find(r, res, id, columnNames(table))
	if err != nil {
		return RowSet{}, err
	}
	return p.rowSet(r, res, table, []map[string]any{values}, 1, true)
}

// panelResource is the panel that serves r and its resource with this slug.
func panelResource(r *web.Request, slug string) (*Panel, Resource, error) {
	p, ok := r.Context().Value(panelKey{}).(*Panel)
	if !ok {
		return nil, nil, errors.New("admin: a resource's records are read in a request the panel serves")
	}
	res, ok := p.bySlug[slug]
	if !ok {
		return nil, nil, ErrNoResource
	}
	return p, res, nil
}

// rowSet makes rows ready for a plugin: labels, one language of a
// Translatable, clean rich text and, when asked for, the text of it all.
func (p *Panel) rowSet(r *web.Request, res Resource, table []def.Column, rows []map[string]any, total int, text bool) (RowSet, error) {
	labels, err := p.relationLabels(r, res, table, rows)
	if err != nil {
		return RowSet{}, err
	}
	for _, name := range translatableNames(formOf(res)) {
		for _, row := range rows {
			if v, ok := row[name]; ok && deref(v) != nil {
				row[name] = Translation(v, p.cfg.ContentLocales...)
			}
		}
	}
	cleanRichColumns(table, rows)
	table = labelled(r, table)
	set := RowSet{Data: rows, Labels: labels, Total: total, Columns: columnInfos(table)}
	if text {
		if set.Text, err = p.rowTexts(r, res, table, rows, labels); err != nil {
			return RowSet{}, err
		}
	}
	return set, nil
}

// rowTexts writes rows as the export does, value by value.
func (p *Panel) rowTexts(r *web.Request, res Resource, table []def.Column, rows []map[string]any, labels map[string]map[string]string) ([]map[string]string, error) {
	var dateOnly map[string]bool
	if slices.ContainsFunc(table, func(c def.Column) bool { return c.Type == "date" }) {
		var err error
		if dateOnly, err = lg.DateColumns(r, res.tableName(r)); err != nil {
			return nil, err
		}
	}
	zone, subs := viewerZone(r), repeaterFields(res)
	table = exportColumns(table, "")
	out := make([]map[string]string, len(rows))
	for i, row := range rows {
		row = maps.Clone(row)
		out[i] = map[string]string{"id": fmt.Sprint(deref(row["id"]))}
		for _, c := range table {
			if c.Type == "date" {
				row[c.Name] = localTime(row[c.Name], zone, dateOnly[c.Name])
			}
		}
		for j, s := range exportRow(table, row, labels, subs) {
			out[i][table[j].Name] = s
		}
	}
	return out, nil
}

// labelled is table with every column's label, in the user's language.
func labelled(r *web.Request, table []def.Column) []def.Column {
	table = slices.Clone(table)
	for i := range table {
		if table[i].Label == "" {
			table[i].Label = def.Humanize(table[i].Name)
		}
	}
	return sayAll(r, table, sayColumn)
}

// columnInfos describes labelled columns to a plugin.
func columnInfos(table []def.Column) []ColumnInfo {
	out := make([]ColumnInfo, 0, len(table))
	for _, c := range table {
		out = append(out, ColumnInfo{Name: c.Name, Label: c.Label, Type: c.Type, Currency: c.Currency, Resource: c.Resource, Values: c.Map})
	}
	return out
}

// About is what a plugin may tell a user of a resource: its label, whether
// they may create one, the fields its form lets them fill (a new record's
// form takes ?field=value for each), and the list columns they may see,
// which Rows reads.
type About struct {
	Label   string
	Create  bool
	Fields  []string
	Columns []ColumnInfo
}

// AboutResource describes a resource to the signed-in user, for a plugin
// that links to it: false when the panel has no such resource or the user
// may not view it.
func AboutResource(r *web.Request, slug string) (About, bool) {
	_, res, err := panelResource(r, slug)
	if err != nil || res.permits(r, res, OpView) != nil {
		return About{}, false
	}
	about := About{Label: res.Meta().Label, Columns: columnInfos(labelled(r, tableFor(r, res)))}
	say(r, &about.Label)
	if res.permits(r, res, OpCreate) == nil {
		for _, f := range formFor(r, res) {
			about.Fields = append(about.Fields, fieldDef(f).Name)
		}
		about.Create = len(about.Fields) > 0
	}
	return about, true
}
