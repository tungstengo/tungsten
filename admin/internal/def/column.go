package def

import "go.laravel.com/web"

// Column is a list column as the browser receives it in the schema.
type Column struct {
	Type string `json:"type"`
	// Component names a React component the app registered with
	// window.Admin.register("column", name, ...).
	Component  string            `json:"component,omitempty"`
	Name       string            `json:"name"`
	Label      string            `json:"label"`
	Sortable   bool              `json:"sortable,omitempty"`
	Searchable bool              `json:"searchable,omitempty"`
	Map        map[string]string `json:"map,omitempty"`
	Since      bool              `json:"since,omitempty"`
	// Resource and Display are set on Relation columns.
	Resource string `json:"resource,omitempty"`
	Display  string `json:"display,omitempty"`
	// Disk is set on Image columns: the storage disk the path is on.
	Disk string `json:"disk,omitempty"`
	// Summary lists the totals shown under a Number column: "sum", "avg".
	Summary []string `json:"summary,omitempty"`
	// Editable lets the user change the value in the table, through the
	// form field of the same name.
	Editable bool `json:"editable,omitempty"`
	// Tones colour a Badge by meaning, value → tone; see Tones.
	Tones map[string]string `json:"tones,omitempty"`
	// Shared is a Tags column's tag pool when the panel keeps the tags.
	Shared string `json:"shared,omitempty"`
	// Currency is a Money column's ISO 4217 code.
	Currency string `json:"currency,omitempty"`
	// Whole rounds a Money column to whole amounts; see Whole.
	Whole bool `json:"whole,omitempty"`
	// Hidden columns start unticked in the table's column picker.
	Hidden bool `json:"hidden,omitempty"`
	// Help is a Section's line under its title.
	Help string `json:"help,omitempty"`
	// Columns is a detail Section's grid, 1 to 4 columns on wide screens.
	Columns int `json:"columns,omitempty"`
	// Span is how many of its Section's columns a value takes.
	Span int `json:"span,omitempty"`
	// Visible, when set, decides per request whether the user may see the
	// column at all; the browser never needs it.
	Visible func(r *web.Request) bool `json:"-"`
	// Pivot is set on BelongsToMany columns; the browser never needs it.
	Pivot *Pivot `json:"-"`
}

// Pivot names a many-to-many link table: Own holds this resource's id,
// Related the other resource's, e.g. company_feature(company_id, feature_id).
type Pivot struct {
	Table, Own, Related string
}
