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

import (
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Page is one page in the panel's menu. Build it with New.
type Page struct {
	spec   def.Page
	blocks []Block
	can    func(*web.Request) error
}

// New returns an empty page at {path}/p/{slug}. A slug is lowercase
// letters, digits and dashes.
func New(slug, label string) Page {
	return Page{spec: def.Page{Slug: slug, Label: label}}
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

// The panel reads a page through def.Bridges; it is not the apps' API.
func init() {
	def.Bridges.Page = func(p Page) def.PageParts[Block] {
		return def.PageParts[Block]{Def: p.spec, Blocks: p.blocks, Can: p.can}
	}
}
