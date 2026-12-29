package admin

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// messageRule is the rule of an error the app words itself.
const messageRule = "message"

// refusals is what the app itself refuses of a form's values, in Can, in a
// model's hook or in an action's handler: with action.Invalid, or with the
// framework's web.InputError in code that should not know of the panel.
func refusals(err error) validation.Errors {
	if refused, ok := errors.AsType[*action.InvalidError](err); ok {
		return validation.Errors{{Field: refused.Field, Messages: []string{refused.Message}}}
	}
	if refused, ok := errors.AsType[*web.InputError](err); ok {
		return refused.Fields
	}
	return nil
}

// failRecord answers an error: 404 for a missing record, the app's own
// refusal as an error of the field it names, as a rule's is, and any other as
// web.Fail does. A field that is not on the user's screen, as it is not among
// fields or is a Hidden one, would keep the message to itself: all is then
// refused as a whole. So it is for a Hidden field in a Repeater's items.
func failRecord(err error, fields ...field.Field) *web.Response {
	if errors.Is(err, errNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if taken, ok := errors.AsType[*fileTaken](err); ok {
		errs := fieldErrors{}
		errs.add(taken.field, "file_path", nil)
		return invalid(errs)
	}
	refused := refusals(err)
	if len(refused) == 0 {
		return web.Fail(err)
	}
	shown, all := fieldErrors{}, []string{}
	for path, messages := range refused.All() {
		all = append(all, messages...)
		if slices.ContainsFunc(fields, func(f field.Field) bool { return onScreen(fieldDef(f), path) }) {
			for _, message := range messages {
				shown.add(path, messageRule, message)
			}
		}
	}
	if len(shown) > 0 {
		return invalid(shown)
	}
	return web.Fail(auth.Deny(strings.Join(all, " ")))
}

// onScreen reports whether an error's path is of this field, and the form
// draws it there. A repeater's item is named by its path: lines.0.quantity.
func onScreen(f def.Field, path string) bool {
	name, item, _ := strings.Cut(path, ".")
	if f.Name != name || f.Type == "hidden" {
		return false
	}
	_, sub, _ := strings.Cut(item, ".")
	return !slices.ContainsFunc(f.Fields, func(s def.Field) bool { return s.Name == sub && s.Type == "hidden" })
}

// sentOf keeps the fields a request gave a value for. An edit in the list
// sends one: an error of another field has no place to show there.
func sentOf(fields []field.Field, body map[string]any) []field.Field {
	out := make([]field.Field, 0, len(fields))
	for _, f := range fields {
		if _, sent := body[fieldDef(f).Name]; sent {
			out = append(out, f)
		}
	}
	return out
}
