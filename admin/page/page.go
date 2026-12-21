// Package page describes the panel's own pages: a page of the app's choosing
// in the menu, built from blocks, for what is not a list of records: a
// report, a tool, a status board.
//
//	c.Pages = []page.Page{
//		page.New("reports", "Reports").Icon("chart").Blocks(
//			page.Markdown("Figures for the **current month**."),
//			page.Widgets(widget.TableCount("Companies", "companies")),
//			page.Table("Cities", citiesRows).With(
//				column.Text("city"), column.Number("companies"),
//			),
//			page.Form("recount", "Recount ratings", recount).With(
//				field.Select("city").Options(cities),
//			).Submit("Recount"),
//		),
//	}
//
// Every block's function runs on each page load, with the request, so it
// can scope what it shows to the signed-in user. A form's fields are checked
// with their rules before its function runs, as an action's form is.
package page

import "go.laravel.com/web"

// Page is one page in the panel's menu. Build it with New.
type Page struct {
	spec   Spec
	blocks []Block
	can    func(*web.Request) error
}

// Spec is the page as the menu receives it.
type Spec struct {
	// Slug is the page's address: {path}/p/{slug}.
	Slug        string `json:"slug"`
	Label       string `json:"label"`
	Icon        string `json:"icon,omitempty"`
	Group       string `json:"group,omitempty"`
	Description string `json:"description,omitempty"`
}

// New returns an empty page at {path}/p/{slug}. A slug is lowercase
// letters, digits and dashes.
func New(slug, label string) Page {
	return Page{spec: Spec{Slug: slug, Label: label}}
}

// Icon names the page's menu icon, as a resource's Meta.Icon does.
func (p Page) Icon(name string) Page { p.spec.Icon = name; return p }

// Group puts the page under a menu heading, with the resources of the
// same Group.
func (p Page) Group(name string) Page { p.spec.Group = name; return p }

// Description is a line under the page's title.
func (p Page) Description(text string) Page { p.spec.Description = text; return p }

// Can decides who may open the page and run its forms. Return nil to
// allow, or an auth.Deny error. Without Can every panel user may, or, when
// the panel has Roles, the Super role only. A page the user may not open
// is left out of their menu.
func (p Page) Can(fn func(*web.Request) error) Page { p.can = fn; return p }

// Blocks sets the page's content, top to bottom. Two Half blocks in a row
// share it on wide screens.
func (p Page) Blocks(blocks ...Block) Page { p.blocks = blocks; return p }

// Spec returns the page's description.
func (p Page) Spec() Spec { return p.spec }

// Content returns the page's blocks.
func (p Page) Content() []Block { return p.blocks }

// Guarded reports whether the page has its own Can.
func (p Page) Guarded() bool { return p.can != nil }

// Allowed runs Can; a page without Can is allowed.
func (p Page) Allowed(r *web.Request) error {
	if p.can == nil {
		return nil
	}
	return p.can(r)
}
