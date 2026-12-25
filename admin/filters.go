package admin

import (
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/filter"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// filterResource is a Resource with list filters.
type filterResource interface {
	Resource
	Filters() []filter.Filter
}

// checkFilters stops the app when a filter names a column the model does
// not have, at startup rather than when someone first picks it. A Tags
// filter reads the panel's shared tags and names no column.
func (p *Panel) checkFilters() error {
	for _, res := range p.cfg.Resources {
		for _, f := range filtersOf(res) {
			if f.Type == "tags" {
				if !hasPool(res, f.Shared) {
					return fmt.Errorf("admin: filter Tags(%q) of %q finds nothing: no shared tags field or column of it keeps the pool %q; name the field's pool", f.Name, res.Meta().Slug, f.Shared)
				}
				continue
			}
			if lg.HasColumn(res.modelType(), f.Name) {
				continue
			}
			return fmt.Errorf("admin: filter %s of %q is not a column of %s", f.Name, res.Meta().Slug, res.modelType().Name())
		}
	}
	return nil
}

func filtersOf(res Resource) []def.Filter {
	f, ok := res.(filterResource)
	if !ok {
		return nil
	}
	out := make([]def.Filter, 0)
	for _, x := range f.Filters() {
		d := filterDef(x)
		if d.Type == "number_range" {
			d.Currency = currencyOfColumn(res, d.Name)
		}
		out = append(out, d)
	}
	return out
}

// currencyOfColumn is the currency a Money column or field of this name
// shows its amounts in, or "" when neither is one.
func currencyOfColumn(res Resource, name string) string {
	for _, c := range append(specs(res.Table()), detailOf(res)...) {
		if c.Type == "money" && c.Name == name {
			return c.Currency
		}
	}
	for _, f := range formOf(res) {
		if s := fieldDef(f); s.Type == "money" && s.Name == name {
			return s.Currency
		}
	}
	return ""
}

// conditions turns the request's filter[...] parameters into conditions,
// reading only the resource's declared filters and dropping values that do
// not fit them (an unknown option, a malformed date), as if unset.
//
//	filter[city]=İzmir
//	filter[published]=1
//	filter[created_at][from]=2026-11-01&filter[created_at][to]=2026-11-30
//	filter[category_id]=3
//	filter[employees][min]=10&filter[employees][max]=50
//	filter[price][min]=12.50 (an amount, for a Money column)
//	filter[phone]=212
//
// A date filter's days are days in zone, as the list shows its times; in a
// column that holds dates without a time (dateOnly) a day is that day, asked
// for as the model's field keeps it: SQLite compares the text it stored, and
// that of a date.Date has no time.
func conditions(params url.Values, specs []def.Filter, model reflect.Type, zone *time.Location, dateOnly map[string]bool) []condition {
	var out []condition
	for _, f := range specs {
		key := "filter[" + f.Name + "]"
		switch f.Type {
		case "select":
			v := params.Get(key)
			if v != "" && slices.ContainsFunc(f.Options, func(o filter.Option) bool { return fmt.Sprint(o.Value) == v }) {
				out = append(out, condition{f.Name, "=", v})
			}
		case "boolean":
			switch strings.ToLower(params.Get(key)) {
			case "1", "true", "yes":
				out = append(out, condition{f.Name, "=", true})
			case "0", "false", "no":
				out = append(out, condition{f.Name, "=", false})
			}
		case "number_range":
			if n, ok := rangeEnd(f, params.Get(key+"[min]")); ok {
				out = append(out, condition{f.Name, ">=", n})
			}
			if n, ok := rangeEnd(f, params.Get(key+"[max]")); ok {
				out = append(out, condition{f.Name, "<=", n})
			}
		case "text":
			if v := strings.TrimSpace(params.Get(key)); v != "" {
				out = append(out, condition{f.Name, "like", v})
			}
		case "tags":
			if slug := tagSlug(params.Get(key)); slug != "" && f.Shared != "" {
				out = append(out, condition{f.Name, taggedOp, tagFilterValue{f.Shared, slug}})
			}
		case "belongs_to":
			// Record ids are integers: anything else matches no record,
			// rather than reaching an integer column as text (an error on
			// PostgreSQL).
			if v := strings.TrimSpace(params.Get(key)); v != "" {
				if id, err := strconv.ParseInt(v, 10, 64); err == nil {
					out = append(out, condition{f.Name, "=", id})
				} else {
					out = append(out, condition{f.Name, noneOp, nil})
				}
			}
		case "date_range":
			in, kept := zone, func(t time.Time) any { return t.UTC() }
			if dateOnly[f.Name] {
				in = time.UTC
			}
			if t, _ := lg.FieldType(model, f.Name); t == reflect.TypeFor[date.Date]() {
				in, kept = time.UTC, func(t time.Time) any { return date.Of(t) }
			}
			if from, ok := day(params.Get(key+"[from]"), in); ok {
				out = append(out, condition{f.Name, ">=", kept(from)})
			}
			if to, ok := day(params.Get(key+"[to]"), in); ok {
				out = append(out, condition{f.Name, "<", kept(to.AddDate(0, 0, 1))})
			}
		}
	}
	return out
}

// rangeEnd reads one end of a NumberRange as its column keeps it: an amount
// in minor units for a Money column, else the number itself.
func rangeEnd(f def.Filter, s string) (any, bool) {
	if s = strings.TrimSpace(s); f.Currency != "" {
		n, ok := parseAmount(s, def.MinorDigits(f.Currency))
		return int64(n), ok
	}
	n, err := strconv.ParseFloat(s, 64)
	return n, err == nil
}

// noneOp is a filter condition no record matches, such as an id that is
// not a number.
const noneOp = "none"

// day is the start of a day written 2026-12-22, in zone.
func day(s string, zone *time.Location) (time.Time, bool) {
	t, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(s), zone)
	return t, err == nil
}

