package admin

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Resource describes one model's screens. Embed Base[T] for the model and
// implement Meta and Table:
//
//	type Companies struct{ admin.Base[models.Company] }
//
//	func (Companies) Meta() admin.Meta { return admin.Meta{Slug: "companies", Label: "Companies"} }
//	func (Companies) Table() []column.Column { return []column.Column{column.Text("name").Sortable()} }
type Resource interface {
	Meta() Meta
	Table() []column.Column

	// The rest is provided by Base[T]. Each takes the outer resource as
	// self, so Base can find its optional Query and Can methods.
	list(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta) (listPage, error)
	find(r *web.Request, self Resource, key string, columns []string) (map[string]any, error)
	create(r *web.Request, self Resource, values map[string]any) (any, error)
	update(r *web.Request, self Resource, key string, values map[string]any) error
	remove(r *web.Request, self Resource, key string) error
	summarize(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta, matched []any) (map[string]map[string]float64, error)
	restore(r *web.Request, self Resource, key string) error
	forceRemove(r *web.Request, self Resource, key string) error
	authorize(r *web.Request, self Resource, op Op, key string) error
	authorized(r *web.Request, self Resource, op Op, key string) (any, error)
	permits(r *web.Request, self Resource, op Op) error
	options(r *web.Request, self Resource, display, search string, ids []string, limit int) ([]field.Option, error)
	namedLike(r *web.Request, self Resource, display, term string) (*db.Query, bool)
	exists(r *web.Request, self Resource, key string) (bool, error)
	readable(r *web.Request, self Resource, key string, columns []string) (map[string]any, error)
	stored(r *web.Request, key string) (bool, error)
	byLabel(r *web.Request, self Resource, display, label string) ([]field.Option, error)
	lockedVersion(r *web.Request, self Resource, key string) (string, error)
	touch(r *web.Request, key, was string) error
	modelType() reflect.Type
	tableName(ctx context.Context) string
	rowScoped(self Resource) bool
	trashedUser(r *web.Request, self Resource) bool
	typedMethods() []optionalMethod
	countWhere(r *web.Request, self Resource, q listQuery) (int, error)
	scopedSQL(r *web.Request, self Resource, q listQuery) (string, []any, error)
	scopedIDs(r *web.Request, self Resource, q listQuery) (*db.Query, error)
	sortedIDs(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta, limit int) ([]any, error)
	rowsByID(r *web.Request, self Resource, ids []any, names []string) ([]map[string]any, error)
}

// Meta names a resource and sets its list defaults.
type Meta struct {
	// Slug is the resource's URL segment, e.g. "companies".
	Slug string
	// Label is the menu and page title, e.g. "Companies".
	Label string
	// Singular names one record, for "New company"; e.g. "company".
	Singular string
	// Icon is the menu icon, e.g. "building": one of the names the docs list
	// (https://tungstengo.com/docs/resources/#icons). Another shows a circle.
	Icon string
	// Group puts the resource under a heading in the menu, e.g. "Directory";
	// resources without one come first.
	Group string
	// Search lists columns the search box matches, in addition to columns
	// marked Searchable.
	Search []string
	// DefaultSort is a column to sort by when the user picks none; prefix
	// it with "-" for descending, e.g. "-created_at".
	DefaultSort string
	// SoftDeletes moves deleted records to a trash, where they can be
	// restored or deleted for good, by setting a nullable deleted_at
	// column (schema's SoftDeletes) instead of removing the row. Records
	// in the trash are left out of everything else: lists, pickers,
	// counts and record pages.
	SoftDeletes bool
	// Deletable offers Delete on a resource without a Form, such as a log
	// or the messages a site's visitors send, which is read-only otherwise.
	// Can and roles are asked as anywhere. With a Form, Delete is there
	// already.
	Deletable bool
	// Import adds CSV import to the list: rows go through the form's rules
	// and the resource's Can, all or nothing. Users need create permission.
	Import bool
}

