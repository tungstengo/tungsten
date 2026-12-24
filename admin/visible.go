package admin

import (
	"encoding/json"
	"slices"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// A column, field or action built with VisibleTo exists only for the users
// it allows. Every handler reads a resource through these functions, so a
// hidden one is never sent, sorted, searched, filtered, exported, imported
// or written for anyone else. A hidden column takes the form's field of its
// name along: the form would show the value. A hidden field leaves a column
// of its name in place, for a value many may read and few may change.

func columnVisible(r *web.Request, c def.Column) bool { return c.Visible == nil || c.Visible(r) }

func fieldVisible(r *web.Request, f field.Field) bool {
	v := fieldDef(f).Visible
	return v == nil || v(r)
}

func actionVisible(r *web.Request, a action.Action) bool {
	v := readAction(a).Def.Visible
	return v == nil || v(r)
}

// actionsFor are the resource's actions as this user may see them.
func actionsFor(r *web.Request, res Resource) []action.Action {
	return slices.DeleteFunc(actionsOf(res), func(a action.Action) bool { return !actionVisible(r, a) })
}

// tableFor is the resource's table as this user may see it.
// An Editable column whose field this user may not see in the form is
// shown, but not editable: the save would leave it out.
func tableFor(r *web.Request, res Resource) []def.Column {
	out := slices.DeleteFunc(specs(res.Table()), func(c def.Column) bool { return !columnVisible(r, c) })
	var form []field.Field
	for i, c := range out {
		if !c.Editable {
			continue
		}
		if form == nil {
			form = formFor(r, res)
		}
		if !slices.ContainsFunc(form, func(f field.Field) bool { return fieldDef(f).Name == c.Name }) {
			out[i].Editable = false
		}
	}
	return out
}

// detailFor is the detail page's columns as this user may see them.
func detailFor(r *web.Request, res Resource) []def.Column {
	return slices.DeleteFunc(detailOf(res), func(c def.Column) bool { return !columnVisible(r, c) })
}

// formFor is the resource's form as this user may see and write it.
func formFor(r *web.Request, res Resource) []field.Field {
	hidden := hiddenColumns(r, res)
	form := slices.DeleteFunc(visibleFields(r, formOf(res)), func(f field.Field) bool {
		return fieldDef(f).IsInput() && slices.Contains(hidden, fieldDef(f).Name)
	})
	return tenantFields(r, res, form)
}

// hiddenColumns lists the columns, of the list and the record page, this
// user may not see.
func hiddenColumns(r *web.Request, res Resource) []string {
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
	return out
}

// hiddenValues lists the columns whose value this user may not know: the
// hidden ones, and those only a field hidden from them would show. A hidden
// field whose column they see hides nothing but the field.
func hiddenValues(r *web.Request, res Resource) []string {
	out := hiddenColumns(r, res)
	shown := func(name string) bool {
		is := func(c def.Column) bool { return c.Name == name }
		return slices.ContainsFunc(specs(res.Table()), is) || slices.ContainsFunc(detailOf(res), is)
	}
	for _, f := range formOf(res) {
		if name := fieldDef(f).Name; !fieldVisible(r, f) && !shown(name) {
			out = append(out, name)
		}
	}
	return out
}

// hiddenNames lists the columns and fields this user may not see.
func hiddenNames(r *web.Request, res Resource) []string {
	out := hiddenColumns(r, res)
	for _, f := range formOf(res) {
		if !fieldVisible(r, f) {
			out = append(out, fieldDef(f).Name)
		}
	}
	return out
}

// metaFor is the resource's Meta without hidden columns in its search and
// its default sort: the order of the rows tells of the values.
func metaFor(r *web.Request, res Resource) Meta {
	meta := res.Meta()
	hidden := hiddenNames(r, res)
	meta.Search = slices.DeleteFunc(slices.Clone(meta.Search), func(c string) bool { return slices.Contains(hidden, c) })
	if slices.Contains(hidden, meta.defaultSortColumn()) {
		meta.DefaultSort = ""
	}
	return meta
}

// filtersFor drops the filters on hidden columns: filtering by a value
// tells as much as showing it.
func filtersFor(r *web.Request, res Resource) []def.Filter {
	hidden := hiddenNames(r, res)
	return slices.DeleteFunc(filtersOf(res), func(f def.Filter) bool { return slices.Contains(hidden, f.Name) })
}

// hiddenInputs lists the fields of the form of the action with this name
// that this user may not see: all of them for an action hidden from them.
func hiddenInputs(r *web.Request, res Resource, name string) []string {
	var out []string
	for _, a := range actionsOf(res) {
		if readAction(a).Def.Name != name {
			continue
		}
		shown := actionVisible(r, a)
		for _, f := range readAction(a).Fields {
			if !shown || !fieldVisible(r, f) {
				out = append(out, fieldDef(f).Name)
			}
		}
	}
	return out
}

// visibleChanges strips hidden fields from an activity entry's changes.
func visibleChanges(hidden []string, raw string) json.RawMessage {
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

// actionSchema is an action as the browser gets it. One the user may not
// run is marked rather than left out: the activity log still names it.
type actionSchema struct {
	def.Action
	Denied bool `json:"denied"`
}

// actionSpecsFor is the schema's actions, each Form as this user sees it.
func actionSpecsFor(r *web.Request, res Resource) []actionSchema {
	out := []actionSchema{}
	for _, a := range actionsOf(res) {
		d := readAction(a).Def
		if !actionVisible(r, a) {
			// Its name for the log, and nothing of what it does.
			spec := actionSchema{Action: def.Action{Name: d.Name, Label: d.Label}, Denied: true}
			say(r, &spec.Label)
			out = append(out, spec)
			continue
		}
		spec := actionSchema{Action: d, Denied: actionDenied(r, res, a)}
		say(r, &spec.Label)
		sayConfirm(r, &spec.Confirm)
		if len(readAction(a).Fields) > 0 {
			spec.Form = fieldSpecs(r, visibleFields(r, readAction(a).Fields))
		}
		out = append(out, spec)
	}
	return out
}

// trashOpen tells whether the user may open the resource's trash: whether
// they may do anything with what lies in it, by Can without a record and
// their role. To anyone else it would be a tab that leads nowhere.
func trashOpen(r *web.Request, res Resource) bool {
	if !res.Meta().SoftDeletes || len(formOf(res)) == 0 {
		return false
	}
	return slices.ContainsFunc(actionsFor(r, res), func(a action.Action) bool {
		s := readAction(a).Def
		if !s.Trash {
			return false
		}
		switch s.Name {
		case restoreAction:
			return res.permits(r, res, OpRestore) == nil
		case forceAction:
			return res.permits(r, res, OpForceDelete) == nil
		}
		return res.permits(asking(r, s.Name), res, OpAction) == nil
	})
}

// actionDenied reports whether the user may not run a on any record, so
// that its button can be left out. The role decides that for every action.
// The resource's Can is asked only for a header action, which runs on no
// record; for the others it goes by the record, and is asked when one runs.
func actionDenied(r *web.Request, res Resource, a action.Action) bool {
	if readAction(a).Handle == nil {
		return false // delete and the like have rights of their own
	}
	if readAction(a).Def.Header {
		return res.permits(asking(r, readAction(a).Def.Name), res, OpAction) != nil
	}
	return matrixAllows(r, res.Meta().Slug, OpAction) != nil
}