// filtersByDate reports whether params narrow a list by one of its date
// filters.
func filtersByDate(params url.Values, specs []def.Filter) bool {
	return slices.ContainsFunc(specs, func(f def.Filter) bool {
		key := "filter[" + f.Name + "]"
		return f.Type == "date_range" && (params.Get(key+"[from]") != "" || params.Get(key+"[to]") != "")
	})
}

// relationLabels looks up the display values for a page's Relation and
// BelongsToMany columns, one query per Relation column, two per
// BelongsToMany.
func (p *Panel) relationLabels(r *web.Request, res Resource, table []def.Column, rows []map[string]any) (map[string]map[string]string, error) {
	var out map[string]map[string]string
	for _, c := range table {
		if c.Type == "tags" && c.Shared != "" && len(rows) > 0 {
			if err := p.sharedTagsColumn(r, res, c, rows); err != nil {
				return nil, err
			}
			continue
		}
		if c.Type == mediaType && len(rows) > 0 {
			if err := p.mediaColumn(r, res, c, rows); err != nil {
				return nil, err
			}
			continue
		}
		if c.Type == manyType && len(rows) > 0 {
			labels, err := p.manyColumnLabels(r, res, c, rows)
			if err != nil {
				return nil, err
			}
			if out == nil {
				out = map[string]map[string]string{}
			}
			out[c.Name] = labels
			continue
		}
		if c.Type != "relation" {
			continue
		}
		related, ok := p.bySlug[c.Resource]
		if !ok {
			return nil, fmt.Errorf("admin: column %s shows unknown resource %q", c.Name, c.Resource)
		}

		var ids []string
		for _, row := range rows {
			if v := row[c.Name]; v != nil && !slices.Contains(ids, fmt.Sprint(v)) {
				ids = append(ids, fmt.Sprint(v))
			}
		}
		if len(ids) == 0 {
			continue
		}

		opts, err := related.options(r, related, c.Display, "", ids, len(ids))
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = map[string]map[string]string{}
		}
		labels := make(map[string]string, len(opts))
		for _, o := range opts {
			labels[fmt.Sprint(o.Value)] = o.Label
		}
		out[c.Name] = labels
	}
	return out, nil
}
