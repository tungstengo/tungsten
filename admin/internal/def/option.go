package def

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Option is one choice of a Select, Radio or CheckboxList field or of a
// Select filter: the value stored, and the label shown. column.Option,
// field.Option and filter.Option are this type.
type Option struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}

// SortOptions puts choices given as a map in order: by label, then value, as
// two equal labels must not swap places between loads, which a map's order
// would make them.
func SortOptions(opts []Option) {
	slices.SortFunc(opts, func(a, b Option) int {
		return cmp.Or(strings.Compare(a.Label, b.Label), strings.Compare(fmt.Sprint(a.Value), fmt.Sprint(b.Value)))
	})
}