// Base does a resource's database work through model.Query[T]: listing,
// searching, sorting and paginating. T is the model struct.
type Base[T any] struct{}

type listQuery struct {
	Page    int
	PerPage int
	Sort    string // column, "-" prefix for descending
	Search  string
	Where   []condition
	// Trashed lists a SoftDeletes resource's trash instead of its records.
	Trashed bool
	// Order is a sort the server picked (not the user), applied even if the
	// column is not Sortable, e.g. the dashboard's "-created_at".
	Order string
	// Also are columns to read besides the table's, such as those the
	// actions' When rules need.
	Also []string
	// SearchIn is the table a search looks in, when only some of its
	// columns are read (Rows); nil for the table itself.
	SearchIn []def.Column
}

// condition is one validated filter or tab rule: column op value, where op
// is "=", "!=", ">", ">=", "<", "<=", "like" (contains, any case), "null"
// or "not_null".
type condition struct {
	Column string
	Op     string
	Value  any
}

type listPage struct {
	Data        []map[string]any `json:"data"`
	CurrentPage int              `json:"current_page"`
	LastPage    int              `json:"last_page"`
	PerPage     int              `json:"per_page"`
	Total       int              `json:"total"`
	Sort        string           `json:"sort"`
	// Labels holds Relation columns' display values: column → id → label.
	Labels map[string]map[string]string `json:"labels,omitempty"`
	// Summary holds the Sum and Avg of summarized columns over all pages:
	// column → "sum" | "avg" → value.
	Summary map[string]map[string]float64 `json:"summary,omitempty"`

	// matched holds the ids of every row a text search found, when they are
	// few enough to have been read (fewMatches); nil when they were not.
	matched []any
}

func (b Base[T]) list(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta) (listPage, error) {
	query, unordered, sort, err := b.sorted(r, self, q, table, meta)
	if err != nil {
		return listPage{}, err
	}
	var zero T
	names := columnNames(table)
	for _, c := range q.Also {
		if !slices.Contains(names, c) {
			names = append(names, c)
		}
	}
	if !lg.HasColumn(reflect.TypeOf(zero), "id") {
		page, err := query.Paginate(r, pagination.Page{Number: q.Page, Size: q.PerPage})
		if err != nil {
			return listPage{}, fmt.Errorf("listing: %w", err)
		}
		out := listPage{CurrentPage: page.CurrentPage(), LastPage: page.LastPage(), PerPage: page.PerPage(), Total: page.Total(), Sort: sort}
		for _, item := range page.Items() {
			out.Data = append(out.Data, lg.Values(item, names))
		}
		return out, nil
	}

	page, per := max(q.Page, 1), max(q.PerPage, 1)
	var total int
	few, ok, err := b.fewMatches(r, self, q, unordered)
	if err != nil {
		return listPage{}, fmt.Errorf("searching: %w", err)
	}
	if ok {
		if total = len(few); total == 0 {
			return listPage{Data: []map[string]any{}, CurrentPage: page, LastPage: 1, PerPage: per, Sort: sort, matched: []any{}}, nil
		}
		query, _ = b.ordered(r, model.Query[T]().WhereIn("id", few), q, table, meta)
	} else if total, err = b.count(r, self, unordered); err != nil {
		return listPage{}, fmt.Errorf("counting: %w", err)
	}
	out := listPage{Data: []map[string]any{}, CurrentPage: page, LastPage: max(1, (total+per-1)/per), PerPage: per, Total: total, Sort: sort, matched: few}

	// The page's ids first, then its rows: a deep page or a sort on an
	// unindexed column then orders ids alone, not whole rows with their
	// long text, which is what made the last page of a large table slow.
	ids, err := pluckIDs(r, query.Limit(per).Offset((page-1)*per))
	if err != nil {
		return out, err
	}
	if !ok {
		out.Total = totalSeen(out.Total, page, per, len(ids))
		out.LastPage = max(1, (out.Total+per-1)/per)
	}
	if len(ids) == 0 {
		return out, nil
	}
	out.Data, err = b.rowsByID(r, self, ids, names)
	return out, err
}

