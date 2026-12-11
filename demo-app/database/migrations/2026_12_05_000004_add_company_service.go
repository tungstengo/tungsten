package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addCompanyService adds delivery, head count and opening hours (a JSON
// list of day and hours pairs) to companies.
func addCompanyService(ctx context.Context) error {
	return schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.Boolean("delivery").Default(false)
		table.Integer("delivery_km").Nullable()
		table.Integer("employees").Nullable()
		table.Text("hours").Nullable()
	})
}
