# Pages, settings and notifications

Beyond resources, the panel has room for your own pages, app-wide settings, a notification bell and a record of who changed what.

## Your own pages

A page is built from blocks: numbers and charts, text, a table, a form that runs something.

```go
c.Pages = []page.Page{
    page.New("reports", "Reports").Icon("chart-column").Group("Insights").
        Description("This month at a glance").
        Can(onlyManagers).
        Blocks(
            page.Widgets(widget.NewStat("Revenue", revenue).Currency("EUR")).Half(),
            page.Markdown("Figures are **before tax**.").Half(),
            page.Table("Top customers", topCustomers).With(
                column.Text("name"), column.Money("spent").Currency("EUR"),
            ),
            page.Form("recalculate", "Recalculate totals", recalculate).
                With(field.Date("since").Required()).
                Submit("Recalculate").Confirm(),
        ),
}
```

Pages live at `/admin/p/{slug}`, in the menu after the resources.

| Block | Shows |
| --- | --- |
| `page.Widgets(widgets...)` | Numbers and charts, as on the dashboard. Everyone the page's `Can` lets in sees them, but for a `Count` or `CountPerDay` of a resource they may not view; a widget's own `VisibleTo` hides it further |
| `page.Markdown(text)` | Fixed text |
| `page.MarkdownFunc(fn)` | Text your function writes for the request |
| `page.Table(label, fn).With(columns...)` | Rows your function returns, as `[]map[string]any`, with the columns you name |
| `page.Form(name, label, fn).With(fields...)` | A form whose values pass the fields' rules, then your handler: the [action](../actions/) signature |

`.Half()` puts two blocks side by side, `.Description` writes a line under a block's title, `.EmptyText` replaces a table's "nothing here". The page's own `.Can(fn)` hides it, and refuses its forms, for users it denies; with [roles](../roles/) on, a page without `Can` is for the super role only.

A form can pick a record with `field.BelongsTo`, as "restock a product" needs:

```go
page.Form("restock", "Add stock", restock).With(
    field.BelongsTo("product_id", "products").Display("name").Required(),
    field.Number("amount").Min(1).Required(),
)
```

