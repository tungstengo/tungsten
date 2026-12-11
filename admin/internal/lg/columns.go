// Package lg holds the code that depends on how Laravel for Go maps models to
// tables, so a change in the beta framework is fixed in one place.
package lg

import (
	"reflect"
	"strings"
	"sync"
	"unicode"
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
		i, ok := index[c]
		if !ok {
			continue
		}
		out[c] = plain(v.Field(i))
	}
	return out
}

// HasColumn reports whether the model type T has a field for column.
func HasColumn(t reflect.Type, column string) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	_, ok := fieldIndex(t)[column]
	return ok
}

var indexes sync.Map // reflect.Type → map[string]int

func fieldIndex(t reflect.Type) map[string]int {
	if cached, ok := indexes.Load(t); ok {
		return cached.(map[string]int)
	}

	index := map[string]int{}
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || f.Tag.Get("model") != "" {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("db"), ",")
		switch name {
		case "-":
			continue
		case "":
			name = SnakeCase(f.Name)
		}
		index[name] = i
	}

	indexes.Store(t, index)
	return index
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

// IsInteger reports whether the model type's field for column holds a
// whole number (int64, *int, ...), so a form can reject 2.5 before Set
// would fail on it.
func IsInteger(t reflect.Type, column string) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	i, ok := fieldIndex(t)[column]
	if !ok {
		return false
	}
	ft := t.Field(i).Type
	for ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	switch ft.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}
