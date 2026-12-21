package admin

import (
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/widget"
)

// What the panel reads out of its builders, which keep it out of their
// public API and hand it over through def.Bridges. Each is asserted once,
// as the program starts, before any request: a bridge left unset stops
// every program and test there, naming the type it lacks.
var widgetDef = def.Bridges.Widget.(func(widget.Widget) def.Widget)
