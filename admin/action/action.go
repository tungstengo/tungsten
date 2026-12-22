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
	"slices"
	"time"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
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
// Number as float64, a Money as int64 minor units, a Toggle as bool, a Date or DateTime as time.Time (a
// Date's midnight, in UTC), a BelongsTo's id as string, Tags as a
// comma-separated string. A field left empty is missing.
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

// Time is a Date's or DateTime's value; ok is false when it is missing. A
// Date is midnight UTC of its day: date.Of(t) gives the day itself.
func (v Values) Time(name string) (t time.Time, ok bool) {
	t, ok = v[name].(time.Time)
	return t, ok
}

// InvalidError is a handler's refusal of one of the Form's fields; make it
// with Invalid.
type InvalidError struct {
	Field   string
	Message string
}

func (e *InvalidError) Error() string { return e.Message }

// Invalid refuses what the user gave in one field of the action's Form. The
// form stays open with the message under that field, for what only the
// handler can tell: a room already taken, a code already used.
//
//	return action.Result{}, action.Invalid("arrival", "No room is free on these nights.")
//
// To refuse the action as a whole, return auth.Deny.
func Invalid(field, message string) error {
	return &InvalidError{Field: field, Message: message}
}

// Result is what an action tells the user.
type Result struct {
	// Message is shown when the action succeeds, such as "3 companies
	// published".
	Message string
	// Redirect, a path on this site ("/" or "/orders/7"), is where the
	// browser goes when the action succeeds, as a full page load. Anything
	// else (another site, "//host") is ignored.
	Redirect string
}

// Message is a Result with a message, formatted like fmt.Sprintf.
func Message(format string, args ...any) Result {
	return Result{Message: fmt.Sprintf(format, args...)}
}

// Redirect is a Result that sends the browser to path, a path on this
// site, when the action succeeds.
func Redirect(path string) Result {
	return Result{Redirect: path}
}

// fieldDef reads a form field's definition through def.Bridges, as the
// panel does.
var fieldDef = def.Bridges.Field.(func(field.Field) def.Field)

// Action is one action. Build it with Bulk, Row or Header.
type Action struct {
	spec    Spec
	handler Handler
	fields  []field.Field
	when    []def.Condition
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
	Form []def.Field `json:"form,omitempty"`
	// FromRecord opens the Form on one record with that record's values.
	FromRecord bool `json:"from_record,omitempty"`
	// Icon names one of the panel's icons, shown beside the action's label.
	Icon string `json:"icon,omitempty"`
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

// Icon shows one of the panel's icons beside the action in a menu, by its
// name, as Meta.Icon does ("tag", "mail", "wallet"). admin:doctor names one
// the panel does not carry; the menu then shows a circle.
func (a Action) Icon(name string) Action {
	a.spec.Icon = name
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
	a.spec.Form = make([]def.Field, len(fields))
	for i, f := range fields {
		a.spec.Form[i] = fieldDef(f)
	}
	return a
}

// FromRecord opens the Form, run on one record, with the record's values:
// a field named like a column of the model starts with that column's
// value. A ReadOnly field shows it and is never sent back, so the form
// can show what the action is about beside what it asks:
//
//	action.Row("answer", "Answer").FromRecord().Form(
//		field.Textarea("text").Label("Review").ReadOnly(),
//		field.Textarea("reply").Label("Your answer"),
//	)
//
// The values are read only for a user who may run the action on that
// record and view it. Run on several records, the Form opens empty.
func (a Action) FromRecord() Action { a.spec.FromRecord = true; return a }

// When offers the action on a record only while the record's column holds
// one of values: "Check in" for a stay still to come, "Publish" for a
// draft.
//
//	action.Row("check_in", "Check in").When("status", "confirmed")
//
// A row's menu and the record's page leave the action out where it does
// not hold, and the server refuses to run it there, whatever the browser
// sends; for a bulk action, one selected record it does not hold for
// refuses the whole run. Called more than once, every condition must hold.
// The column need not be in the table: the panel reads it on its own and
// sends only which actions apply.
func (a Action) When(column string, values ...any) Action {
	a.when = append(slices.Clone(a.when), def.Condition{Field: column, Values: values})
	return a
}

// Conditions returns the action's When rules.
func (a Action) Conditions() []def.Condition { return a.when }

// Holds tells whether a record, by its column values, meets the action's
// When rules. A value matches as text, so 1 matches "1" and true "true".
func (a Action) Holds(record map[string]any) bool {
	for _, c := range a.when {
		v := record[c.Field]
		if v == nil {
			v = ""
		}
		if !slices.ContainsFunc(c.Values, func(want any) bool { return fmt.Sprint(want) == fmt.Sprint(v) }) {
			return false
		}
	}
	return true
}

// Fields returns the action's Form fields.
func (a Action) Fields() []field.Field { return a.fields }

// Spec returns the action's description for the schema.
func (a Action) Spec() Spec { return a.spec }

// Handler returns the function that runs the action.
func (a Action) Handler() Handler { return a.handler }
