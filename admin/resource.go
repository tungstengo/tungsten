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
	list(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta) (listPage, error)
	find(r *web.Request, self Resource, key string, columns []string) (map[string]any, error)
	create(r *web.Request, self Resource, values map[string]any) (any, error)
	update(r *web.Request, self Resource, key string, values map[string]any) error
	remove(r *web.Request, self Resource, key string) error
	summarize(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta) (map[string]map[string]float64, error)
	restore(r *web.Request, self Resource, key string) error
	forceRemove(r *web.Request, self Resource, key string) error
	authorize(r *web.Request, self Resource, op Op, key string) error
	permits(r *web.Request, self Resource, op Op) error
	options(r *web.Request, self Resource, display, search string, ids []string, limit int) ([]field.Option, error)
	exists(r *web.Request, self Resource, key string) (bool, error)
	byLabel(r *web.Request, self Resource, display, label string) ([]field.Option, error)
	lockedVersion(r *web.Request, self Resource, key string) (string, error)
	modelType() reflect.Type
	tableName(ctx context.Context) string
	rowScoped(self Resource) bool
	typedMethods() []optionalMethod
	countWhere(r *web.Request, self Resource, q listQuery) (int, error)
	scopedSQL(r *web.Request, self Resource, q listQuery) (string, []any, error)
	scopedIDs(r *web.Request, self Resource, q listQuery) (*db.Query, error)
	sortedIDs(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta, limit int) ([]any, error)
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
	// Icon is a Lucide icon name for the menu, e.g. "building".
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
}

// condition is one validated filter or tab rule: column op value, where op
// is "=", "!=", ">=", "<", "<=", "like" (contains, any case), "null" or
// "not_null".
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
}

func (b Base[T]) list(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta) (listPage, error) {
	query, unordered, sort, err := b.sorted(r, self, q, table, meta)
	if err != nil {
		return listPage{}, err
	}
	var zero T
	names := columnNames(table)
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

	total, err := b.count(r, self, unordered)
	if err != nil {
		return listPage{}, fmt.Errorf("counting: %w", err)
	}
	page, per := max(q.Page, 1), max(q.PerPage, 1)
	out := listPage{Data: []map[string]any{}, CurrentPage: page, LastPage: max(1, (total+per-1)/per), PerPage: per, Total: total, Sort: sort}

	// The page's ids first, then its rows: a deep page or a sort on an
	// unindexed column then orders ids alone, not whole rows with their
	// long text, which is what made the last page of a large table slow.
	ids, err := query.Limit(per).Offset((page - 1) * per).Pluck[any](r, "id")
	if err != nil || len(ids) == 0 {
		return out, err
	}
	out.Data, err = b.rowsByID(r, self, ids, names)
	return out, err
}

// sortedIDs lists the ids of every row a list query matches, in the list's
// order, at most limit of them: an export reads its rows by these.
func (b Base[T]) sortedIDs(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta, limit int) ([]any, error) {
	var zero T
	if !lg.HasColumn(reflect.TypeOf(zero), "id") {
		return nil, fmt.Errorf("admin: %s has no id column to export by", self.Meta().Slug)
	}
	query, _, _, err := b.sorted(r, self, q, table, meta)
	if err != nil {
		return nil, err
	}
	return query.Limit(limit).Pluck[any](r, "id")
}

