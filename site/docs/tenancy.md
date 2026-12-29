# Tenancy

Tenancy splits the panel between teams, shops or branches. A user works in one tenant at a time, picked from the menu, and every resource whose model has the tenant column is narrowed to it.

```go
c.Tenancy = &admin.Tenancy{
    Column: "team_id",
    Of: func(r *web.Request) []admin.Tenant {
        teams := myTeams(r) // your own query: the signed-in user's teams
        out := make([]admin.Tenant, len(teams))
        for i, t := range teams {
            out[i] = admin.Tenant{ID: t.ID, Name: t.Name}
        }
        return out
    },
}
```

`Of` lists the tenants the signed-in user may work in; a user with none may not use the panel. There is no "all of them": the panel is always in one. Where a head office has to read every branch in one list, leave tenancy out and narrow each resource with [`Query`](../resources/#query-which-rows-a-user-sees). The picker in the menu says "Workspace" above them; `Label: "Team"` calls them what your app does.

## What is narrowed

For every model with the `Column`:

- lists, counts, totals, tabs, search and Ctrl+K see only the current tenant's rows;
- exports, pickers in forms and filters too;
- opening a record of another tenant by id answers 404;
- a new record gets the current tenant, and a record cannot be moved to another;
- the activity log shows only the tenant's entries; those from before `Config.Tenancy` was switched on have no tenant and show in none;
- [user dashboards](../user-dashboards/) and [shared tag](../tags-and-translations/) pools are per tenant.

The [profile](../pages-and-settings/) is the user's own row, whichever tenant they work in, also when the users have the column.

A resource whose model lacks the column, such as a shared list of countries or the users, is not narrowed. When the table has the column and only the model leaves it out, `go run . admin:doctor` warns you: such a resource shows every tenant's records. `Unique` rules still look across every tenant: two tenants cannot both have a company named "Acme" if the name is unique.

## Roles and tenants

The [super role](../roles/) is the super role of the whole panel, not of one tenant. If your `Roles.Of` answers by the current tenant, "owner of this team", do not give `Super` for it: that owner could change the role matrix and the settings of every tenant, read the errors and jobs of all of them, and download the whole database with the [backups](../backups/) plugin. Keep `Super` for your own staff, and give a team's owner a role from `List` with the permissions they need.

## Your own code

Widgets, pages and actions you write run your own queries, which the panel cannot narrow for you. Read the current tenant and narrow them:

```go
func revenue(r *web.Request) (widget.Stat, error) {
    t, ok := admin.CurrentTenant(r)
    if !ok {
        return widget.Stat{}, nil
    }
    total, err := model.Query[models.Order]().WhereEq("team_id", t.ID).Sum[int64](r, "total")
    return widget.Stat{Value: float64(total)}, err
}
```
