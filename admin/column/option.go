package column

import "github.com/tungstengo/tungsten/admin/internal/def"

// Option is one choice of a Select, Radio or CheckboxList field or of a
// Select filter: Value is what is stored, Label what is shown.
// field.Option and filter.Option are this same type, so one list serves a
// form and a filter alike.
//
//	field.Select("size").Options([]column.Option{{Value: "s", Label: "Small"}, {Value: "l", Label: "Large"}})
type Option = def.Option
