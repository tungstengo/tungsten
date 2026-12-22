package admin

import (
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// RowsQuery asks Rows for some of a resource's records.
type RowsQuery struct {
	// Columns are the columns to read. Each must be one of the resource's
	// list columns that the user may see; "id" is always read.
	Columns []string
	// Where narrows the records; each column must be one of Columns.
	Where []Where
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
}

// Where is one condition of a RowsQuery: Column Op Value, where Op is "=",
// "!=", ">=", "<" or "<=".
type Where struct {
	Column string
	Op     string
	Value  any
}

// RowSet is what Rows returns: the records, and for each BelongsTo column
// the text its list shows for each id (column → id → text).
type RowSet struct {
	Data   []map[string]any
	Labels map[string]map[string]string
}

// MaxRows is the most records one Rows call returns.
const MaxRows = 1000

// Rows reads a resource's records for a plugin that shows them another way,
// such as a calendar or a map, as the signed-in user may see them in its
// list: the roles, the resource's Can and Query, the tenant and VisibleTo
// all apply, and a column the user may not see cannot be read or filtered
// on. A resource that is not there, or that the user may not view, is
// refused with an error that auth.Deny-aware callers answer with 403.
//
//	set, err := admin.Rows(r, "reservations", admin.RowsQuery{
//		Columns: []string{"arrival", "departure", "guest_id"},
//		Where:   []admin.Where{{Column: "arrival", Op: "<", Value: until}, {Column: "departure", Op: ">=", Value: from}},
//		Sort:    "arrival",
//	})
func Rows(r *web.Request, slug string, q RowsQuery) (RowSet, error) {
	p, ok := r.Context().Value(panelKey{}).(*Panel)
	if !ok {
		return RowSet{}, errors.New("admin: Rows needs a request the panel serves")
	}
	res, ok := p.bySlug[slug]
	if !ok {
		return RowSet{}, ErrNoResource
	}
	if err := res.permits(r, res, OpView); err != nil {
		return RowSet{}, err
	}
	all := tableFor(r, res)
	var table = all[:0:0]
	for _, name := range q.Columns {
		if name == "id" {
			continue
		}
		i := slices.IndexFunc(all, func(c def.Column) bool { return c.Name == name })
		if i < 0 {
			return RowSet{}, fmt.Errorf("admin: Rows: %s has no list column %q this user may see", slug, name)
		}
		table = append(table, all[i])
	}
	lq := listQuery{Page: 1, PerPage: MaxRows}
	if q.Limit > 0 && q.Limit < MaxRows {
		lq.PerPage = q.Limit
	}
	for _, w := range q.Where {
		if !slices.Contains(q.Columns, w.Column) && w.Column != "id" {
			return RowSet{}, fmt.Errorf("admin: Rows: a condition on %q, which is not one of Columns", w.Column)
		}
		switch w.Op {
		case "=", "!=", ">=", "<", "<=":
		default:
			return RowSet{}, fmt.Errorf("admin: Rows: unknown operator %q", w.Op)
		}
		lq.Where = append(lq.Where, condition(w))
	}
	if q.Sort == "" {
		q.Sort = q.Order
	}
	if q.Sort != "" {
		col := q.Sort
		if col[0] == '-' {
			col = col[1:]
		}
		if !slices.Contains(q.Columns, col) && col != "id" {
			return RowSet{}, fmt.Errorf("admin: Rows: a sort by %q, which is not one of Columns", col)
		}
		lq.Order = q.Sort
	}
	page, err := res.list(r, res, lq, table, metaFor(r, res))
	if err != nil {
		return RowSet{}, err
	}
	labels, err := p.relationLabels(r, res, table, page.Data)
	if err != nil {
		return RowSet{}, err
	}
	return RowSet{Data: page.Data, Labels: labels}, nil
}

// ErrNoResource is Rows' answer for a slug the panel does not have.
var ErrNoResource = errors.New("admin: no such resource")

// About is what a plugin may tell a user of a resource: its label, whether
// they may create one, and the fields its form lets them fill (a new
// record's form takes ?field=value for each).
type About struct {
	Label  string
	Create bool
	Fields []string
}

// AboutResource describes a resource to the signed-in user, for a plugin
// that links to it: false when the panel has no such resource or the user
// may not view it.
func AboutResource(r *web.Request, slug string) (About, bool) {
	p, ok := r.Context().Value(panelKey{}).(*Panel)
	if !ok {
		return About{}, false
	}
	res, ok := p.bySlug[slug]
	if !ok || res.permits(r, res, OpView) != nil {
		return About{}, false
	}
	about := About{Label: res.Meta().Label}
	say(r, &about.Label)
	if res.permits(r, res, OpCreate) == nil {
		for _, f := range formFor(r, res) {
			about.Fields = append(about.Fields, fieldDef(f).Name)
		}
		about.Create = len(about.Fields) > 0
	}
	return about, true
}
