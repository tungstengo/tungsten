package admin

import (
	"encoding/json"
	"slices"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// A column or field built with VisibleTo exists only for the users it
// allows. Every handler reads a resource through these functions, so a
// hidden one is never sent, sorted, searched, filtered, exported, imported
// or written for anyone else.

func columnVisible(r *web.Request, c column.Spec) bool { return c.Visible == nil || c.Visible(r) }

func fieldVisible(r *web.Request, f field.Field) bool {
	v := f.Spec().Visible
	return v == nil || v(r)
}

// tableFor is the resource's table as this user may see it.
// An Editable column whose field this user may not see in the form is
// shown, but not editable: the save would leave it out.
func tableFor(r *web.Request, res Resource) []column.Spec {
	out := slices.DeleteFunc(specs(res.Table()), func(c column.Spec) bool { return !columnVisible(r, c) })
	var form []field.Field
	for i, c := range out {
		if !c.Editable {
			continue
		}
		if form == nil {
			form = formFor(r, res)
		}
		if !slices.ContainsFunc(form, func(f field.Field) bool { return f.Spec().Name == c.Name }) {
			out[i].Editable = false
		}
	}
	return out
}

// detailFor is the detail page's columns as this user may see them.
func detailFor(r *web.Request, res Resource) []column.Spec {
	return slices.DeleteFunc(detailOf(res), func(c column.Spec) bool { return !columnVisible(r, c) })
}

// formFor is the resource's form as this user may see and write it.
func formFor(r *web.Request, res Resource) []field.Field {
	return tenantFields(r, res, slices.DeleteFunc(formOf(res), func(f field.Field) bool { return !fieldVisible(r, f) }))
}

// hiddenNames lists the columns and fields this user may not see.
func hiddenNames(r *web.Request, res Resource) []string {
	var out []string
	for _, c := range specs(res.Table()) {
		if !columnVisible(r, c) {
			out = append(out, c.Name)
		}
	}
	for _, c := range detailOf(res) {
		if !columnVisible(r, c) {
			out = append(out, c.Name)
		}
	}
	for _, f := range formOf(res) {
		if !fieldVisible(r, f) {
			out = append(out, f.Spec().Name)
		}
	}
	return out
}

// metaFor is the resource's Meta without hidden columns in its search.
func metaFor(r *web.Request, res Resource) Meta {
	meta := res.Meta()
	hidden := hiddenNames(r, res)
	meta.Search = slices.DeleteFunc(slices.Clone(meta.Search), func(c string) bool { return slices.Contains(hidden, c) })
	return meta
}

// filtersFor drops the filters on hidden columns: filtering by a value
// tells as much as showing it.
func filtersFor(r *web.Request, res Resource) []filter.Spec {
	hidden := hiddenNames(r, res)
	return slices.DeleteFunc(filtersOf(res), func(f filter.Spec) bool { return slices.Contains(hidden, f.Name) })
}

// visibleChanges strips hidden fields from an activity entry's changes.
func visibleChanges(r *web.Request, res Resource, raw string) json.RawMessage {
	hidden := hiddenNames(r, res)
	if len(hidden) == 0 {
		return json.RawMessage(raw)
	}
	var changes map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &changes); err != nil {
		return nil
	}
	for _, name := range hidden {
		delete(changes, name)
	}
	if len(changes) == 0 {
		return nil
	}
	out, err := json.Marshal(changes)
	if err != nil {
		return nil
	}
	return out
}

// visibleFields drops the fields this user may not see from any field
// list: settings, the profile, an action's form.
func visibleFields(r *web.Request, fields []field.Field) []field.Field {
	return slices.DeleteFunc(slices.Clone(fields), func(f field.Field) bool { return !fieldVisible(r, f) })
}

// actionSpecsFor is the schema's actions, each Form as this user sees it.
func actionSpecsFor(r *web.Request, res Resource) []action.Spec {
	out := []action.Spec{}
	for _, a := range actionsOf(res) {
		spec := a.Spec()
		if len(a.Fields()) > 0 {
			spec.Form = fieldSpecs(visibleFields(r, a.Fields()))
		}
		out = append(out, spec)
	}
	return out
}
