package admin

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// maxActionIDs bounds how many records one action request may name.
const maxActionIDs = 1000

// deleteAction is the built-in bulk delete every editable resource gets;
// a SoftDeletes resource also gets restore and force delete in its trash.
const (
	deleteAction  = "delete"
	restoreAction = "restore"
	forceAction   = "force_delete"
)

// deletes tells whether the panel deletes the resource's records: those it
// has a form for, and those marked Deletable.
func deletes(res Resource) bool { return len(formOf(res)) > 0 || res.Meta().Deletable }

// actionResource is a Resource with actions.
type actionResource interface {
	Resource
	Actions() []action.Action
}

// actionsOf lists a resource's actions, with the built-in bulk delete first
// when the resource's records may be deleted at all.
func actionsOf(res Resource) []action.Action {
	var out []action.Action
	if deletes(res) {
		out = append(out, action.Bulk(deleteAction, "").Destructive())
		if res.Meta().SoftDeletes {
			out = append(out,
				action.Bulk(restoreAction, "").AlsoRow().InTrash(),
				action.Bulk(forceAction, "").AlsoRow().InTrash().Destructive(),
			)
		}
	}
	if a, ok := res.(actionResource); ok {
		for _, x := range a.Actions() {
			if n := readAction(x).Def.Name; n != deleteAction && n != restoreAction && n != forceAction {
				out = append(out, x)
			}
		}
	}
	return out
}

// actionsNamed are the resource's actions of one name, of those the user may
// see. An app may give one
// name to two of them, such as a Row and a Bulk action: the first is offered
// in a row's menu, the second for the records selected in the list.
func actionsNamed(r *web.Request, res Resource, name string) []action.Action {
	var out []action.Action
	for _, a := range actionsFor(r, res) {
		if readAction(a).Def.Name == name {
			out = append(out, a)
		}
	}
	return out
}

// actionFor picks among actions of one name, at least one, the first that
// can run on so many records: none is the header's. Where none can, it is
// the first, and what is wrong with the request is said about that one.
func actionFor(named []action.Action, records int) *action.Action {
	for i := range named {
		d := readAction(named[i]).Def
		if d.Header == (records == 0) && (records < 2 || d.Bulk) {
			return &named[i]
		}
	}
	return &named[0]
}