// totalSeen squares a remembered count with the page just read: the count
// may be up to countTTL old, and a table written often (a log) must not show
// "1 record" over two rows. The page's rows are a floor, and a page that is
// not full ends the list, so it gives the total itself. A page past the end
// says nothing, but page one empty means none.
func totalSeen(total, page, per, got int) int {
	seen := (page-1)*per + got
	switch {
	case got == 0 && page > 1:
		return total
	case got < per:
		return seen
	}
	return max(total, seen)
}

// sortedIDs lists the ids of every row a list query matches, in the list's
// order, at most limit of them: an export reads its rows by these.
func (b Base[T]) sortedIDs(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta, limit int) ([]any, error) {
	var zero T
	if !lg.HasColumn(reflect.TypeOf(zero), "id") {
		return nil, fmt.Errorf("admin: %s has no id column to export by", self.Meta().Slug)
	}
	query, _, _, err := b.sorted(r, self, q, table, meta)
	if err != nil {
		return nil, err
	}
	return pluckIDs(r, query.Limit(limit))
}

// rowsByID reads the rows with the given ids, in the order of ids. The
// resource's Query and the tenant apply again: an export reads its ids at the
// start and its rows as it goes, and one that has left the user's scope
// since, with whatever it holds now, is left out.
func (b Base[T]) rowsByID(r *web.Request, self Resource, ids []any, names []string) ([]map[string]any, error) {
	rows, err := b.queried(r, self).WhereIn("id", ids).Get(r)
	if err != nil {
		return nil, fmt.Errorf("listing: %w", err)
	}
	byID := make(map[string]map[string]any, len(rows))
	for i := range rows {
		values := lg.Values(&rows[i], names)
		byID[fmt.Sprint(values["id"])] = values
	}
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		if v, ok := byID[fmt.Sprint(id)]; ok {
			out = append(out, v)
		}
	}
	return out, nil
}

// sorted is the list query with its order: the requested sort if the user
// may sort by it, else the resource's default, then the id as tie-breaker
// so rows keep their page between requests. unordered is the same query
// before ordering, for counting.
func (b Base[T]) sorted(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta) (query, unordered *model.Builder[T], sort string, err error) {
	if err := b.can(r, self, OpView, nil); err != nil {
		return nil, nil, "", err
	}
	query, err = b.filtered(r, self, q, table, meta)
	if err != nil {
		return nil, nil, "", err
	}

	unordered = query
	query, sort = b.ordered(r, unordered, q, table, meta)
	return query, unordered, sort, nil
}

// ordered puts a list query in the order sorted describes, and names it.
func (b Base[T]) ordered(ctx context.Context, query *model.Builder[T], q listQuery, table []def.Column, meta Meta) (*model.Builder[T], string) {
	sort := q.Sort
	col, desc := strings.CutPrefix(sort, "-")
	// Asked for by name, it must be a sortable column this user sees. The
	// default orders the list even when its column is not shown.
	if !sortable(table, col) {
		sort = meta.DefaultSort
		col, desc = strings.CutPrefix(sort, "-")
	}
	if q.Order != "" {
		sort = q.Order
		col, desc = strings.CutPrefix(q.Order, "-")
	}
	var zero T
	if col != "" {
		// Text sorts as people read it: "Camry" before "CX-5".
		if term, ok := lg.OrderText(ctx, col, desc); ok && lg.IsText(reflect.TypeOf(zero), col) {
			query = query.OrderByRaw(term)
		} else if desc {
			query = query.OrderByDesc(col)
		} else {
			query = query.OrderBy(col)
		}
	}
	// A unique tie-breaker keeps rows on the same page between requests.
	// It runs the same way as the sort, so an index on the sort column
	// (which holds the id too) serves both, instead of a sort of the table.
	if col != "id" && lg.HasColumn(reflect.TypeOf(zero), "id") {
		if desc {
			query = query.OrderByDesc("id")
		} else {
			query = query.OrderBy("id")
		}
	}
	return query, sort
}

