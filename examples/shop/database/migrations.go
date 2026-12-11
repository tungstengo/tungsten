// Package database creates the shop's tables and fills them with a few
// months of made-up trade.
package database

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

// Migrations are forward-only; their names never change once shipped.
var Migrations = []db.Migration{
	{Name: "2026_12_06_000000_create_users_table", Run: createUsers},
	{Name: "2026_12_06_000001_create_shop_tables", Run: createShop},
}

func createUsers(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.String("password")
		table.String("role").Default("clerk")
		table.RememberToken()
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	return session.CreateTable(ctx)
}

func createShop(ctx context.Context) error {
	steps := []struct {
		table string
		build func(*schema.Blueprint)
	}{
		{"categories", func(t *schema.Blueprint) {
			t.ID()
			t.String("name").Unique()
			t.Timestamps()
		}},
		{"products", func(t *schema.Blueprint) {
			t.ID()
			t.ForeignID("category_id").Constrained()
			t.String("name")
			t.String("sku").Unique()
			t.BigInteger("price")
			t.Integer("stock").Default(0)
			t.String("status").Default("draft")
			t.Boolean("featured").Default(false)
			t.String("tags").Nullable()
			t.Text("description").Nullable()
			t.SoftDeletes()
			t.Timestamps()
			// The list sorts and filters by these; with a trash, each
			// starts with deleted_at (see the admin README, "Large tables").
			t.Index("deleted_at", "created_at")
			t.Index("deleted_at", "name")
			t.Index("deleted_at", "price")
			t.Index("deleted_at", "stock")
			t.Index("deleted_at", "status")
		}},
		{"customers", func(t *schema.Blueprint) {
			t.ID()
			t.String("name")
			t.String("email").Unique()
			t.String("phone").Nullable()
			t.String("city")
			t.Boolean("newsletter").Default(false)
			t.Timestamps()
			t.Index("created_at")
		}},
		{"orders", func(t *schema.Blueprint) {
			t.ID()
			t.String("number").Unique()
			t.ForeignID("customer_id").Constrained()
			t.String("status")
			t.BigInteger("total")
			t.String("payment_method")
			t.String("coupon").Nullable()
			t.Text("address").Nullable()
			t.Text("notes").Nullable()
			t.Timestamp("placed_at")
			t.Timestamp("shipped_at").Nullable()
			t.Timestamps()
			t.Index("placed_at")
			t.Index("status", "placed_at")
		}},
		{"order_items", func(t *schema.Blueprint) {
			t.ID()
			t.ForeignID("order_id").Constrained().CascadeOnDelete()
			t.ForeignID("product_id").Constrained()
			t.Integer("quantity")
			t.BigInteger("unit_price")
			t.Timestamps()
		}},
		{"coupons", func(t *schema.Blueprint) {
			t.ID()
			t.String("code").Unique()
			t.Integer("percent")
			t.BigInteger("min_order").Nullable()
			t.Timestamp("valid_until").Nullable()
			t.Boolean("active").Default(true)
			t.Timestamps()
		}},
	}
	for _, s := range steps {
		if err := schema.Create(ctx, s.table, s.build); err != nil {
			return err
		}
	}
	return nil
}
