package page

import (
	"fmt"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/widget"
)

// Block is one part of a page. Build it with Widgets, Markdown,
// MarkdownFunc, Table or Form.
type Block struct {
	spec    BlockSpec
	widgets []widget.Widget
	text    func(*web.Request) (string, error)
	columns []column.Column
	rows    func(*web.Request) ([]map[string]any, error)
	fields  []field.Field
	handle  action.Handler
}

// BlockSpec is the block as the frontend receives it, before its data.
type BlockSpec struct {
	Type        string `json:"type"` // widgets, markdown, table or form
	Name        string `json:"name,omitempty"`
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
	Half        bool   `json:"half,omitempty"`
	// Submit is a form's button; Confirm, when set, is asked before it runs.
	Submit  string `json:"submit,omitempty"`
	Confirm string `json:"confirm,omitempty"`
	// Empty is a table's text when it has no rows.
	Empty string `json:"empty,omitempty"`
}

// Widgets shows stats and charts, as on the dashboard.
func Widgets(widgets ...widget.Widget) Block {
	return Block{spec: BlockSpec{Type: "widgets"}, widgets: widgets}
}

// Markdown shows fixed text: headings, paragraphs, lists, links, code.
// The text is escaped before it is formatted, so it never carries HTML.
func Markdown(text string) Block {
	return MarkdownFunc(func(*web.Request) (string, error) { return text, nil })
}

// MarkdownFunc shows text computed on each load.
func MarkdownFunc(fn func(*web.Request) (string, error)) Block {
	return Block{spec: BlockSpec{Type: "markdown"}, text: fn}
}

// Table shows rows computed by fn, each a map from a column's name to its
// value, under the columns set with Columns. Columns format values as in a
// resource's list (Number, Date, Badge, Boolean, ...); Relation, Image and
// BelongsToMany columns need a resource and are refused at startup.
func Table(label string, fn func(*web.Request) ([]map[string]any, error)) Block {
	return Block{spec: BlockSpec{Type: "table", Label: label}, rows: fn}
}

// With sets what a block holds: a Table's columns or a Form's fields.
// (Columns(n) elsewhere means a grid's width, so contents go here.)
func (b Block) With(parts ...any) Block {
	for _, p := range parts {
		switch v := p.(type) {
		case column.Column:
			b.columns = append(b.columns, v)
		case field.Field:
			b.fields = append(b.fields, v)
		default:
			panic(fmt.Sprintf("page: With takes column.Column or field.Field values, not %T", p))
		}
	}
	return b
}

// EmptyText is shown by a Table with no rows.
func (b Block) EmptyText(text string) Block { b.spec.Empty = text; return b }

// Form is a form with a button. Its fields (set with Fields) are checked
// with their rules, then fn runs like an action's Handle, with the values
// in Input.Values, and returns the message shown to the user. name tells
// the page's forms apart in the request.
func Form(name, label string, fn action.Handler) Block {
	return Block{spec: BlockSpec{Type: "form", Name: name, Label: label}, handle: fn}
}

// Submit labels a Form's button; the default is the form's label.
func (b Block) Submit(label string) Block { b.spec.Submit = label; return b }

// Confirm asks the user before a Form runs, e.g. for one that sends mail;
// with no question, the panel's default one. A Form's fields go in With;
// sections lay them out, and BelongsTo, BelongsToMany, File, Tab and Step
// fields are refused at startup.
func (b Block) Confirm(question ...string) Block {
	b.spec.Confirm = "Run this?"
	if len(question) > 0 && question[0] != "" {
		b.spec.Confirm = question[0]
	}
	return b
}

// Description adds a line under the block's label.
func (b Block) Description(text string) Block { b.spec.Description = text; return b }

// Half lets the block share its row with the next Half block.
func (b Block) Half() Block { b.spec.Half = true; return b }

// Spec returns the block's description.
func (b Block) Spec() BlockSpec { return b.spec }

// WidgetList returns a Widgets block's widgets.
func (b Block) WidgetList() []widget.Widget { return b.widgets }

// Text runs a Markdown block's function.
func (b Block) Text(r *web.Request) (string, error) {
	if b.text == nil {
		return "", nil
	}
	return b.text(r)
}

// ColumnList returns a Table's columns.
func (b Block) ColumnList() []column.Column { return b.columns }

// Rows runs a Table's function.
func (b Block) Rows(r *web.Request) ([]map[string]any, error) {
	if b.rows == nil {
		return nil, nil
	}
	return b.rows(r)
}

// FieldList returns a Form's fields.
func (b Block) FieldList() []field.Field { return b.fields }

// Handler returns a Form's function.
func (b Block) Handler() action.Handler { return b.handle }