// fewLimit is how many matches of a text search are read at once, without
// an order, before it is treated as one with many.
const fewLimit = 1000

// fewMatches returns the ids of every row a text search matches when they
// are at most fewLimit, and whether they are.
//
// A database cannot tell how many rows hold a text. Asked for the first 25
// in the list's order, it expects to meet them soon and walks the order's
// index, reading each row: for a search that finds three rows, or none,
// that is the whole table in the slowest way. Without an order it reads the
// table once, or a text index if there is one, and these ids are then also
// the count. A search that matches many stops early at fewLimit.
func (b Base[T]) fewMatches(r *web.Request, self Resource, q listQuery, unordered *model.Builder[T]) ([]any, bool, error) {
	if !searchesText(q) {
		return nil, false, nil
	}
	query := unordered.Limit(fewLimit + 1)
	if lg.CountsBeforeLimit(r) {
		n, err := b.count(r, self, unordered)
		if err != nil || n > fewLimit {
			return nil, false, err
		}
		query = unordered
	}
	ids, err := pluckIDs(r, query)
	// A scope whose join repeats a row is left to the query itself.
	if err != nil || len(ids) > fewLimit || repeats(ids) {
		return nil, false, err
	}
	return ids, true, nil
}

// pluckIDs reads a query's ids. MySQL gives a text one, such as a UUID, as
// its bytes, which name no row when written out.
func pluckIDs[T any](ctx context.Context, q *model.Builder[T]) ([]any, error) {
	ids, err := q.Pluck[any](ctx, "id")
	for i, id := range ids {
		ids[i] = idOf(id)
	}
	return ids, err
}

// idOf is an id read without its type, a text one as text.
func idOf(id any) any {
	if b, ok := id.([]byte); ok {
		return string(b)
	}
	return deref(id)
}

// repeats reports whether an id is in the list twice.
func repeats(ids []any) bool {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		seen[fmt.Sprint(id)] = true
	}
	return len(seen) < len(ids)
}

// searchesText reports whether the query looks for text inside a column.
func searchesText(q listQuery) bool {
	return strings.TrimSpace(q.Search) != "" ||
		slices.ContainsFunc(q.Where, func(c condition) bool { return c.Op == "like" })
}

// count is how many rows a filtered query matches, kept for a short while
// (querycache.go).
func (b Base[T]) count(r *web.Request, self Resource, query *model.Builder[T]) (int, error) {
	sql, args, err := query.ToSQL(r)
	if err != nil {
		return 0, err
	}
	return remembered(r, self.Meta().Slug, "count", sql, args, func() (int, error) { return query.Count(r) })
}

// countWhere counts the rows a list query (filters, tab, trash) matches,
// without reading any of them: the tab badges.
func (b Base[T]) countWhere(r *web.Request, self Resource, q listQuery) (int, error) {
	if err := b.can(r, self, OpView, nil); err != nil {
		return 0, err
	}
	query, err := b.filtered(r, self, q, nil, self.Meta())
	if err != nil {
		return 0, err
	}
	return b.count(r, self, query)
}

// scopedSQL is the SQL of the rows a list query (scope, tenant, tab)
// matches, for the user's dashboards to aggregate over as a subquery: the
// same rows the list shows, never more.
func (b Base[T]) scopedSQL(r *web.Request, self Resource, q listQuery) (string, []any, error) {
	if err := b.can(r, self, OpView, nil); err != nil {
		return "", nil, err
	}
	query, err := b.filtered(r, self, q, nil, metaFor(r, self))
	if err != nil {
		return "", nil, err
	}
	return query.ToSQL(r)
}

// scopedIDs is a subquery of the ids of the rows a list query matches, the
// same rows scopedSQL selects. Being a query, not SQL text, it goes inside
// another query with its bindings numbered for the database.
func (b Base[T]) scopedIDs(r *web.Request, self Resource, q listQuery) (*db.Query, error) {
	if err := b.can(r, self, OpView, nil); err != nil {
		return nil, err
	}
	query, err := b.filtered(r, self, q, nil, self.Meta())
	if err != nil {
		return nil, err
	}
	return query.Select("id"), nil
}

