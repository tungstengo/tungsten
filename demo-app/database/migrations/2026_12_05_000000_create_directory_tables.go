package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDirectoryTables(ctx context.Context) error {
	err := schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "companies", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("category_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("city")
		table.String("phone")
		table.Boolean("published").Default(false)
		table.String("logo").Nullable()
		table.Timestamps()
	})
}
