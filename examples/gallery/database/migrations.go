// Package database creates the dealership's tables and fills them with a
// lot of made-up cars, their photos and a few visitors' questions.
package database

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

// Migrations are forward-only; their names never change once shipped.
var Migrations = []db.Migration{
	{Name: "2026_12_11_000000_create_users_table", Run: createUsers},
	{Name: "2026_12_11_000001_create_gallery_tables", Run: createGallery},
}

func createUsers(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.String("password")
		table.RememberToken()
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	return session.CreateTable(ctx)
}

func createGallery(ctx context.Context) error {
	err := schema.Create(ctx, "makes", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("country")
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "cars", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("make_id").Constrained()
		table.String("model")
		table.String("slug").Unique()
		table.Integer("year")
		table.Integer("mileage")
		table.BigInteger("price")
		table.String("fuel")
		table.String("gearbox")
		table.String("body")
		table.String("color")
		table.String("status").Default("available")
		table.Boolean("featured").Default(false)
		table.Boolean("published").Default(false)
		table.Text("description").Nullable()
		table.Timestamp("sold_at").Nullable()
		table.Timestamps()
		// The public site lists published cars by status, newest first.
		table.Index("published", "status", "created_at")
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "inquiries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("car_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("email")
		table.String("phone").Nullable()
		table.Text("message")
		table.String("status").Default("new")
		table.Timestamps()
		table.Index("status", "created_at")
	})
}
