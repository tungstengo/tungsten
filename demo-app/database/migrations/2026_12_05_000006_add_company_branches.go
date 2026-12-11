package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addCompanyBranches adds a company's branches, a JSON list kept by the
// panel's Repeater field.
func addCompanyBranches(ctx context.Context) error {
	return schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.Text("branches").Nullable()
	})
}
