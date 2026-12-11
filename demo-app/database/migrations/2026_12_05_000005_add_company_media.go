package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addCompanyMedia adds a photo gallery (a JSON list of paths) and a
// formatted campaign text to companies.
func addCompanyMedia(ctx context.Context) error {
	return schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.Text("photos").Nullable()
		table.Text("campaign").Nullable()
	})
}