func (m Meta) defaultSortColumn() string {
	return strings.TrimPrefix(m.DefaultSort, "-")
}

func sortable(table []def.Column, name string) bool {
	for _, c := range table {
		if c.Name == name && c.Sortable {
			return true
		}
	}
	return false
}

func searchColumns(table []def.Column, meta Meta) []string {
	cols := append([]string{}, meta.Search...)
	for _, c := range table {
		if c.Searchable && !slices.Contains(cols, c.Name) {
			cols = append(cols, c.Name)
		}
	}
	return cols
}

// relatedMatches gives, for each searchable BelongsTo column, the ids of
// the related records whose shown name holds term: a reservation is found
// by its guest's name. Only records the user may see in that resource
// count, by its own Query and Can; one the user may not open matches
// nothing (a nil entry).
func relatedMatches(r *web.Request, table []def.Column, term string) map[string]*db.Query {
	p, _ := r.Context().Value(panelKey{}).(*Panel)
	out := map[string]*db.Query{}
	for _, c := range table {
		if c.Type != "relation" || !c.Searchable {
			continue
		}
		out[c.Name] = nil
		if related, ok := p.relatedFor(c.Resource); ok {
			if ids, ok := related.namedLike(r, related, c.Display, term); ok {
				out[c.Name] = ids
			}
		}
	}
	return out
}

// namedLike is the ids of the records whose shown name holds term, by the
// same rules as the labels a list shows: none if the user may not view the
// resource, and none by a name column hidden from them.
func (b Base[T]) namedLike(r *web.Request, self Resource, display, term string) (*db.Query, bool) {
	display = displayColumn(b.modelType(), display)
	if !lg.HasColumn(b.modelType(), display) || slices.Contains(hiddenValues(r, self), display) {
		return nil, false
	}
	ids, err := b.scopedIDs(r, self, listQuery{Where: []condition{{Column: display, Op: "like", Value: term}}})
	return ids, err == nil
}

// relatedFor finds a registered resource by slug; a nil panel has none.
func (p *Panel) relatedFor(slug string) (Resource, bool) {
	if p == nil {
		return nil, false
	}
	res, ok := p.bySlug[slug]
	return res, ok
}

// columnNames lists the table's columns plus id, which rows need for links.
func columnNames(table []def.Column) []string {
	names := []string{"id"}
	for _, c := range table {
		if c.Type != "section" && !slices.Contains(names, c.Name) {
			names = append(names, c.Name)
		}
	}
	return names
}

