// Package filter describes the filters above a resource's list.
//
//	filter.Select("city").Options(cities)
//	filter.Boolean("published").Labels("Live", "Draft")
//	filter.DateRange("created_at")
//	filter.BelongsTo("category_id", "categories").Display("name")
//
// A filter's name is the database column it filters. Only declared filters
// are applied, whatever the request's query string holds.
package filter

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Filter is one list filter. Build it with Select, Boolean, DateRange,
// NumberRange, Text or BelongsTo.
type Filter struct {
	spec def.Filter
}

// Option is one choice of a Select filter: the same type as field.Option.
type Option = column.Option

// Select keeps rows whose column equals the chosen option.
func Select(name string) Filter { return newFilter("select", name) }

// Boolean keeps rows whose column is true or false.
func Boolean(name string) Filter { return newFilter("boolean", name) }

// DateRange keeps rows whose date column falls between two days, inclusive:
// the days of the user's own time zone, as the list shows its times.
func DateRange(name string) Filter { return newFilter("date_range", name) }

// NumberRange keeps rows whose numeric column is between a minimum and a
// maximum, inclusive; either end may be left open.
func NumberRange(name string) Filter { return newFilter("number_range", name) }

// Text keeps rows whose column contains the typed text, in any case.
func Text(name string) Filter { return newFilter("text", name) }

// BelongsTo keeps rows that belong to one row of another resource, picked
// by searching its Display column.
// Tags keeps records that carry one tag of a Shared Tags field, picked
// from the tags in use. Give the field's pool if it names one.
func Tags(name string, pool ...string) Filter {
	f := newFilter("tags", name)
	f.spec.Shared = name
	if len(pool) > 0 && pool[0] != "" {
		f.spec.Shared = pool[0]
	}
	return f
}

func BelongsTo(name, resource string) Filter {
	f := newFilter("belongs_to", name)
	f.spec.Resource = resource
	return f
}

func newFilter(kind, name string) Filter {
	return Filter{def.Filter{Type: kind, Name: name, Label: def.Humanize(name)}}
}

// Label replaces the filter's label.
func (f Filter) Label(label string) Filter { f.spec.Label = label; return f }

// Display names the column a BelongsTo filter shows and searches.
// Without it the panel uses the first of name, title, label, number, code and email the other model has, else its id; a Display that is not a column stops the app at startup.
func (f Filter) Display(col string) Filter { f.spec.Display = col; return f }

// Labels names a Boolean filter's choices, e.g. "Live" and "Draft".
func (f Filter) Labels(trueLabel, falseLabel string) Filter {
	f.spec.TrueLabel, f.spec.FalseLabel = trueLabel, falseLabel
	return f
}

// Options sets a Select filter's choices: a []string, a map[string]string
// (value → label, sorted by label) or a []filter.Option.
func (f Filter) Options(options any) Filter {
	switch o := options.(type) {
	case []Option:
		f.spec.Options = slices.Clone(o)
	case []string:
		f.spec.Options = make([]Option, len(o))
		for i, v := range o {
			f.spec.Options[i] = Option{Value: v, Label: v}
		}
	case map[string]string:
		f.spec.Options = make([]Option, 0, len(o))
		for v, l := range o {
			f.spec.Options = append(f.spec.Options, Option{Value: v, Label: l})
		}
		slices.SortFunc(f.spec.Options, func(a, b Option) int {
			return cmp.Or(strings.Compare(a.Label, b.Label), strings.Compare(fmt.Sprint(a.Value), fmt.Sprint(b.Value)))
		})
	default:
		panic(fmt.Sprintf("filter: Options takes []string, map[string]string or []filter.Option, not %T", options))
	}
	return f
}

// The panel reads a filter through def.Bridges; it is not the apps' API.
func init() {
	def.Bridges.Filter = func(f Filter) def.Filter { return f.spec }
}
