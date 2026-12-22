package def

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Option is one choice of a Select, Radio or CheckboxList field or of a
// Select filter: the value stored, and the label shown. column.Option,
// field.Option and filter.Option are this type.
type Option struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}

// SortOptions puts choices given as a map in order: by label as a dictionary
// of the language does (Ç after C, not after Z), then value, as two equal
// labels must not swap places between loads, which a map's order would make
// them. An empty or unknown locale gets the order most languages share.
func SortOptions(opts []Option, locale string) {
	type keyed struct {
		Option
		key []byte
	}
	var buf collate.Buffer
	c := collate.New(language.Make(locale))
	all := make([]keyed, len(opts))
	for i, o := range opts {
		all[i] = keyed{o, c.KeyFromString(&buf, o.Label)}
	}
	slices.SortFunc(all, func(a, b keyed) int {
		return cmp.Or(bytes.Compare(a.key, b.key), strings.Compare(a.Label, b.Label), strings.Compare(fmt.Sprint(a.Value), fmt.Sprint(b.Value)))
	})
	for i := range all {
		opts[i] = all[i].Option
	}
}
