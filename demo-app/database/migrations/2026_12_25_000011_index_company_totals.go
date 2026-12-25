package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// indexCompanyTotals lets SQLite and MySQL answer the list's Sum and Avg from
// an index. They read every live company, and MySQL looked each of 1,000,000
// up in the table for it: 1.3 s, and 0.16 s from this index. The same index
// serves the sort by employees, 1.7 s without it; the id after them is what
// the list breaks ties by.
//
// PostgreSQL reads the whole table in parallel for them, in 0.1 s, and has
// (deleted_at, employees) from 000010.
func indexCompanyTotals(ctx context.Context) error {
	if db.From(ctx).Dialect() == db.Postgres {
		return nil
	}
	return schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.Index("deleted_at", "employees", "id", "min_order")
	})
}
