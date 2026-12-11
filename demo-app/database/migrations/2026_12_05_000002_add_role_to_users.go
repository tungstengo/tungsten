package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addRoleToUsers replaces the is_admin flag with a role: admin, editor or
// viewer; no role means no panel access.
func addRoleToUsers(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("role").Nullable()
		table.DropColumn("is_admin")
	})
}
