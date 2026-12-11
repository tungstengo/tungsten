package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAmenitiesTables adds amenities (Wi-Fi, parking...) and the pivot
// table linking any number of them to a company.
func createAmenitiesTables(ctx context.Context) error {
	err := schema.Create(ctx, "amenities", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "amenity_company", func(table *schema.Blueprint) {
		table.ForeignID("company_id").Constrained().CascadeOnDelete()
		table.ForeignID("amenity_id").Constrained().CascadeOnDelete()
		table.Primary("company_id", "amenity_id")
	})
}
