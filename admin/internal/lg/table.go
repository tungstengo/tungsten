package lg

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"go.laravel.com/model"
)

var (
	tables      sync.Map // reflect.Type → string
	// selectTable finds the table after the first "from": v0.2 wrote
	// `select "t".* from "t"`, v0.3 names each column.
	selectTable = regexp.MustCompile(`^(?is:select)\s.*?\s(?i:from)\s+("(?:[^"]|"")+"|` + "`(?:[^`]|``)+`" + `|[A-Za-z0-9_]+)`)
)

// Table is model T's table name. Laravel for Go does not export it, so it
// is read from the "from" of the model's own query, once per type; "" if
// that shape ever changes.
func Table[T any](ctx context.Context) string {
	t := reflect.TypeFor[T]()
	if name, ok := tables.Load(t); ok {
		return name.(string)
	}
	sql, _, err := model.Query[T]().ToSQL(ctx)
	if err != nil {
		return ""
	}
	m := selectTable.FindStringSubmatch(sql)
	if m == nil {
		return ""
	}
	name := m[1]
	if q := name[0]; q == '"' || q == '`' {
		name = strings.ReplaceAll(name[1:len(name)-1], string(q)+string(q), string(q))
	}
	tables.Store(t, name)
	return name
}
