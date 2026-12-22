package def

import "go.laravel.com/web"

// Page is a page as the menu receives it.
type Page struct {
	// Slug is the page's address: {path}/p/{slug}.
	Slug        string `json:"slug"`
	Label       string `json:"label"`
	Icon        string `json:"icon,omitempty"`
	Group       string `json:"group,omitempty"`
	Description string `json:"description,omitempty"`
}

// Block is a page's block as the browser receives it, before its data.
type Block struct {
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
	// Text is a Markdown block's fixed text. It is sent as the block's data,
	// as a MarkdownFunc's is.
	Text string `json:"-"`
}

// PageParts is what the panel reads out of a page.Page. B is page.Block,
// which this package may not import.
type PageParts[B any] struct {
	Def    Page
	Blocks []B
	// Can decides who may open the page; nil when the page has none.
	Can func(*web.Request) error
}

// Allowed runs Can; a page without Can is allowed.
func (p PageParts[B]) Allowed(r *web.Request) error {
	if p.Can == nil {
		return nil
	}
	return p.Can(r)
}

// BlockParts is what the panel reads out of a page.Block. Its type
// parameters are the public types a block holds, which this package may
// not import: W is widget.Widget, C column.Column, F field.Field and H
// action.Handler.
type BlockParts[W, C, F, H any] struct {
	Def     Block
	Widgets []W
	Columns []C
	Fields  []F
	Handle  H
	// TextFunc is a Markdown block's function, RowsFunc a Table's; nil on
	// the other blocks.
	TextFunc func(*web.Request) (string, error)
	RowsFunc func(*web.Request) ([]map[string]any, error)
}

// Text runs a Markdown block's function; other blocks have no text.
func (b BlockParts[W, C, F, H]) Text(r *web.Request) (string, error) {
	if b.TextFunc == nil {
		return "", nil
	}
	return b.TextFunc(r)
}

// Rows runs a Table's function; other blocks have no rows.
func (b BlockParts[W, C, F, H]) Rows(r *web.Request) ([]map[string]any, error) {
	if b.RowsFunc == nil {
		return nil, nil
	}
	return b.RowsFunc(r)
}
