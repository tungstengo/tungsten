package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addCompanyDetails(ctx context.Context) error {
	err := schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.String("slug").Nullable()
		table.String("price_level").Nullable()
		table.String("tags").Nullable()
		table.Text("description").Nullable()
		table.SoftDeletes()
	})
	if err != nil {
		return err
	}
	return schema.Alter(ctx, "categories", func(table *schema.Blueprint) {
		table.String("color").Nullable()
	})
}
