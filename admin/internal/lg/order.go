package lg

import (
	"context"
	"reflect"

	"go.laravel.com/db"
)

// OrderText is an ORDER BY term for a text column, ascending or not, that
// ignores case, and whether one is needed. SQLite compares bytes by
// default, so "CX-5" came before "Camry"; PostgreSQL and MySQL sort by their
// collation, which already ignores case, and keep the column's index.
func OrderText(ctx context.Context, column string, desc bool) (string, bool) {
	if db.From(ctx).Dialect() != db.SQLite {
		return "", false
	}
	term := quote(db.SQLite, column) + " collate nocase"
	if desc {
		term += " desc"
	}
	return term, true
}

// IsText reports whether the model type's field for column holds text
// (string or *string).
func IsText(t reflect.Type, column string) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	path, ok := fieldIndex(t)[column]
	if !ok {
		return false
	}
	ft := t.FieldByIndex(path).Type
	for ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	return ft.Kind() == reflect.String
}
