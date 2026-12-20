package lg

import (
	"context"
	"strings"

	"go.laravel.com/schema"
)

// DateColumns are the columns of table that hold a date without a time (a
// DATE column, which Laravel for Go reads as midnight UTC), by the type the
// database gives them. A time that falls at midnight UTC looks the same once
// read, so only the column can say which it is. An unknown table ("") has
// none.
func DateColumns(ctx context.Context, table string) (map[string]bool, error) {
	out := map[string]bool{}
	if table == "" {
		return out, nil
	}
	columns, err := schema.Columns(ctx, table)
	if err != nil {
		return nil, err
	}
	for _, c := range columns {
		if strings.EqualFold(strings.TrimSpace(c.Type), "date") {
			out[c.Name] = true
		}
	}
	return out, nil
}
