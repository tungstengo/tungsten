// Package action describes what a user can do to selected records of a
// list, beyond editing them one by one.
//
//	action.Bulk("publish", "Publish").Confirm("Publish the selected companies?").Handle(publish)
//	action.Row("duplicate", "Duplicate").Handle(duplicate)
//
// A handler receives the request and an Input (the selected records' keys,
// typed like the model's id field, and the Form's checked values) and
// returns a Result with the message the user sees.
package action

import (
	"fmt"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
)

// Handler runs an action. It has one shape for every kind of action, with
// a Form or without, on records or on none; what it receives and returns
// are structs, so the panel can give them more later without breaking it.
type Handler func(r *web.Request, in Input) (Result, error)

// Input is what an action runs on.
type Input struct {
	// IDs are the selected records' keys; nil for a Header action.
	IDs []any
	// Values are the Form's fields, checked against their rules; empty
	// without a Form.
	Values Values
}

// Values are a Form's checked values, by field name: a Text as string, a
// Number as float64, a Toggle as bool, a BelongsTo's id as string, Tags as
// a comma-separated string. A field left empty is missing.
type Values map[string]any

// String is a value as text; "" when it is missing.
func (v Values) String(name string) string {
	if x, ok := v[name]; ok && x != nil {
		return fmt.Sprint(x)
	}
	return ""
}

// Float is a Number's value; ok is false when it is missing.
func (v Values) Float(name string) (n float64, ok bool) {
	n, ok = v[name].(float64)
	return n, ok
}

// Bool is a Toggle's value; false when it is missing.
func (v Values) Bool(name string) bool {
	b, _ := v[name].(bool)
	return b
}

// Result is what an action tells the user.
type Result struct {
	// Message is shown when the action succeeds, such as "3 companies
	// published".
	Message string
}

// Message is a Result with a message, formatted like fmt.Sprintf.
func Message(format string, args ...any) Result {
	return Result{Message: fmt.Sprintf(format, args...)}
}

// Action is one action. Build it with Bulk, Row or Header.
type Action struct {
	spec    Spec
	handler Handler
	fields  []field.Field
}

// Spec is the action as the panel's frontend receives it in the schema.
type Spec struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Bulk  bool   `json:"bulk"`
	Row   bool   `json:"row"`
	// Header actions are buttons above the list, run on no record.
	Header      bool   `json:"header,omitempty"`
	Confirm     string `json:"confirm,omitempty"`
	Destructive bool   `json:"destructive,omitempty"`
	// Trash actions are offered only in a SoftDeletes resource's trash.
	Trash bool `json:"trash,omitempty"`
	// Form is the input the action asks for before it runs.
	Form []field.Spec `json:"form,omitempty"`
}

// Header is a button above the list, beside New, run on the resource as a
// whole rather than on records: import from a supplier, recalculate prices,
// send a newsletter. Its Input has no IDs; it may ask for input with Form
// and be confirmed with Confirm. Can is asked with OpAction and no record.
func Header(name, label string) Action {
	return Action{spec: Spec{Name: name, Label: label, Header: true}}
}

// Bulk is an action on the records selected in the list.
func Bulk(name, label string) Action {
	return Action{spec: Spec{Name: name, Label: label, Bulk: true}}
}

// Row is an action in each row's menu, run on that one record.
func Row(name, label string) Action {
	return Action{spec: Spec{Name: name, Label: label, Row: true}}
}

// AlsoRow offers a Bulk action in each row's menu too.
func (a Action) AlsoRow() Action { a.spec.Row = true; return a }

// Confirm asks before running. An empty question uses the panel's default.
func (a Action) Confirm(question ...string) Action {
	a.spec.Confirm = "default"
	if len(question) > 0 && question[0] != "" {
		a.spec.Confirm = question[0]
	}
	return a
}

// Destructive styles the action as dangerous, in red, and asks first.
func (a Action) Destructive() Action {
	a.spec.Destructive = true
	if a.spec.Confirm == "" {
		a.spec.Confirm = "default"
	}
	return a
}

// InTrash offers the action only while the list shows trashed records.
func (a Action) InTrash() Action { a.spec.Trash = true; return a }

// Handle sets the function that runs the action.
func (a Action) Handle(h Handler) Action { a.handler = h; return a }

// Form asks for input before the action runs, in a dialog with these
// fields; the server checks them like a form's, and Handle gets them in
// Input.Values.
//
//	action.Bulk("move", "Move to category").
//		Form(field.BelongsTo("category_id", "categories").Required()).
//		Handle(func(r *web.Request, in action.Input) (action.Result, error) { ... })
func (a Action) Form(fields ...field.Field) Action {
	a.fields = fields
	a.spec.Form = make([]field.Spec, len(fields))
	for i, f := range fields {
		a.spec.Form[i] = f.Spec()
	}
	return a
}

// Fields returns the action's Form fields.
func (a Action) Fields() []field.Field { return a.fields }

// Spec returns the action's description for the schema.
func (a Action) Spec() Spec { return a.spec }

// Handler returns the function that runs the action.
func (a Action) Handler() Handler { return a.handler }