The picker offers the records the named resource's list shows the user, with its `Query` and tenant, and only to a user who may view that resource; the record sent must be one of them, or the form refuses it. The handler gets its id as text, `in.Values.String("product_id")`. A page form takes no file, media, `BelongsToMany`, tab or step field: those need a resource's record. A `Repeater` asks for a list, such as the lines of an order; the handler reads its values as an [action's](../actions/#asking-for-input) does.

## Settings

App-wide values that admins edit on a Settings page, such as a shop's name or a feature switch:

```go
c.Settings = []field.Field{
    field.Text("shop_name").Required(),
    field.Toggle("orders_open").Default(true),
    field.Number("free_shipping_over").Min(0),
}
c.CanSettings = onlyManagers
```

The fields are ordinary form fields, with their rules. Read a value anywhere in the app:

```go
name := admin.SettingString(ctx, "shop_name", "My shop")
v, ok, err := admin.Setting(ctx, "orders_open") // any: see the table
```

| Field | `Setting` returns |
| --- | --- |
| Toggle | `bool` |
| Number | `float64` |
| Money | `float64`, in minor units: `1250` is €12.50 |
| Date, DateTime | `string` in UTC, `"2027-01-04T09:30:00Z"`; a Date is midnight of its day |
| Tags | `string`, `"a, b"` |
| CheckboxList | `string` of JSON, `["a","b"]` |
| KeyValue | `string` of JSON, `[{"key":"k","value":"v"}]` |
| Repeater | `string` of JSON, a list of objects by field name |
| any other | `string` |
| any, left empty | `nil` |

`Default` only fills the form; until someone saves, `Setting` reports `ok == false` and your code picks the fallback. Run `go run . migrate` after adding settings. A `ReadOnly()` field shows its value and is never saved. A `BelongsTo` offers the records it would on a [page's form](#your-own-pages), and `Setting` returns the picked id as text. Settings keep values: a file, media, `BelongsToMany` or password field stops the app at startup. Keep secrets in `.env`.

## Notifications

`Config.Notifications = true` adds a bell with an unread count to the header; run `go run . migrate` after switching it on. Send a user a notification from anywhere in the app:

```go
admin.Notify(ctx, order.OwnerID, admin.Notification{
    Title: "Refund requested",
    Body:  "Order #1042, €18.50",
    URL:   "/admin/r/orders/1042",
    Level: "warning", // info, success, warning, danger
})
```

`Notify` joins the caller's transaction, so a notification about a write that rolls back is never sent.

Notifications stay in `admin_notifications` until you delete them, read ones too. On a busy panel give them a scheduled task of your own:

```go
s.Call("prune-notifications", func(ctx context.Context) error {
    _, err := db.Table("admin_notifications").Where("created_at", "<", date.Now(ctx).AddDate(0, -3, 0)).Delete(ctx)
    return err
}).Daily()
```

## Activity log

`Config.ActivityLog = true` records every create, update, delete, restore and action made in the panel, with who made it and the fields it changed, before and after. Record pages show their history, and the activity page lists everything a user may see. Entries are filtered like the records: a reader sees only entries about records they may open, only fields they may see, and only their tenant's. Run `go run . migrate` after switching it on. A field that is in the form and in no column shows its values to who made the entry and to those who may update the record. A related record, such as an order's customer, is named only to a reader who may see it; others get its number. Up to alpha.60 the log kept no name for the record chosen in a form's `BelongsTo`, so such an entry shows its number to everyone. An entry of an action's `BelongsTo` or of a `BelongsToMany` from before alpha.42 did not keep the number, so its related names show only where every reader may see the related resource's records, to whoever made the entry, and to the super role.

`Config.ActivityAccess` says who reads the log. Without it everyone reads it, each the entries about the records they may see. For a log that only managers read:

```go
c.ActivityAccess = func(r *web.Request) admin.ActivityAccess {
    if u := auth.User[models.User](r); u != nil && u.Role == "manager" {
        return admin.ActivityAll
    }
    return admin.ActivityNone
}
```

| Answer | The user reads |
| --- | --- |
| `ActivityNone` | Nothing: no activity page, and no history on a record's page |
| `ActivitySeen` | The entries about records they may see, in the trash too |
| `ActivityAll` | Those, and the entries about records that were deleted for good |

A record deleted for good can no longer be asked whose it was. Where a resource has a `Query` or a `Can`, `ActivitySeen` leaves its entries out, since they may be about someone else's record. Without `ActivityAccess` the [super role](../roles/) has `ActivityAll`; with roles off nobody has, so name who should. When two people change one record at the same time, the second is told who saved it before them, whatever they may read of the log.

Changes to the settings are in it for those who may open the Settings page, and changes users make to their own account (the profile, two-factor sign-in) for the super role, or for everyone when roles are off. Both name what was changed, never the values.

The log is never shortened by the panel: how long to keep who changed what is your decision, and in some trades the law's. It is one row for each change in `admin_activity`; a scheduled task like [the one for notifications](#notifications) deletes the old ones, by the same `created_at`.

This log is about people: what users did to records in the panel. What went wrong in the app itself, its warnings and errors, is the [log viewer](../log-viewer/) plugin's.

## Saved views and the profile

- `Config.SavedViews = true` lets each user save a list's filters, search and sort as a named view.
- `Config.Profile = admin.Profile[models.User]()` adds a Profile page where each user edits their own name, email and password; changing the email, or taking it away where the profile does not require one, and changing the password ask for the current one. An email that `ADMIN_EMAILS` lets in can only change to one the list also holds, so no one locks themselves out of the panel: add the new address there and restart the app first. Fields given to it replace those: every one is the user's own to change, so never add a role or a flag that grants rights. `id`, the timestamps, `deleted_at` and File or Media fields there stop the app at startup, and so does a field that is no column of the user's model, a `BelongsToMany` or shared tags.

Saved views add a table: run `go run . migrate` after switching them on.
