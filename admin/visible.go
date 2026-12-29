package admin

import (
	"encoding/json"
	"errors"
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

// visibleColumns leaves out of cols, the list's or the record page's, what
// this user may not see: a column hidden on one of the two is on neither.
func visibleColumns(r *web.Request, res Resource, cols []def.Column) []def.Column {
	hidden := hiddenColumns(r, res)
	return slices.DeleteFunc(cols, func(c def.Column) bool { return slices.Contains(hidden, c.Name) || !columnVisible(r, c) })
}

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
	out := visibleColumns(r, res, specs(res.Table()))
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
	return visibleColumns(r, res, detailOf(res))
}

// formFor is the resource's form as this user may see and write it.
func formFor(r *web.Request, res Resource) []field.Field {
	hidden := hiddenColumns(r, res)
	form := slices.DeleteFunc(visibleFields(r, formOf(res)), func(f field.Field) bool {
		return fieldDef(f).IsInput() && slices.Contains(hidden, fieldDef(f).Name)
	})
	return tenantFields(r, res, form)
}

// hiddenColumns lists the columns this user may not see: the list or the
// record page has them, and hides them from the user. A column that is there
// twice, once for these users and once for those, is hidden from whoever
// sees neither.
func hiddenColumns(r *web.Request, res Resource) []string {
	lists := [][]def.Column{specs(res.Table())}
	if d, ok := res.(detailResource); ok {
		lists = append(lists, specs(d.Detail()))
	}
	var out []string
	for _, cols := range lists {
		seen := map[string]bool{}
		for _, c := range cols {
			if c.Name != "" { // a section has none
				seen[c.Name] = seen[c.Name] || columnVisible(r, c)
			}
		}
		for name, ok := range seen {
			if !ok {
				out = append(out, name)
			}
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

// onlyInForm lists the form's fields that no column shows: their values are
// for those who may open the edit form, so who may update the record.
func onlyInForm(res Resource) []string {
	shown := append(specs(res.Table()), detailOf(res)...)
	var out []string
	for _, f := range formOf(res) {
		if s := fieldDef(f); s.IsInput() && !slices.ContainsFunc(shown, func(c def.Column) bool { return c.Name == s.Name }) {
			out = append(out, s.Name)
		}
	}
	return out
}

// mayUpdate tells whether the user may open the record's edit form, or could
// if it were not in the trash. One that is gone cannot be asked, so its
// resource is.
func mayUpdate(r *web.Request, res Resource, key string) bool {
	err := res.authorize(r, res, OpUpdate, key)
	if errors.Is(err, errNotFound) && res.Meta().SoftDeletes {
		err = res.authorize(inTrash(r, res), res, OpUpdate, key)
	}
	if errors.Is(err, errNotFound) {
		err = res.permits(r, res, OpUpdate)
	}
	return err == nil
}

// metaFor is the resource's Meta without hidden columns in its search and
// its default sort: the order of the rows tells of the values.
func metaFor(r *web.Request, res Resource) Meta {
	meta := res.Meta()
	hidden := hiddenValues(r, res)
	meta.Search = slices.DeleteFunc(slices.Clone(meta.Search), func(c string) bool { return slices.Contains(hidden, c) })
	if slices.Contains(hidden, meta.defaultSortColumn()) {
		meta.DefaultSort = ""
	}
	return meta
}

// filtersFor drops the filters on hidden columns: filtering by a value
// tells as much as showing it.
func filtersFor(r *web.Request, res Resource) []def.Filter {
	hidden := hiddenValues(r, res)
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
	if !res.Meta().SoftDeletes || !deletes(res) {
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