// runAction answers POST {path}/api/r/{resource}/actions/{action} with a
// body of {"ids": [...]}.
func (p *Panel) runAction(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	named := actionsNamed(r, res, r.PathValue("action"))
	if len(named) == 0 {
		return web.Abort(http.StatusNotFound)
	}

	body, resp := readBody(r)
	if resp != nil {
		return resp
	}
	raw, _ := body["ids"].([]any)
	found := actionFor(named, len(raw))
	if readAction(*found).Def.Header {
		return p.runHeaderAction(r, res, *found, body)
	}
	if len(raw) == 0 || len(raw) > maxActionIDs {
		return lg.JSON(map[string]string{"message": fmt.Sprintf("Send between 1 and %d ids.", maxActionIDs)}).
			WithStatus(http.StatusUnprocessableEntity)
	}

	// Each record once, however often it is named: an action's When is asked
	// before the first, and its handler may go through the ids one by one.
	keys := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, v := range raw {
		s := idString(v)
		key, err := lg.ParseKey(res.modelType(), s)
		if err != nil {
			return lg.JSON(map[string]string{"message": fmt.Sprintf("Invalid id %q.", s)}).
				WithStatus(http.StatusUnprocessableEntity)
		}
		if id := fmt.Sprint(key); !seen[id] {
			seen[id] = true
			keys = append(keys, s)
		}
	}
	if d := readAction(*found).Def; !d.Bulk && len(keys) > 1 {
		return lg.JSON(map[string]string{"message": "This action runs on one record at a time."}).
			WithStatus(http.StatusUnprocessableEntity)
	}

	if builtin := builtinAction(res, readAction(*found).Def.Name); builtin != nil && readAction(*found).Handle == nil {
		// All of them or none: one refused record (Can, or out of scope)
		// rolls the others back, so a failed request changed nothing.
		name := readAction(*found).Def.Name
		titles := make([]string, len(keys))
		err := db.Transaction(r, func(ctx context.Context) error {
			tr := r.WithContext(ctx)
			for i, k := range keys {
				if name == deleteAction {
					titles[i] = p.titleFor(tr, res, k)
				}
				forGood := name == forceAction || (name == deleteAction && !res.Meta().SoftDeletes)
				if err := p.deleting(tr, res, k, forGood, builtin); err != nil {
					return err
				}
				if name == restoreAction {
					titles[i] = p.titleFor(tr, res, k)
				}
			}
			return nil
		})
		// What a record brought back holds may be another's by now.
		if resp := brokeUnique(r, err, nil); resp != nil {
			return resp
		}
		if err != nil {
			return failDelete(r, err)
		}
		for i, k := range keys {
			p.logActivity(r, res, k, titles[i], builtinActivity[name], nil)
		}
		return lg.JSON(map[string]any{"message": "", "count": len(keys)})
	}

	fields := visibleFields(r, readAction(*found).Fields)
	withForm := len(readAction(*found).Fields) > 0
	look := r // what finds the records
	if readAction(*found).Def.Trash {
		look = inTrash(r, res)
	}

	// Every record must be in the resource's scope and allowed by Can. From
	// here on it goes by the id it is stored under.
	ids := make([]any, 0, len(keys))
	clear(seen)
	for _, k := range keys {
		id, err := res.authorized(look, res, OpAction, k)
		if err != nil {
			return failRecord(err)
		}
		if s := fmt.Sprint(id); !seen[s] {
			seen[s] = true
			ids = append(ids, id)
		}
	}
	keys = keys[:0]
	for _, id := range ids {
		keys = append(keys, fmt.Sprint(id))
	}
	// And meet the action's When rules.
	if err := checkActionWhen(look, res, *found, keys); err != nil {
		return failRecord(err)
	}

	// And the action's input must pass its rules, like a form's.
	values := action.Values{}
	if withForm {
		input, _ := body["values"].(map[string]any)
		if input == nil {
			input = map[string]any{}
		}
		var errs fieldErrors
		var err error
		values, errs, err = p.formInput(r, res, fields, input, "")
		if err != nil {
			return web.Fail(err)
		}
		if len(errs) > 0 {
			return invalid(errs)
		}
	}

	// Named before it runs: it may delete the record, or move it out of
	// what the user sees.
	titles := make([]string, len(keys))
	for i, k := range keys {
		titles[i] = p.titleFor(look, res, k)
	}
	result, err := readAction(*found).Handle(r, action.Input{IDs: ids, Values: values})
	if resp := refusedValue(r, err, fields); resp != nil {
		return resp
	}
	if err != nil {
		return failRecord(err, fields...)
	}
	var logged any
	if withForm {
		logged = p.labelled(r, fields, loggedValues(nil, fields, values))
	}
	for i, k := range keys {
		p.logActivity(r, res, k, titles[i], readAction(*found).Def.Name, logged)
	}
	return answerResult(result, len(ids))
}

// actionValues answers GET {path}/api/r/{resource}/actions/{action}/values/{id}:
// the record's values for the Form of an action made with FromRecord. Who
// may not run the action on the record, or not view it, gets nothing.
func (p *Panel) actionValues(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	named := actionsNamed(r, res, r.PathValue("action"))
	i := slices.IndexFunc(named, func(a action.Action) bool {
		return readAction(a).Def.FromRecord && !readAction(a).Def.Header
	})
	if i < 0 {
		return web.Abort(http.StatusNotFound)
	}
	found := &named[i]
	key, look := r.PathValue("id"), r
	if readAction(*found).Def.Trash {
		look = inTrash(r, res)
	}
	if err := res.authorize(look, res, OpAction, key); err != nil {
		return failRecord(err)
	}
	if err := checkActionWhen(look, res, *found, []string{key}); err != nil {
		return failRecord(err)
	}
	// A value hidden from the user is not told here either: the field stays,
	// and opens empty.
	hidden := hiddenValues(r, res)
	var cols []string
	specs := map[string]def.Field{}
	for _, f := range visibleFields(r, readAction(*found).Fields) {
		s := fieldDef(f)
		if slices.Contains(hidden, s.Name) {
			continue
		}
		if fieldDef(f).IsInput() && s.Type != "password" && s.Type != manyType && s.Type != mediaType && lg.HasColumn(res.modelType(), s.Name) {
			cols = append(cols, s.Name)
			specs[s.Name] = s
		}
	}
	values, err := res.find(look, res, key, cols)
	if err != nil {
		return failRecord(err)
	}
	// As the edit form has them: a translatable value as its languages,
	// rich text cleaned.
	out := map[string]any{}
	for _, c := range cols {
		v := values[c]
		if specs[c].Translatable && v != nil {
			v = translationsOf(v, p.defaultLocale())
		}
		if specs[c].Type == "rich_text" && v != nil {
			v = cleanRichText(v)
		}
		out[c] = v
	}
	return lg.JSON(map[string]any{"values": out})
}

