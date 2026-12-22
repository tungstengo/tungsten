package admin

import (
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

type (
	pageParts  = def.PageParts[page.Block]
	blockParts = def.BlockParts[widget.Widget, column.Column, field.Field, action.Handler]
)

// What the panel reads out of its builders, which keep it out of their
// public API and hand it over through def.Bridges. Each is asserted once,
// as the program starts, before any request: a bridge left unset stops
// every program and test there, naming the type it lacks.
var (
	widgetDef = def.Bridges.Widget.(func(widget.Widget) def.Widget)
	filterDef = def.Bridges.Filter.(func(filter.Filter) def.Filter)
	columnDef = def.Bridges.Column.(func(column.Column) def.Column)
	fieldDef  = def.Bridges.Field.(func(field.Field) def.Field)
	readField = def.Bridges.FieldParts.(func(field.Field) def.FieldParts[field.Field])
	// withoutUnique is the field without its Unique rule.
	withoutUnique = def.Bridges.FieldWithoutUnique.(func(field.Field) field.Field)
	readAction    = def.Bridges.Action.(func(action.Action) def.ActionParts[field.Field, action.Handler])
	readPage      = def.Bridges.Page.(func(page.Page) pageParts)
	readBlock     = def.Bridges.Block.(func(page.Block) blockParts)
)
