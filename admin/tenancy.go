package admin

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Tenancy splits the panel between tenants (teams, shops, branches): a
// user works in one tenant at a time, picked from the menu, and every
// resource whose model has the tenant Column is narrowed to it. Reads,
// counts, search, export and pickers see only that tenant's rows; a new
// record gets the tenant; a record cannot be moved to another tenant; a
// record of another tenant answers 404.
//
//	c.Tenancy = &admin.Tenancy{
//		Column: "team_id",
//		Of: func(r *web.Request) []admin.Tenant {
//			// the signed-in user's teams
//		},
//	}
//
// A resource whose model lacks the column (a shared list of countries, the
// users) is not narrowed. Unique rules still look across tenants. The
// app's own widgets and pages read the current tenant with CurrentTenant.
type Tenancy struct {
	// Column is the tenant's column in the models, such as "team_id".
	Column string
	// Of lists the tenants the signed-in user may work in. A user with none
	// may not use the panel.
	Of func(r *web.Request) []Tenant
	// Label is what a tenant is called, above the menu's picker: "Team",
	// "Shop". Empty for "Workspace", in the panel's language.
	Label string
}

// Tenant is one tenant in the menu's picker. ID is the value stored in
// Tenancy.Column.
type Tenant struct {
	ID   any    `json:"id"`
	Name string `json:"name"`
}

const tenantSession = "admin.tenant"

type tenantKey struct{}

type tenantScope struct {
	column  string
	current Tenant
	all     []Tenant
}

// CurrentTenant returns the tenant the panel request works in; ok is false
// outside a panel request or without Tenancy.
func CurrentTenant(ctx context.Context) (t Tenant, ok bool) {
	s, ok := ctx.Value(tenantKey{}).(*tenantScope)
	if !ok {
		return Tenant{}, false
	}
	return s.current, true
}

type askedTenantKey struct{}

// InTenant has the panel serve r in the tenant with this ID, for the
// sign-in of Registry.ClientRoutes: a program has no session that remembers
// the one its user picked in the menu, so without it the panel works in the
// user's first.
//
//	return next(admin.InTenant(r, key.TenantID))
//
// Tenancy.Of still decides: when the user may not work in that tenant, or
// no longer, the request is refused, never served in another.
func InTenant(r *web.Request, id string) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), askedTenantKey{}, id))
}

func tenantOf(ctx context.Context) *tenantScope {
	s, _ := ctx.Value(tenantKey{}).(*tenantScope)
	return s
}

func (p *Panel) checkTenancy() error {
	t := p.cfg.Tenancy
	if t == nil {
		return nil
	}
	if t.Column == "" || t.Of == nil {
		return fmt.Errorf("admin: Tenancy needs Column and Of")
	}
	return nil
}

// withTenant puts the user's current tenant into the request: the one
// InTenant asked for, or the one the session remembers, if the user may
// still use it, else their first.
func (p *Panel) withTenant(r *web.Request) (*web.Request, error) {
	all := p.cfg.Tenancy.Of(r)
	if len(all) == 0 {
		return nil, auth.Deny(tell(r, "You belong to no workspace."))
	}
	current := all[0]
	at := func(id string) int {
		return slices.IndexFunc(all, func(t Tenant) bool { return fmt.Sprint(t.ID) == id })
	}
	if asked, ok := r.Context().Value(askedTenantKey{}).(string); ok {
		i := at(asked)
		if i < 0 {
			return nil, auth.Deny(tell(r, "You do not belong to this workspace."))
		}
		current = all[i]
	} else if r.HasSession() {
		if picked, ok := r.Session().Value[string](tenantSession); ok {
			if i := at(picked); i >= 0 {
				current = all[i]
			}
		}
	}
	s := &tenantScope{column: p.cfg.Tenancy.Column, current: current, all: all}
	ctx := lg.WithTenant(context.WithValue(r.Context(), tenantKey{}, s), lg.TenantScope{Column: s.column, ID: current.ID})
	return r.WithContext(ctx), nil
}

// switchTenant answers POST {path}/api/tenant with {"id"}: the panel works
// in that tenant from the next request on.
func (p *Panel) switchTenant(r *web.Request) *web.Response {
	s := tenantOf(r)
	if s == nil {
		return web.Abort(http.StatusNotFound)
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	id := fmt.Sprint(body["id"])
	if !slices.ContainsFunc(s.all, func(t Tenant) bool { return fmt.Sprint(t.ID) == id }) {
		return web.Fail(auth.Deny(tell(r, "You do not belong to this workspace.")))
	}
	r.Session().Put(tenantSession, id)
	return web.JSON(map[string]string{"redirect": p.cfg.Path})
}

// tenantFields drops the tenant column from a split resource's form: the
// panel sets it.
func tenantFields(ctx context.Context, res Resource, fields []field.Field) []field.Field {
	s := tenantOf(ctx)
	if s == nil || !lg.HasColumn(res.modelType(), s.column) {
		return fields
	}
	return slices.DeleteFunc(slices.Clone(fields), func(f field.Field) bool { return fieldDef(f).Name == s.column })
}