// runHeaderAction runs an action on the resource as a whole: no records,
// so the resource-wide Can (OpAction, no record) decides, and the activity
// log gets one entry for the resource.
func (p *Panel) runHeaderAction(r *web.Request, res Resource, found action.Action, body map[string]any) *web.Response {
	if err := res.permits(r, res, OpAction); err != nil {
		return failRecord(err)
	}
	fields := visibleFields(r, readAction(found).Fields)
	withForm := len(readAction(found).Fields) > 0

	values := action.Values{}
	var logged any
	if withForm {
		input, _ := body["values"].(map[string]any)
		if input == nil {
			input = map[string]any{}
		}
		checked, errs, ferr := p.formInput(r, res, fields, input, "")
		if ferr != nil {
			return web.Fail(ferr)
		}
		if len(errs) > 0 {
			return invalid(errs)
		}
		values = checked
		logged = p.labelled(r, fields, loggedValues(nil, fields, values))
	}
	result, err := readAction(found).Handle(r, action.Input{Values: values})
	if resp := refusedValue(r, err, fields); resp != nil {
		return resp
	}
	if err != nil {
		return failRecord(err, fields...)
	}
	p.logActivity(r, res, "", "", readAction(found).Def.Name, logged)
	return answerResult(result, 0)
}

// answerResult tells the browser what an action or a page's form ended with.
func answerResult(result action.Result, count int) *web.Response {
	out := map[string]any{"message": result.Message, "count": count, "redirect": sitePath(result.Redirect)}
	if result.Reveal != "" {
		out["reveal"], out["note"] = result.Reveal, result.Note
	}
	return lg.JSON(out)
}

var builtinActivity = map[string]string{deleteAction: activityDeleted, restoreAction: activityRestore, forceAction: activityForce}

// builtinAction returns the per-record function of a built-in action.
func builtinAction(res Resource, name string) func(*web.Request, Resource, string) error {
	switch name {
	case deleteAction:
		return res.remove
	case restoreAction:
		return res.restore
	case forceAction:
		return res.forceRemove
	}
	return nil
}

func idString(v any) string {
	switch n := v.(type) {
	case float64:
		if n == float64(int64(n)) {
			return fmt.Sprint(int64(n))
		}
	}
	return fmt.Sprint(v)
}

// labelled swaps BelongsTo ids in logged values for the related rows'
// names, so the activity log reads "Category: Cafe", not "Category: 3". A
// listener is given the id, as the related model holds it.
func (p *Panel) labelled(r *web.Request, fields []field.Field, values map[string]any) map[string]any {
	for _, f := range fields {
		s := fieldDef(f)
		id, ok := values[s.Name]
		if s.Type != "belongs_to" || !ok || id == nil {
			continue
		}
		related, ok := p.bySlug[s.Resource]
		if !ok {
			continue
		}
		// A name that cannot be read leaves the id.
		opts, _ := related.options(r, related, s.Display, "", []string{fmt.Sprint(id)}, 1)
		if key, err := lg.ParseKey(related.modelType(), fmt.Sprint(id)); err == nil {
			id = key
		}
		values[s.Name] = id
		if n, ok := namesOf(s, opts).(relatedNames); ok {
			n.id = id
			values[s.Name] = n
		}
	}
	return values
}

// checkActions finds custom actions without a Handle, at startup rather
// than when someone first clicks them.
func (p *Panel) checkActions() error {
	for _, res := range p.cfg.Resources {
		for _, a := range actionsOf(res) {
			if readAction(a).Handle == nil && builtinAction(res, readAction(a).Def.Name) == nil {
				return fmt.Errorf("admin: action %q of %s has no Handle function", readAction(a).Def.Name, res.Meta().Slug)
			}
			if err := checkConditionColumns(res, a); err != nil {
				return err
			}
			if readAction(a).Def.Trash && !res.Meta().SoftDeletes {
				return fmt.Errorf("admin: action %q of %s is InTrash, but the resource has no trash; set SoftDeletes in Meta", readAction(a).Def.Name, res.Meta().Slug)
			}
			// Uploads belong to a resource's form: the upload endpoint
			// knows only those fields, so a file in an action's form could
			// never be uploaded, only typed in.
			for _, f := range readAction(a).Fields {
				if t := fieldDef(f).Type; t == "file" || t == mediaType {
					return fmt.Errorf("admin: action %q of %s asks for a %s field (%s); uploads go in a resource's form", readAction(a).Def.Name, res.Meta().Slug, t, fieldDef(f).Name)
				}
			}
		}
	}
	return nil
}

// sitePath is p when it is a path on this site, else "": an action's
// redirect may not send the browser to another site. A browser drops a tab
// or line break in an address, which makes "/<tab>/elsewhere" another host.
func sitePath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") || strings.ContainsFunc(p, unicode.IsControl) {
		return ""
	}
	return p
}
