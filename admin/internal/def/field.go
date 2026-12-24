package def

import (
	"regexp"

	"go.laravel.com/web"
)

// Field is a form field as the browser receives it in the schema.
type Field struct {
	Type string `json:"type"`
	// Component names a React component the app registered with
	// window.Admin.register("field", name, ...), drawn instead of the
	// built-in input.
	Component   string   `json:"component,omitempty"`
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Help        string   `json:"help,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []Option `json:"options,omitempty"`
	// ByLabel is set for Options given as a map: they stand in the order of
	// their labels, in each language.
	ByLabel    bool `json:"-"`
	Searchable bool `json:"searchable,omitempty"`
	// Resource and Display are set on BelongsTo and BelongsToMany fields.
	Resource string `json:"resource,omitempty"`
	Display  string `json:"display,omitempty"`
	// Pivot is set on BelongsToMany fields; the browser never needs it.
	Pivot *Pivot `json:"-"`
	// Image, Disk and MaxKB are set on File fields; Multiple and MaxFiles
	// on a File field that holds a list of files.
	Multiple bool   `json:"multiple,omitempty"`
	MaxFiles int    `json:"max_files,omitempty"`
	Image    bool   `json:"image,omitempty"`
	Disk     string `json:"disk,omitempty"`
	// Private files are shown by the panel itself, to who may see the record.
	Private bool `json:"-"`
	MaxKB   int  `json:"max_kb,omitempty"`
	// Keys are a KeyValue field's suggested keys, filled in on create.
	Keys []string `json:"keys,omitempty"`
	// KeyLabel and ValueLabel head a KeyValue field's two columns.
	KeyLabel   string `json:"key_label,omitempty"`
	ValueLabel string `json:"value_label,omitempty"`
	// CurrentPassword marks a password field that asks for the signed-in
	// user's own, to be checked and not kept.
	CurrentPassword bool `json:"current_password,omitempty"`
	// From is the field a Slug field is generated from.
	From string `json:"from,omitempty"`
	// Translatable fields keep one value per Config.ContentLocales language.
	Translatable bool `json:"translatable,omitempty"`
	// Shared is a Tags field's tag pool when the panel keeps its tags; see
	// Shared.
	Shared string `json:"shared,omitempty"`
	// Currency is a Money field's ISO 4217 code.
	Currency string `json:"currency,omitempty"`
	// Width is "half" for a field that shares its row with its neighbour.
	Width string `json:"width,omitempty"`
	// Columns is a Section's grid, 1 to 4 columns on wide screens.
	Columns int `json:"columns,omitempty"`
	// Span is how many of its section's columns a field takes.
	Span int `json:"span,omitempty"`
	// Fields are a Repeater's sub-fields; MinItems and MaxItems bound how
	// many items it holds; AddLabel names its add button; ItemLabel is the
	// sub-field whose value titles each item.
	Fields    []Field `json:"fields,omitempty"`
	MinItems  int     `json:"min_items,omitempty"`
	MaxItems  int     `json:"max_items,omitempty"`
	AddLabel  string  `json:"add_label,omitempty"`
	ItemLabel string  `json:"item_label,omitempty"`
	// Default fills the field on the create form, and is written when a
	// create request leaves the field out.
	Default any `json:"default,omitempty"`
	// ReadOnly fields are shown but never written; on create a read-only
	// field with a Default writes it.
	ReadOnly bool `json:"read_only,omitempty"`
	// When shows the field, and accepts its value, only while another
	// field holds one of the listed values.
	When *Condition `json:"when,omitempty"`
	// Only is "create" or "edit" for a field shown on one form only.
	Only string `json:"only,omitempty"`
	// Visible, when set, decides per request whether the user may see and
	// write the field at all.
	Visible func(r *web.Request) bool `json:"-"`
	Rules   Rules                     `json:"rules"`
}

// Rules are the field's validation rules; the frontend uses them for hints,
// and the server checks them on every save.
type Rules struct {
	Required bool     `json:"required,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Email    bool     `json:"email,omitempty"`
	Regex    string   `json:"regex,omitempty"`
	// Unique is "table.column": no other row may hold the same value.
	Unique string `json:"unique,omitempty"`
}

// Condition is a VisibleWhen rule: Field must hold one of Values.
type Condition struct {
	Field  string `json:"field"`
	Values []any  `json:"values"`
	// Not turns it around: it holds while the field has none of Values.
	Not bool `json:"not,omitempty"`
}

// IsInput reports whether the field writes a column; layout markers
// (Section, Tab, Step) do not.
func (f Field) IsInput() bool {
	switch f.Type {
	case "section", "tab", "step":
		return false
	}
	return true
}

// MinorDigits is how many digits a Money field's currency has after the
// point.
func (f Field) MinorDigits() int { return MinorDigits(f.Currency) }

// FieldParts is what the panel reads out of a field.Field besides its
// definition. F is field.Field, which this package may not import.
type FieldParts[F any] struct {
	// Pattern is the compiled Regex rule, or nil.
	Pattern *regexp.Regexp
	// Children are a Repeater's sub-fields.
	Children []F
}
