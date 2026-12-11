package admin

import (
	"context"
	"fmt"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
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

// actionResource is a Resource with actions.
type actionResource interface {
	Resource
	Actions() []action.Action
}

// actionsOf lists a resource's actions, with the built-in bulk delete first
// when the resource has a form (and so may be edited at all).
func actionsOf(res Resource) []action.Action {
	var out []action.Action
	if len(formOf(res)) > 0 {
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
			if n := x.Spec().Name; n != deleteAction && n != restoreAction && n != forceAction {
				out = append(out, x)
			}
		}
	}
	return out
}

// runAction answers POST {path}/api/r/{resource}/actions/{action} with a
// body of {"ids": [...]}.
func (p *Panel) runAction(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	var found *action.Action
	for _, a := range actionsOf(res) {
		if a.Spec().Name == r.PathValue("action") {
			found = &a
			break
		}
	}
	if found == nil {
		return web.Abort(http.StatusNotFound)
	}

	body, resp := readBody(r)
	if resp != nil {
		return resp
	}
	if found.Spec().Header {
		return p.runHeaderAction(r, res, *found, body)
	}
	raw, _ := body["ids"].([]any)
	if len(raw) == 0 || len(raw) > maxActionIDs {
		return web.JSON(map[string]string{"message": fmt.Sprintf("Send between 1 and %d ids.", maxActionIDs)}).
			WithStatus(http.StatusUnprocessableEntity)
	}

	ids := make([]any, 0, len(raw))
	keys := make([]string, 0, len(raw))
	for _, v := range raw {
		s := idString(v)
		key, err := lg.ParseKey(res.modelType(), s)
		if err != nil {
			return web.JSON(map[string]string{"message": fmt.Sprintf("Invalid id %q.", s)}).
				WithStatus(http.StatusUnprocessableEntity)
		}
		ids = append(ids, key)
		keys = append(keys, s)
	}

	if builtin := builtinAction(res, found.Spec().Name); builtin != nil && found.Handler() == nil {
		// All of them or none: one refused record (Can, or out of scope)
		// rolls the others back, so a failed request changed nothing...
		name := found.Spec().Name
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
		if err != nil {
			return failRecord(err)
		}
		for i, k := range keys {
			p.logActivity(r, res, k, titles[i], builtinActivity[name], nil)
		}
		return web.JSON(map[string]any{"message": "", "count": len(keys)})
	}

	fields := visibleFields(r, found.Fields())
	withForm := len(found.Fields()) > 0

	// Every record must be in the resource's scope and allowed by Can...
	for _, k := range keys {
		if err := res.authorize(r, res, OpAction, k); err != nil {
			return failRecord(err)
		}
	}

	// …and the action's input must pass its rules, like a form's.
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

	result, err := found.Handler()(r, action.Input{IDs: ids, Values: values})
	if err != nil {
		return web.Fail(err)
	}
	var logged any
	if withForm {
		logged = p.labelled(r, fields, loggedValues(fields, values))
	}
	for _, k := range keys {
		p.logActivity(r, res, k, p.titleFor(r, res, k), found.Spec().Name, logged)
	}
	return web.JSON(map[string]any{"message": result.Message, "count": len(ids)})
}

// runHeaderAction runs an action on the resource as a whole: no records,
// so the resource-wide Can (OpAction, no record) decides, and the activity
// log gets one entry for the resource.
func (p *Panel) runHeaderAction(r *web.Request, res Resource, found action.Action, body map[string]any) *web.Response {
	if err := res.permits(r, res, OpAction); err != nil {
		return failRecord(err)
	}
	fields := visibleFields(r, found.Fields())
	withForm := len(found.Fields()) > 0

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
		logged = p.labelled(r, fields, loggedValues(fields, values))
	}
	result, err := found.Handler()(r, action.Input{Values: values})
	if err != nil {
		return web.Fail(err)
	}
	p.logActivity(r, res, "", "", found.Spec().Name, logged)
	return web.JSON(map[string]any{"message": result.Message, "count": 0})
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
// labels, so the activity log reads "Category: Cafe", not "Category: 3".
func (p *Panel) labelled(r *web.Request, fields []field.Field, values map[string]any) map[string]any {
	for _, f := range fields {
		s := f.Spec()
		id, ok := values[s.Name]
		if s.Type != "belongs_to" || !ok || id == nil {
			continue
		}
		related, ok := p.bySlug[s.Resource]
		if !ok {
			continue
		}
		if opts, err := related.options(r, related, s.Display, "", []string{fmt.Sprint(id)}, 1); err == nil && len(opts) == 1 {
			values[s.Name] = opts[0].Label
		}
	}
	return values
}

// checkActions finds custom actions without a Handle, at startup rather
// than when someone first clicks them.
func (p *Panel) checkActions() error {
	for _, res := range p.cfg.Resources {
		for _, a := range actionsOf(res) {
			if a.Handler() == nil && builtinAction(res, a.Spec().Name) == nil {
				return fmt.Errorf("admin: action %q of %s has no Handle function", a.Spec().Name, res.Meta().Slug)
			}
			// Uploads belong to a resource's form: the upload endpoint
			// knows only those fields, so a file in an action's form could
			// never be uploaded, only typed in.
			for _, f := range a.Fields() {
				if t := f.Spec().Type; t == "file" || t == mediaType {
					return fmt.Errorf("admin: action %q of %s asks for a %s field (%s); uploads go in a resource's form", a.Spec().Name, res.Meta().Slug, t, f.Spec().Name)
				}
			}
		}
	}
	return nil
}
