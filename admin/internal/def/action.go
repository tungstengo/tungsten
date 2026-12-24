package def

import (
	"fmt"
	"slices"

	"go.laravel.com/web"
)

// Action is an action as the browser receives it in the schema.
type Action struct {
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
	Form []Field `json:"form,omitempty"`
	// FromRecord opens the Form on one record with that record's values.
	FromRecord bool `json:"from_record,omitempty"`
	// Icon names one of the panel's icons, shown beside the action's label.
	Icon string `json:"icon,omitempty"`
	// Visible decides per request whether this user gets the action; nil
	// means everyone. A func, so it never reaches the browser.
	Visible func(r *web.Request) bool `json:"-"`
}

// ActionParts is what the panel reads out of an action.Action. F is
// field.Field and H action.Handler, which this package may not import.
type ActionParts[F, H any] struct {
	Def    Action
	Fields []F
	Handle H
	// When are the action's When rules.
	When []Condition
}

// Holds tells whether a record, by its column values, meets the action's
// When rules. A value matches as text, so 1 matches "1" and true "true", and
// a column that holds nothing matches "".
func (a ActionParts[F, H]) Holds(record map[string]any) bool {
	for _, c := range a.When {
		v := record[c.Field]
		if v == nil {
			v = ""
		}
		if slices.ContainsFunc(c.Values, func(want any) bool { return fmt.Sprint(want) == fmt.Sprint(v) }) == c.Not {
			return false
		}
	}
	return true
}