// filtered is the list's query before sorting and paging: the resource's
// scope (or its trash), the filter and tab conditions and the search.
func (b Base[T]) filtered(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta) (*model.Builder[T], error) {
	query := b.scoped(r, self)
	if q.Trashed {
		query = b.trashed(r, self)
	}

	for _, c := range q.Where {
		if n, ok := c.Value.(int64); ok {
			c.Value = lg.Whole(r, n)
		}
		switch c.Op {
		case "=":
			query = query.WhereEq(c.Column, c.Value)
		case ">":
			query = query.WhereGt(c.Column, c.Value)
		case ">=":
			query = query.WhereGe(c.Column, c.Value)
		case "<":
			query = query.WhereLt(c.Column, c.Value)
		case "<=":
			query = query.WhereLe(c.Column, c.Value)
		case "!=":
			if c.Value == "" {
				query = query.WhereNe(c.Column, c.Value)
				continue
			}
			// SQL's <> leaves out the rows without a value.
			query = query.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
				return g.WhereNe(c.Column, c.Value).OrWhereGroup(func(h *model.Builder[T]) *model.Builder[T] { return h.WhereNull(c.Column) })
			})
		case taggedOp:
			v, ok := c.Value.(tagFilterValue)
			if !ok {
				return nil, fmt.Errorf("admin: tag filter %s has no tag", c.Column)
			}
			// The id is the table's own, should the scope join another.
			id := "id"
			if table := lg.Table[T](r); table != "" {
				id = table + ".id"
			}
			tag, ok, err := findTag(r, db.Table(tagsTable), tagType(r, v.Shared), v.Name)
			if err != nil {
				return nil, err
			}
			if !ok {
				query = query.WhereRaw("1 = 0")
				continue
			}
			sql, args := lg.TaggedWith(r, id, self.Meta().Slug, tag.ID)
			query = query.WhereRaw(sql, args...)
		case "like":
			sql, args := lg.Contains(r, c.Column, fmt.Sprint(c.Value))
			if slices.Contains(translatableNames(formOf(self)), c.Column) {
				sql, args = lg.ContainsTranslated(r, c.Column, fmt.Sprint(c.Value), contentLocalesOf(r))
			}
			query = query.WhereRaw(sql, args...)
		case noneOp:
			query = query.WhereRaw("1 = 0")
		case "null":
			query = query.WhereNull(c.Column)
		case "not_null":
			query = query.WhereNotNull(c.Column)
		default:
			return nil, fmt.Errorf("admin: unknown filter operator %q", c.Op)
		}
	}

	if term := strings.TrimSpace(q.Search); term != "" {
		if q.SearchIn != nil {
			table = q.SearchIn
		}
		cols := searchColumns(table, meta)
		if len(cols) > 0 {
			translated := map[string]bool{}
			for _, name := range translatableNames(formOf(self)) {
				translated[name] = true
			}
			locales := contentLocalesOf(r)
			related := relatedMatches(r, table, term)
			query = query.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
				for _, c := range cols {
					if sub, ok := related[c]; ok {
						if sub != nil {
							g = g.OrWhereGroup(func(h *model.Builder[T]) *model.Builder[T] { return h.WhereIn(c, sub) })
						}
						continue
					}
					if translated[c] {
						sql, args := lg.ContainsTranslated(r, c, term, locales)
						g = g.OrWhereRaw(sql, args...)
						continue
					}
					sql, args := lg.Contains(r, c, term)
					g = g.OrWhereRaw(sql, args...)
				}
				return g
			})
		}
	}

	return query, nil
}

// summarize computes the table's Sum and Avg columns over every row the list
// would show, across all pages: same scope, filters, tab and search. One
// query answers them all, since each reads every one of those rows. matched
// are the rows' ids when the list already has them, else nil.
func (b Base[T]) summarize(r *web.Request, self Resource, q listQuery, table []def.Column, meta Meta, matched []any) (map[string]map[string]float64, error) {
	var totals []lg.Total
	for _, c := range table {
		for _, fn := range c.Summary {
			// The values column.Sum and column.Avg write into Summary.
			if fn == "sum" || fn == "avg" {
				totals = append(totals, lg.Total{Func: fn, Column: c.Name})
			}
		}
	}
	if len(totals) == 0 {
		return nil, nil
	}
	query, err := b.filtered(r, self, q, table, meta)
	if err != nil {
		return nil, err
	}
	if matched != nil {
		query = model.Query[T]().WhereIn("id", matched)
	}
	sql, args, err := lg.Totals(r, query, totals)
	if err != nil {
		return nil, err
	}
	values, err := remembered(r, self.Meta().Slug, "totals", sql, args, func() ([]*float64, error) {
		return lg.RunTotals(r, sql, args, len(totals))
	})
	if err != nil {
		return nil, fmt.Errorf("summarizing %s: %w", self.Meta().Slug, err)
	}
	var out map[string]map[string]float64
	for i, t := range totals {
		if values[i] == nil {
			continue // no rows
		}
		if out == nil {
			out = map[string]map[string]float64{}
		}
		if out[t.Column] == nil {
			out[t.Column] = map[string]float64{}
		}
		out[t.Column][t.Func] = *values[i]
	}
	return out, nil
}
