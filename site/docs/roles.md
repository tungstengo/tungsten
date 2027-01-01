# Roles

A resource's `Can` is code you write. `Config.Roles` adds a permission matrix on top, role by resource by operation, which the panel's own admins edit on a Roles page, without a deploy.

```go
c.Roles = &admin.Roles{
    Of:    func(r *web.Request) []string { return []string{auth.User[models.User](r).Role} },
    Super: "admin",
    List: []admin.Role{
        {Name: "editor", Label: "Editor", Grant: []string{"*:view", "*:create", "*:update"}},
        {Name: "viewer", Label: "Viewer", Grant: []string{"*:view", "companies:export"}},
    },
}
```

Run `go run . migrate`: the matrix lives in the panel's `admin_permissions` table.

## The first admin

`Of` reads the role from your app, and a new app's `User` has none. Add the column in a migration, and `Role string` with the tag `json:"role"` to the model:

```go
schema.Alter(ctx, "users", func(table *schema.Blueprint) {
    table.String("role").Default("")
})
```

Nobody has a role yet, so nobody could sign in to hand out the first one. Let the people in `ADMIN_EMAILS` hold the `Super` role whatever their account says, and everyone else the one in the column:

```go
roles := func(r *web.Request) []string {
    u := auth.User[models.User](r)
    switch {
    case u == nil:
        return nil
    case slices.Contains(c.AdminEmails, u.Email): // ADMIN_EMAILS in .env
        return []string{"admin"}
    case u.Role != "":
        return []string{u.Role}
    }
    return nil
}
c.CanAccess = func(r *web.Request) error { return auth.Allow(len(roles(r)) > 0) }
c.Roles = &admin.Roles{Of: roles, Super: "admin", List: []admin.Role{ /* as above */ }}
```

`go run . admin:make-user` then makes that first person, and lists them. It is also the way back in: without it, the only admin who takes away their own role is locked out, and only the database can give it back.

Roles are handed out in the resource of your users, so keep that one to `Super`. Whoever may update a user may give any role, to themselves too, or set an admin's password:

```go
func (Users) Can(r *web.Request, _ admin.Op, _ *models.User) error { return admin.Super(r) }
```

## How it is checked

| Part | Meaning |
| --- | --- |
| `Of` | The signed-in user's roles, from your app |
| `Super` | The role that may do everything the matrix is about, in [every tenant](../tenancy/#roles-and-tenants), and edits the matrix. A resource's own `Can` holds for it too, and a list shows it the tenant that is chosen |
| `List` | The other roles |
| `Grant` | A role's starting permissions, `resource:op`, with `*` for every resource of your app or every operation. A [plugin's](../plugins/) list, such as the app's log, is not in the `*`: name it, `logs:view`, or tick it on the Roles page |

The operations are `view`, `create`, `update`, `delete`, `restore`, `force_delete`, `export`, `import` and `action`.

- **Both must allow.** The matrix is checked first, then the resource's own `Can`. A rule in code ("a published company cannot be deleted") keeps holding whatever the matrix says.
- **Several roles add up.** A user may hold more than one role, such as front desk and billing: they may do what any of their roles allows, and everything if one of them is `Super`. The matrix only grants, so two roles never contradict each other.
- **Nothing by default.** A user with no role in `List`, or with none, may do nothing. A role added later starts with no permissions, and the matrix refuses anything it has no row for.
- **Grants seed once.** The migration writes `Grant` into the table the first time; from then on the Roles page is the truth, and editing `Grant` in code changes nothing already stored.
- **Pages and settings.** With roles on, a [page](../pages-and-settings/) without its own `Can`, and settings without `CanSettings`, are for the Super role only.
- **Dashboard widgets.** A widget's numbers may come from any table, so with roles on a widget without `VisibleTo` is for the Super role only. `widget.Count` and `widget.CountPerDay` are tied to their resource already; tie any other to one with `admin.CanView`: `widget.NewStat("Revenue", revenue).VisibleTo(admin.CanView("orders"))` shows it to every role that may view orders.

When two people edit the matrix at the same time, the second save of a role that changed since its page was opened is refused, and the page shows the role as it is now: a right someone took away does not come back by it. A script that writes to `/api/roles` is not asked, unless it sends what it saw as `_seen`.

## Roles and the menu

A resource a role may not view leaves the menu, its counts and Ctrl+K search. Buttons for what a role may not do (New, Edit, Delete, an action) are not shown; the server refuses them anyway.
