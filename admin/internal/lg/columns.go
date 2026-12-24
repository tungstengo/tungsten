// Package lg holds the code that depends on how Laravel for Go maps models to
// tables, so a change in the beta framework is fixed in one place.
package lg

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unicode"

	"go.laravel.com/date"
)

// Values returns the given columns of a model value (a struct or a pointer to
// one), keyed by column name. Columns the model has no field for are left
// out. Field-to-column mapping follows Laravel for Go: a db tag names the
// column, otherwise the field name in snake case (UserID → user_id).
func Values(model any, columns []string) map[string]any {
	v := reflect.Indirect(reflect.ValueOf(model))
	if v.Kind() != reflect.Struct {
		return nil
	}

	index := fieldIndex(v.Type())
	out := make(map[string]any, len(columns))
	for _, c := range columns {
		path, ok := index[c]
		if !ok {
			continue
		}
		out[c] = plain(v.FieldByIndex(path))
	}
	return out
}

// Stored is Values with each field as the model holds it, a nil pointer
// included, for a write.
func Stored(model any, columns []string) map[string]any {
	v := reflect.Indirect(reflect.ValueOf(model))
	index := fieldIndex(v.Type())
	out := make(map[string]any, len(columns))
	for _, c := range columns {
		if path, ok := index[c]; ok {
			out[c] = v.FieldByIndex(path).Interface()
		}
	}
	return out
}

// Columns are the model type's columns, sorted.
func Columns(t reflect.Type) []string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return slices.Sorted(maps.Keys(fieldIndex(t)))
}

// HasColumn reports whether the model type T has a field for column.
func HasColumn(t reflect.Type, column string) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	_, ok := fieldIndex(t)[column]
	return ok
}

var indexes sync.Map // reflect.Type → map[string][]int

// fieldIndex maps each column of a model type to its field's index path,
// as Laravel for Go maps them: a db tag names the column, otherwise the
// field name in snake case; db:"-" and model-tagged fields are not columns;
// a field tagged db:",embed" (or db:"name,embed") stands for its struct's
// columns, prefixed with its own column name and "_" (Total → total_amount),
// and an anonymous struct field for its struct's columns, unprefixed.
func fieldIndex(t reflect.Type) map[string][]int {
	if cached, ok := indexes.Load(t); ok {
		return cached.(map[string][]int)
	}
	index := map[string][]int{}
	addColumns(index, t, nil, "")
	indexes.Store(t, index)
	return index
}

func addColumns(index map[string][]int, t reflect.Type, at []int, prefix string) {
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || f.Tag.Get("model") != "" {
			continue
		}
		name, options, _ := strings.Cut(f.Tag.Get("db"), ",")
		if name == "-" {
			continue
		}
		path := append(append([]int(nil), at...), i)
		embed := slices.Contains(strings.Split(options, ","), "embed")
		if f.Type.Kind() == reflect.Struct && (embed || (f.Anonymous && name == "")) {
			inner := prefix
			if embed {
				if name == "" {
					name = SnakeCase(f.Name)
				}
				inner += name + "_"
			}
			addColumns(index, f.Type, path, inner)
			continue
		}
		if name == "" {
			name = SnakeCase(f.Name)
		}
		index[prefix+name] = path
	}
}

// plain unwraps pointers so nil becomes null and *string becomes a string.
func plain(v reflect.Value) any {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	return v.Interface()
}

// SnakeCase converts a Go field name to Laravel for Go's column name:
// UserID → user_id, GitHubToken → git_hub_token, HTMLBody → html_body.
func SnakeCase(name string) string {
	runes := []rune(name)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 {
			prevLower := unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if prevLower || (unicode.IsUpper(runes[i-1]) && nextLower) {
				b.WriteByte('_')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// FieldType is the type of the model type's field for column, without its
// pointer: a *time.Time is a time.Time.
func FieldType(t reflect.Type, column string) (reflect.Type, bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	path, ok := fieldIndex(t)[column]
	if !ok {
		return nil, false
	}
	ft := t.FieldByIndex(path).Type
	for ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	return ft, true
}

// IsInteger reports whether the model type's field for column holds a
// whole number (int64, *int, ...), so a form can reject 2.5 before Set
// would fail on it.
func IsInteger(t reflect.Type, column string) bool {
	ft, ok := FieldType(t, column)
	if !ok {
		return false
	}
	switch ft.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}

// NeedsDay reports whether column is a plain date.Date, which has no way to
// be empty: the framework writes 0000-00-00 for one, and cannot read the row
// again.
func NeedsDay(t reflect.Type, column string) bool {
	if t == nil || t.Kind() != reflect.Struct {
		return false
	}
	path, ok := fieldIndex(t)[column]
	return ok && t.FieldByIndex(path).Type == reflect.TypeFor[date.Date]()
}
