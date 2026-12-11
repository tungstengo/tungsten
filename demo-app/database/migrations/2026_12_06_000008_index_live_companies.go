package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// indexLiveCompanies replaces 000007's one-column indexes with ones that
// start with deleted_at. Every list of a table with a trash asks for
// "deleted_at is null", and with a deleted_at index of its own SQLite took
// that one (it rules out almost nothing) and then sorted the whole table:
// 140 ms for page 1 of 100,000 rows, 2.3 s of 1,000,000. With the pair
// (deleted_at, created_at) the same page reads 25 index entries: 0.2 ms.
//
// The rule for your own tables: on a table with soft deletes, start each
// index the list sorts or filters by with deleted_at.
func indexLiveCompanies(ctx context.Context) error {
	columns := []string{"created_at", "name", "city", "category_id", "published"}
	return schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.DropIndex("companies_deleted_at_index")
		for _, c := range columns {
			// MySQL needs an index that starts with a foreign key's
			// column, so category_id keeps its own.
			if c != "category_id" {
				table.DropIndex("companies_" + c + "_index")
			}
			table.Index("deleted_at", c)
		}
	})
}
