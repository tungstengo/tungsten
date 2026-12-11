# Resources

A resource is one model's screens: a Go type in your app's `panel` package that embeds `admin.Base[T]`. This page covers the parts every resource shares: its names, which rows a user sees, and what they may do with them.

```go
type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta          { return admin.Meta{Slug: "companies", Label: "Companies"} }
func (Companies) Table() []column.Column    { return []column.Column{column.Text("name")} }
```

## Meta

| Field | Example | What it does |
| --- | --- | --- |
| `Slug` | `"companies"` | The URL segment and the name other resources use to refer to this one. Required. |
| `Label` | `"Companies"` | The menu entry and page title |
| `Singular` | `"company"` | Names one record: "New company" |
| `Icon` | `"building"` | A [Lucide](https://lucide.dev/icons/) icon name for the menu |
| `Group` | `"Directory"` | Puts the resource under a heading in the menu |
| `Search` | `[]string{"email"}` | Columns the search box also matches, beyond `Searchable` ones |
| `DefaultSort` | `"-created_at"` | The sort when the user picks none; `-` for descending |
| `SoftDeletes` | `true` | Deleting moves records to a trash, where they can be restored |
| `Import` | `true` | Adds CSV import to the list |

`SoftDeletes` needs a nullable `deleted_at` column (`table.SoftDeletes()` in the migration) and a `DeletedAt *time.Time` field on the model. Records in the trash are left out of everything else: lists, pickers, counts and record pages.

## The methods

| Method | Required | Page |
| --- | --- | --- |
| `Meta() admin.Meta` | yes | this page |
| `Table() []column.Column` | yes | [Tables](../tables/) |
| `Form() []field.Field` | no; without it the resource is read-only | [Forms](../forms/) |
| `Filters() []filter.Filter` | no | [Filters and tabs](../filters-and-tabs/) |
| `Tabs() []admin.Tab` | no | [Filters and tabs](../filters-and-tabs/) |
| `Actions() []action.Action` | no; bulk delete is built in | [Actions](../actions/) |
| `Detail() []column.Column` | no; defaults to the table's columns | [Detail pages and relations](../detail-and-relations/) |
| `Relations() []admin.Relation` | no | [Detail pages and relations](../detail-and-relations/) |
| `Query(r, q)` | no | below |
| `Can(r, op, record)` | no | below |

Every method is called once at startup and checked: a column the model does not have, a relation to a resource that is not registered or a `Can` with the wrong signature stops the app with a message that names the fix. A mistake never waits for the first user to find it.

## Query: which rows a user sees

`Query` narrows every query the panel runs for the resource: the list, counts, search, exports, pickers in other resources' forms and opening one record by id. A row outside it answers 404, as if it did not exist.

```go
func (Companies) Query(r *web.Request, q *model.Builder[models.Company]) *model.Builder[models.Company] {
    u := auth.User[models.User](r)
    if u.IsAdmin {
        return q
    }
    return q.WhereEq("owner_id", u.ID)
}
```

## Can: what a user may do

`Can` allows or denies each operation. `record` is the record in question, or nil for questions about the resource as a whole, such as listing it or creating one:

```go
func (Companies) Can(r *web.Request, op admin.Op, c *models.Company) error {
    u := auth.User[models.User](r)
    switch op {
    case admin.OpView, admin.OpExport:
        return nil
    case admin.OpCreate, admin.OpUpdate:
        return auth.Allow(u.IsEditor || u.IsAdmin)
    case admin.OpDelete:
        if c != nil && c.Published {
            return auth.Deny("Unpublish the company first.")
        }
        return auth.Allow(u.IsAdmin)
    }
    return auth.Allow(u.IsAdmin)
}
```

The operations are `OpView`, `OpCreate`, `OpUpdate`, `OpDelete`, `OpRestore`, `OpForceDelete`, `OpExport`, `OpImport` and `OpAction`; for an action, `admin.ActionName(r)` names it. Denying `OpView` with a nil record hides the resource from the menu.

Write `Can` as an allow list that ends in a refusal, as above: an operation added in a later version is then denied until you decide about it. The message of an `auth.Deny` is shown to the user.

## Hiding a column or field from some users

`VisibleTo` on a column or field removes it for users it does not allow, everywhere at once: the list, the record page, the form, exports, search, filters, writes and the activity log.

```go
column.Money("cost").Currency("EUR").VisibleTo(isManager)
field.Money("cost").Currency("EUR").VisibleTo(isManager)
```

Prefer it to leaving a field out of the form by hand: a hand-made rule tends to forget the export.

## Generating a resource

`laravel admin:resource Company` reads `models/` and writes `panel/companies.go`, guessing columns, fields and filters from the model's fields and types. Pass `--models` and `--out` for other folders and `--force` to overwrite. Read what it wrote: a guess is a starting point.
