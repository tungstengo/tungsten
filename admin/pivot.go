package admin

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// BelongsToMany fields and columns keep their links in a pivot table, read
// and written with db.Table; the record's own model never sees them.

const manyType = "belongs_to_many"

// manyIDs reads a BelongsToMany value from a request body: a list of ids
// (numbers or strings), or null for none. Repeats are dropped.
func manyIDs(raw any) ([]string, bool) {
	out := []string{}
	if raw == nil {
		return out, true
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	for _, v := range list {
		var id string
		switch n := v.(type) {
		case float64:
			if n != math.Trunc(n) {
				return nil, false
			}
			id = strconv.FormatInt(int64(n), 10)
		case string:
			id = strings.TrimSpace(n)
		default:
			return nil, false
		}
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, true
}

// checkMany reports whether every id is a row of the related resource the
// user may see.
func (p *Panel) checkMany(r *web.Request, spec def.Field, ids []string) (bool, error) {
	if len(ids) == 0 {
		return true, nil
	}
	related, ok := p.bySlug[spec.Resource]
	if !ok {
		return false, fmt.Errorf("admin: field %s belongs to unknown resource %q", spec.Name, spec.Resource)
	}
	opts, err := related.options(r, related, spec.Display, "", ids, len(ids))
	if err != nil {
		return false, err
	}
	return len(opts) == len(ids), nil
}

// takeMany moves the BelongsToMany values out of a form's values, which go
// to the model, into their own map, which goes to the pivot tables.
func takeMany(fields []field.Field, values map[string]any) map[string][]string {
	out := map[string][]string{}
	for _, f := range fields {
		s := fieldDef(f)
		if s.Type != manyType {
			continue
		}
		if ids, ok := values[s.Name].([]string); ok {
			out[s.Name] = ids
		}
		delete(values, s.Name)
	}
	return out
}

type pivotRow struct {
	Owner   any `db:"owner"`
	Related any `db:"related"`
}

// links returns, for each owner id, the related ids linked to it.
func links(ctx context.Context, pv *def.Pivot, ownerType Resource, owners []string) (map[string][]string, error) {
	keys := parseKeys(ownerType, owners)
	out := map[string][]string{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := db.Table(pv.Table).
		Select(pv.Own+" as owner", pv.Related+" as related").
		WhereIn(pv.Own, keys).
		OrderBy(pv.Related).
		Get[pivotRow](ctx)
	if err != nil {
		return nil, fmt.Errorf("admin: reading pivot table %s: %w", pv.Table, err)
	}
	for _, row := range rows {
		o := fmt.Sprint(deref(row.Owner))
		out[o] = append(out[o], fmt.Sprint(deref(row.Related)))
	}
	return out, nil
}

// visibleLinks is links for one record, narrowed to the related rows the
// user may see, with their labels in pivot order.
func (p *Panel) visibleLinks(r *web.Request, res Resource, spec def.Field, key string) ([]field.Option, error) {
	related, ok := p.bySlug[spec.Resource]
	if !ok {
		return nil, fmt.Errorf("admin: field %s belongs to unknown resource %q", spec.Name, spec.Resource)
	}
	all, err := links(r, spec.Pivot, res, []string{key})
	if err != nil {
		return nil, err
	}
	ids := all[key]
	if len(ids) == 0 {
		return []field.Option{}, nil
	}
	opts, err := related.options(r, related, spec.Display, "", ids, len(ids))
	if err != nil {
		return nil, err
	}
	return opts, nil
}

// syncMany makes the record's links match the picked ids. Links to rows the
// user may not see stay: the form never showed them, so leaving them out of
// the request is no request to remove them.
func (p *Panel) syncMany(r *web.Request, res Resource, fields []field.Field, key string, picked map[string][]string) error {
	ownKey, err := lg.ParseKey(res.modelType(), key)
	if err != nil {
		return errNotFound
	}
	for _, f := range fields {
		spec := fieldDef(f)
		ids, ok := picked[spec.Name]
		if spec.Type != manyType || !ok {
			continue
		}
		related := p.bySlug[spec.Resource]
		all, err := links(r, spec.Pivot, res, []string{key})
		if err != nil {
			return err
		}
		current := all[key]
		visible, err := related.options(r, related, spec.Display, "", current, max(len(current), 1))
		if err != nil {
			return err
		}
		seen := make([]string, 0, len(visible))
		for _, o := range visible {
			seen = append(seen, fmt.Sprint(o.Value))
		}

		var drop []any
		for _, id := range current {
			if slices.Contains(seen, id) && !slices.Contains(ids, id) {
				drop = append(drop, id)
			}
		}
		if len(drop) > 0 {
			drop = parseKeys(related, toStrings(drop))
			if _, err := db.Table(spec.Pivot.Table).WhereEq(spec.Pivot.Own, ownKey).WhereIn(spec.Pivot.Related, drop).Delete(r); err != nil {
				return err
			}
		}

		var add []db.Values
		for _, id := range ids {
			if slices.Contains(current, id) {
				continue
			}
			rk, err := lg.ParseKey(related.modelType(), id)
			if err != nil {
				return errNotFound
			}
			add = append(add, db.Values{spec.Pivot.Own: ownKey, spec.Pivot.Related: rk})
		}
		if len(add) > 0 {
			if err := db.Table(spec.Pivot.Table).Insert(r, add...); err != nil {
				return err
			}
		}
	}
	return nil
}

// detach deletes every link of a record that is about to be deleted for
// good, in the pivot tables its form and columns name.
func detach(r *web.Request, res Resource, key string) error {
	ownKey, err := lg.ParseKey(res.modelType(), key)
	if err != nil {
		return errNotFound
	}
	for _, pv := range pivotsOf(res) {
		if _, err := db.Table(pv.Table).WhereEq(pv.Own, ownKey).Delete(r); err != nil {
			return err
		}
	}
	return nil
}

// pivotsOf lists the distinct pivot tables a resource writes or shows.
func pivotsOf(res Resource) []def.Pivot {
	var out []def.Pivot
	add := func(pv *def.Pivot) {
		if pv != nil && !slices.Contains(out, *pv) {
			out = append(out, *pv)
		}
	}
	for _, f := range formOf(res) {
		add(fieldDef(f).Pivot)
	}
	for _, c := range res.Table() {
		add(columnDef(c).Pivot)
	}
	if d, ok := res.(detailResource); ok {
		for _, c := range d.Detail() {
			add(columnDef(c).Pivot)
		}
	}
	return out
}

// deleting runs a delete with the record's links removed first, in one
// transaction; links stay for a delete that only moves it to the trash.
func (p *Panel) deleting(r *web.Request, res Resource, key string, forGood bool, del func(*web.Request, Resource, string) error) error {
	if !forGood || (len(pivotsOf(res)) == 0 && !hasMedia(res) && !hasSharedTags(res)) {
		return del(r, res, key)
	}
	return db.Transaction(r, func(ctx context.Context) error {
		// Links go first, for pivot tables whose foreign keys do not
		// cascade; a refused delete rolls them back.
		tr := r.WithContext(ctx)
		if err := detach(tr, res, key); err != nil {
			return err
		}
		if hasMedia(res) {
			if err := detachMedia(tr, res, key); err != nil {
				return err
			}
		}
		if hasSharedTags(res) {
			if err := detachTags(tr, res, key); err != nil {
				return err
			}
		}
		return del(tr, res, key)
	})
}

// manyLabels returns each BelongsToMany field's current links as one
// "a, b" string, for the activity log.
func (p *Panel) manyLabels(r *web.Request, res Resource, fields []field.Field, key string) (map[string]any, error) {
	out := map[string]any{}
	for _, f := range fields {
		spec := fieldDef(f)
		if spec.Type != manyType {
			continue
		}
		opts, err := p.visibleLinks(r, res, spec, key)
		if err != nil {
			return nil, err
		}
		out[spec.Name] = joinLabels(opts)
	}
	return out, nil
}

func joinLabels(opts []field.Option) any {
	if len(opts) == 0 {
		return nil
	}
	names := make([]string, len(opts))
	for i, o := range opts {
		names[i] = o.Label
	}
	return strings.Join(names, ", ")
}

// manyColumnLabels fills a page's BelongsToMany columns: each row's value
// becomes its list of related ids, and labels maps them to display values.
// One pivot query and one label query per column.
func (p *Panel) manyColumnLabels(r *web.Request, res Resource, c def.Column, rows []map[string]any) (map[string]string, error) {
	if c.Pivot == nil {
		return nil, fmt.Errorf("admin: column %s of %s needs Through(pivot table, own column, related column)", c.Name, res.Meta().Slug)
	}
	related, ok := p.bySlug[c.Resource]
	if !ok {
		return nil, fmt.Errorf("admin: column %s shows unknown resource %q", c.Name, c.Resource)
	}
	owners := make([]string, 0, len(rows))
	for _, row := range rows {
		owners = append(owners, fmt.Sprint(deref(row["id"])))
	}
	all, err := links(r, c.Pivot, res, owners)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, row := range rows {
		linked := all[fmt.Sprint(deref(row["id"]))]
		if linked == nil {
			linked = []string{}
		}
		row[c.Name] = linked
		for _, id := range linked {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	labels := map[string]string{}
	if len(ids) == 0 {
		return labels, nil
	}
	opts, err := related.options(r, related, c.Display, "", ids, len(ids))
	if err != nil {
		return nil, err
	}
	for _, o := range opts {
		labels[fmt.Sprint(o.Value)] = o.Label
	}
	// Drop ids the user may not see, so the browser shows no bare numbers.
	for _, row := range rows {
		linked := row[c.Name].([]string)
		row[c.Name] = slices.DeleteFunc(linked, func(id string) bool { _, ok := labels[id]; return !ok })
	}
	return labels, nil
}

func parseKeys(res Resource, raw []string) []any {
	keys := make([]any, 0, len(raw))
	for _, s := range raw {
		if k, err := lg.ParseKey(res.modelType(), s); err == nil {
			keys = append(keys, k)
		}
	}
	return keys
}

func toStrings(v []any) []string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = fmt.Sprint(x)
	}
	return out
}

// inTransaction runs fn in a database transaction when the write touches
// pivot tables too, so the record and its links are saved together.
func (p *Panel) inTransaction(r *web.Request, needed bool, fn func(*web.Request) error) error {
	if !needed {
		return fn(r)
	}
	return db.Transaction(r, func(ctx context.Context) error { return fn(r.WithContext(ctx)) })
}

// withManyLabels adds the record's BelongsToMany links to values as "a, b"
// strings, for the activity log: its diff compares them, a create lists
// them. Without the log it does nothing.
func (p *Panel) withManyLabels(r *web.Request, res Resource, fields []field.Field, key string, values map[string]any) error {
	if !p.cfg.ActivityLog {
		return nil
	}
	many, err := p.manyLabels(r, res, fields, key)
	if err != nil {
		return err
	}
	for k, v := range many {
		values[k] = v
	}
	return nil
}

// checkPivots finds BelongsToMany fields and columns without a pivot table
// or pointing at an unregistered resource, at startup rather than on the
// first save.
func (p *Panel) checkPivots() error {
	type many struct {
		name, resource string
		pivot          *def.Pivot
	}
	for _, res := range p.cfg.Resources {
		var found []many
		for _, f := range formOf(res) {
			if s := fieldDef(f); s.Type == manyType {
				found = append(found, many{s.Name, s.Resource, s.Pivot})
			}
		}
		cols := res.Table()
		if d, ok := res.(detailResource); ok {
			cols = append(cols, d.Detail()...)
		}
		for _, c := range cols {
			if s := columnDef(c); s.Type == manyType {
				found = append(found, many{s.Name, s.Resource, s.Pivot})
			}
		}
		for _, m := range found {
			if m.pivot == nil {
				return fmt.Errorf("admin: %s of %q is BelongsToMany without Through(pivot table, own column, related column)", m.name, res.Meta().Slug)
			}
			if _, ok := p.bySlug[m.resource]; !ok {
				return fmt.Errorf("admin: %s of %q belongs to unknown resource %q", m.name, res.Meta().Slug, m.resource)
			}
		}
	}
	return nil
}
