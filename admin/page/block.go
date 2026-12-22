package page

import (
	"fmt"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/widget"
)

// Block is one part of a page. Build it with Widgets, Markdown,
// MarkdownFunc, Table or Form.
type Block struct {
	spec    def.Block
	widgets []widget.Widget
	text    func(*web.Request) (string, error)
	columns []column.Column
	rows    func(*web.Request) ([]map[string]any, error)
	fields  []field.Field
	handle  action.Handler
}

// Widgets shows stats and charts, as on the dashboard.
func Widgets(widgets ...widget.Widget) Block {
	return Block{spec: def.Block{Type: "widgets"}, widgets: widgets}
}

// Markdown shows fixed text: headings, paragraphs, lists, links, code.
// The text is escaped before it is formatted, so it never carries HTML. Like
// a label, it is shown in the user's language when the app's lang files have
// it.
func Markdown(text string) Block {
	return Block{spec: def.Block{Type: "markdown", Text: text}}
}

// MarkdownFunc shows text computed on each load.
func MarkdownFunc(fn func(*web.Request) (string, error)) Block {
	return Block{spec: def.Block{Type: "markdown"}, text: fn}
}

// Table shows rows computed by fn, each a map from a column's name to its
// value, under the columns set with Columns. Columns format values as in a
// resource's list (Number, Date, Badge, Boolean, ...); Relation, Image and
// BelongsToMany columns need a resource and are refused at startup.
func Table(label string, fn func(*web.Request) ([]map[string]any, error)) Block {
	return Block{spec: def.Block{Type: "table", Label: label}, rows: fn}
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

// Form is a form with a button. Its fields (set with With) are checked
// with their rules, then fn runs like an action's Handle, with the values
// in Input.Values, and returns the message shown to the user. name tells
// the page's forms apart in the request.
func Form(name, label string, fn action.Handler) Block {
	return Block{spec: def.Block{Type: "form", Name: name, Label: label}, handle: fn}
}

// Submit labels a Form's button; the default is the form's label.
func (b Block) Submit(label string) Block { b.spec.Submit = label; return b }

// Confirm asks the user before a Form runs, e.g. for one that sends mail;
// with no question, the panel's default one. A Form's fields go in With;
// sections lay them out. A BelongsTo field picks a record of a registered
// resource, offering what that resource's list shows the user; BelongsToMany,
// File, Media, Tab and Step fields are refused at startup.
func (b Block) Confirm(question ...string) Block {
	b.spec.Confirm = "default"
	if len(question) > 0 && question[0] != "" {
		b.spec.Confirm = question[0]
	}
	return b
}

// Description adds a line under the block's label.
func (b Block) Description(text string) Block { b.spec.Description = text; return b }

// Half lets the block share its row with the next Half block.
func (b Block) Half() Block { b.spec.Half = true; return b }

// The panel reads a block through def.Bridges; it is not the apps' API.
func init() {
	def.Bridges.Block = func(b Block) def.BlockParts[widget.Widget, column.Column, field.Field, action.Handler] {
		return def.BlockParts[widget.Widget, column.Column, field.Field, action.Handler]{
			Def: b.spec, Widgets: b.widgets, Columns: b.columns, Fields: b.fields, Handle: b.handle,
			TextFunc: b.text, RowsFunc: b.rows,
		}
	}
}
