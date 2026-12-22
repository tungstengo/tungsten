// Package def holds what the panel reads out of its builders: the
// definition of each widget, column, field, filter, action and page, as
// the browser receives it and with the parts only the panel uses. It is
// internal, so none of it is the apps' API: the builder packages keep their
// definition in these types and hand it to the panel through Bridges.
//
// The JSON tags are the browser's contract. Custom components see part of
// it; the docs say which part (custom-components.md).
package def

// Bridges are the panel's way into its builders. The package that owns a
// builder sets its bridge from init, which Go runs before any code of the
// panel, as the panel imports that package. Each holds a function of the
// type its comment names; the panel asserts it to that type once, as the
// program starts, so a bridge left unset or of the wrong type stops every
// program and test at once rather than one request later.
var Bridges struct {
	// Widget is func(widget.Widget) Widget.
	Widget any
	// Filter is func(filter.Filter) Filter.
	Filter any
	// Column is func(column.Column) Column.
	Column any
	// Field is func(field.Field) Field; FieldParts is
	// func(field.Field) FieldParts[field.Field], and FieldWithoutUnique
	// func(field.Field) field.Field, the field without its Unique rule.
	Field              any
	FieldParts         any
	FieldWithoutUnique any
	// Action is func(action.Action) ActionParts[field.Field,
	// action.Handler].
	Action any
	// Page is func(page.Page) PageParts[page.Block].
	Page any
	// Block is func(page.Block) BlockParts[widget.Widget, column.Column,
	// field.Field, action.Handler].
	Block any
}