// rowsByID reads the rows with the given ids, already checked to be in
// scope, in the order of ids.
func (b Base[T]) rowsByID(r *web.Request, _ Resource, ids []any, names []string) ([]map[string]any, error) {
	rows, err := model.Query[T]().WhereIn("id", ids).Get(r)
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
func (b Base[T]) sorted(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta) (query, unordered *model.Builder[T], sort string, err error) {
	if err := b.can(r, self, OpView, nil); err != nil {
		return nil, nil, "", err
	}
	query, err = b.filtered(r, self, q, table, meta)
	if err != nil {
		return nil, nil, "", err
	}

	sort = q.Sort
	if sort == "" {
		sort = meta.DefaultSort
	}
	unordered = query
	col, desc := strings.CutPrefix(sort, "-")
	// The default sort column orders the list even when it is not shown;
	// asked for by name, it must be a sortable column this user sees.
	if !sortable(table, col) && (q.Sort != "" || col != meta.defaultSortColumn()) {
		col, desc, sort = "", false, ""
	}
	if q.Order != "" {
		sort = q.Order
		col, desc = strings.CutPrefix(q.Order, "-")
	}
	if col != "" {
		if desc {
			query = query.OrderByDesc(col)
		} else {
			query = query.OrderBy(col)
		}
	}
	// A unique tie-breaker keeps rows on the same page between requests.
	// It runs the same way as the sort, so an index on the sort column
	// (which holds the id too) serves both, instead of a sort of the table.
	var zero T
	if col != "id" && lg.HasColumn(reflect.TypeOf(zero), "id") {
		if desc {
			query = query.OrderByDesc("id")
		} else {
			query = query.OrderBy("id")
		}
	}
	return query, unordered, sort, nil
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
	query, err := b.filtered(r, self, q, nil, self.Meta())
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

func sortable(table []column.Spec, name string) bool {
	for _, c := range table {
		if c.Name == name && c.Sortable {
			return true
		}
	}
	return false
}

func searchColumns(table []column.Spec, meta Meta) []string {
	cols := append([]string{}, meta.Search...)
	for _, c := range table {
		if c.Searchable && !slices.Contains(cols, c.Name) {
			cols = append(cols, c.Name)
		}
	}
	return cols
}

// columnNames lists the table's columns plus id, which rows need for links.
func columnNames(table []column.Spec) []string {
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
func (b Base[T]) filtered(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta) (*model.Builder[T], error) {
	query := b.scoped(r, self)
	if q.Trashed {
		query = b.trashed(r, self)
	}

	for _, c := range q.Where {
		switch c.Op {
		case "=":
			query = query.WhereEq(c.Column, c.Value)
		case ">=":
			query = query.WhereGe(c.Column, c.Value)
		case "<":
			query = query.WhereLt(c.Column, c.Value)
		case "<=":
			query = query.WhereLe(c.Column, c.Value)
		case "!=":
			query = query.WhereNe(c.Column, c.Value)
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
			sql, args := lg.TaggedWith(r, id, self.Meta().Slug, tagType(r, v.Shared), v.Slug)
			query = query.WhereRaw(sql, args...)
		case "like":
			query = query.WhereRaw(lg.Contains(r, c.Column, fmt.Sprint(c.Value)))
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
		cols := searchColumns(table, meta)
		if len(cols) > 0 {
			query = query.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
				for _, c := range cols {
					g = g.OrWhereRaw(lg.Contains(r, c, term))
				}
				return g
			})
		}
	}

	return query, nil
}

// summarize computes the table's Sum and Avg columns over every row the list
// would show, across all pages: same scope, filters, tab and search.
func (b Base[T]) summarize(r *web.Request, self Resource, q listQuery, table []column.Spec, meta Meta) (map[string]map[string]float64, error) {
	var out map[string]map[string]float64
	for _, c := range table {
		for _, fn := range c.Summary {
			query, err := b.filtered(r, self, q, table, meta)
			if err != nil {
				return nil, err
			}
			if fn != column.Sum && fn != column.Avg {
				continue
			}
			sql, args, err := query.ToSQL(r)
			if err != nil {
				return nil, err
			}
			v, err := remembered(r, self.Meta().Slug, fn+":"+c.Name, sql, args, func() (*float64, error) {
				if fn == column.Sum {
					return query.Sum[*float64](r, c.Name)
				}
				return query.Avg[*float64](r, c.Name)
			})
			if err != nil {
				return nil, fmt.Errorf("summarizing %s: %w", c.Name, err)
			}
			if v == nil {
				continue // no rows
			}
			if out == nil {
				out = map[string]map[string]float64{}
			}
			if out[c.Name] == nil {
				out[c.Name] = map[string]float64{}
			}
			out[c.Name][fn] = *v
		}
	}
	return out, nil
}
