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

## How it is checked

| Part | Meaning |
| --- | --- |
| `Of` | The signed-in user's roles, from your app |
| `Super` | The role that may do everything and edits the matrix; never limited by it |
| `List` | The other roles |
| `Grant` | A role's starting permissions, `resource:op`, with `*` for every resource or operation |

The operations are `view`, `create`, `update`, `delete`, `restore`, `force_delete`, `export`, `import` and `action`.

- **Both must allow.** The matrix is checked first, then the resource's own `Can`. A rule in code ("a published company cannot be deleted") keeps holding whatever the matrix says.
- **Several roles add up.** A user may hold more than one role, such as front desk and billing: they may do what any of their roles allows, and everything if one of them is `Super`. The matrix only grants, so two roles never contradict each other.
- **Nothing by default.** A user with no role in `List`, or with none, may do nothing. A role added later starts with no permissions, and the matrix refuses anything it has no row for.
- **Grants seed once.** The migration writes `Grant` into the table the first time; from then on the Roles page is the truth, and editing `Grant` in code changes nothing already stored.
- **Pages and settings.** With roles on, a [page](../pages-and-settings/) without its own `Can`, and settings without `CanSettings`, are for the Super role only.
- **Dashboard widgets.** A widget's numbers may come from any table, so with roles on a widget without `VisibleTo` is for the Super role only. `widget.Count` and `widget.CountPerDay` are tied to their resource already; tie any other to one with `admin.CanView`: `widget.NewStat("Revenue", revenue).VisibleTo(admin.CanView("orders"))` shows it to every role that may view orders.

## Roles and the menu

A resource a role may not view leaves the menu, its counts and Ctrl+K search. Buttons for what a role may not do (New, Edit, Delete, an action) are not shown; the server refuses them anyway.
