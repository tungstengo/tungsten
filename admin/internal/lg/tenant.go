package lg

import (
	"context"
	"sync"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The panel's tenant travels in the request so that code outside package
// admin (the widget helpers) can narrow raw table queries the same way the
// resources are narrowed.

type tenantKey struct{}

// TenantScope is the column a tenant is stored in and the current
// tenant's value.
type TenantScope struct {
	Column string
	ID     any
}

// WithTenant returns ctx carrying the current tenant.
func WithTenant(ctx context.Context, s TenantScope) context.Context {
	return context.WithValue(ctx, tenantKey{}, s)
}

// tenantTables remembers which tables have the tenant column; the schema
// does not change while the app runs.
var tenantTables sync.Map

// InTenant narrows a query on table to the request's tenant when the table
// has the tenant column.
func InTenant(ctx context.Context, q *db.Query, table string) (*db.Query, error) {
	s, ok := ctx.Value(tenantKey{}).(TenantScope)
	if !ok {
		return q, nil
	}
	key := table + "." + s.Column
	has, known := tenantTables.Load(key)
	if !known {
		found, err := schema.HasColumn(ctx, table, s.Column)
		if err != nil {
			return nil, err
		}
		tenantTables.Store(key, found)
		has = found
	}
	if has.(bool) {
		q = q.WhereEq(table+"."+s.Column, s.ID)
	}
	return q, nil
}
