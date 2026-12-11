package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addCompanyOrders adds the order details: a minimum order in cents, the
// opening time and the payment methods taken (a JSON array).
func addCompanyOrders(ctx context.Context) error {
	return schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
		table.BigInteger("min_order").Nullable()
		table.String("opens_at").Nullable()
		table.Text("payments").Nullable()
		table.Index("deleted_at", "min_order") // the list sorts by it
	})
}
