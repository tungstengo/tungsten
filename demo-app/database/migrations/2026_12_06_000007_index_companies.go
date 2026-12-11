package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// indexCompanies indexes the columns the admin list sorts and filters by.
// Without them a large table is read whole for every page: index what your
// own lists sort and filter on.
func indexCompanies(ctx context.Context) error {
	return schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.Index("created_at")
		table.Index("name")
		table.Index("city")
		table.Index("category_id")
		table.Index("published")
		table.Index("deleted_at")
	})
}
