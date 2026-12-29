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
// refused as a whole.
func failRecord(err error, fields ...field.Field) *web.Response {
	if errors.Is(err, errNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	refused := refusals(err)
	if len(refused) == 0 {
		return web.Fail(err)
	}
	shown, all := fieldErrors{}, []string{}
	for path, messages := range refused.All() {
		all = append(all, messages...)
		// A repeater's item is named by its path: lines.0.quantity.
		name, _, _ := strings.Cut(path, ".")
		if slices.ContainsFunc(fields, func(f field.Field) bool { return fieldDef(f).Name == name && fieldDef(f).Type != "hidden" }) {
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
