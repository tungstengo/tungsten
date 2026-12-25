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
| `Icon` | `"building"` | The menu icon, one of [these names](#icons) |
| `Group` | `"Directory"` | Puts the resource under a heading in the menu |
| `Search` | `[]string{"email"}` | Columns the search box also matches, beyond `Searchable` ones |
| `DefaultSort` | `"-created_at"` | The sort when the user picks none; `-` for descending |
| `SoftDeletes` | `true` | Deleting moves records to a trash, where they can be restored |
| `Deletable` | `true` | Offers Delete on a resource without a `Form`, which is read-only otherwise: a log, or the messages a site's visitors send |
| `Import` | `true` | Adds CSV import to the list |

`SoftDeletes` needs a nullable `deleted_at` column (`table.SoftDeletes()` in the migration) and a `DeletedAt *time.Time` field on the model. Records in the trash are left out of everything else: lists, pickers, counts and record pages. The trash opens for users who may do something in it: restore (`OpRestore`), delete for good (`OpForceDelete`) or run an action of yours with `.InTrash()`; for others the list has no Trash tab. A resource of your users keeps those in its trash [out of the panel](../access/#users-in-the-trash). A record in the trash keeps its place under a unique index and a `Unique` rule: its email, say, is "already taken" until the record is restored or deleted for good.

The trash follows the model's own rules. Before a record goes there its [`Deleting` hook](https://laravel.com/go/docs/models#hooks) is asked, as before a delete: a hook that refuses keeps the record where it is, and its message is shown. Only its answer counts, as the record may come back: what the hook writes to the database is rolled back, and done when the record is deleted for good. What it does elsewhere cannot be, so a hook that deletes a file asks `admin.Trashing(ctx)` first:

```go
func (d *Document) Deleting(ctx context.Context) error {
    if d.Signed {
        return auth.Deny("A signed document stays.")
    }
    if admin.Trashing(ctx) {
        return nil // only asked: the file is still needed
    }
    return storage.Delete(ctx, d.Path)
}
```

Moving a record to the trash and back are updates of `deleted_at`: the `Updating` hook and the `Updated` event run for both.

### Icons

The panel carries a set of [Lucide](https://lucide.dev/icons/) icons, so that a page stays small. `Icon` takes one of these names, on a resource and on a [page of your own](../pages-and-settings/):

`activity`, `award`, `banknote`, `bar-chart`, `bed`, `bed-double`, `bell`, `book`, `book-open`, `bookmark`, `box`, `briefcase`, `bug`, `building`, `building-2`, `calendar`, `calendar-check`, `calendar-days`, `camera`, `campaign`, `car`, `chart`, `chart-column`, `chart-pie`, `clipboard`, `clock`, `cloud`, `code`, `coffee`, `coupon`, `credit-card`, `database`, `discount`, `door`, `door-open`, `dumbbell`, `file`, `file-text`, `flag`, `folder`, `gauge`, `gift`, `globe`, `graduation-cap`, `grid`, `hammer`, `headphones`, `heart`, `home`, `hotel`, `house`, `image`, `inbox`, `invoice`, `key`, `landmark`, `layers`, `layout-grid`, `leaf`, `life-buoy`, `list`, `list-checks`, `lock`, `mail`, `map`, `map-pin`, `megaphone`, `message`, `message-circle`, `message-square`, `money`, `news`, `newspaper`, `order`, `package`, `palette`, `percent`, `phone`, `pie-chart`, `plane`, `plugin`, `puzzle`, `receipt`, `report`, `restaurant`, `school`, `server`, `settings`, `shield`, `ship`, `shipping`, `shop`, `shopping-bag`, `shopping-cart`, `sparkles`, `star`, `stethoscope`, `store`, `support`, `tag`, `tags`, `tasks`, `terminal`, `ticket`, `tool`, `trending-up`, `truck`, `user`, `users`, `utensils`, `video`, `wallet`, `warehouse`, `wrench`.

Any other name shows as a plain circle, and `go run . admin:doctor` names it. Miss one? [Open an issue](https://github.com/tungstengo/tungsten/issues).

## The methods

| Method | Required | Page |
| --- | --- | --- |
| `Meta() admin.Meta` | yes | this page |
| `Table() []column.Column` | yes | [Tables](../tables/) |
| `Form() []field.Field` | no; without it the resource is read-only, except for Delete with `Deletable` | [Forms](../forms/) |
| `Filters() []filter.Filter` | no | [Filters and tabs](../filters-and-tabs/) |
| `Tabs() []admin.Tab` | no | [Filters and tabs](../filters-and-tabs/) |
| `Actions() []action.Action` | no; bulk delete is built in | [Actions](../actions/) |
| `Detail() []column.Column` | no; defaults to the table's columns | [Detail pages and relations](../detail-and-relations/) |
| `Relations() []admin.Relation` | no | [Detail pages and relations](../detail-and-relations/) |
| `Query(r, q)` | no | below |
| `Can(r, op, record)` | no | below |
| `InMenu(r) bool` | no; without it the resource is in the menu | below |

Every method is called once at startup and checked: a column the model does not have, a relation to a resource that is not registered or a `Can` with the wrong signature stops the app with a message that names the fix. A mistake never waits for the first user to find it.

A method the panel does not know is never called, so a `Query` written as `Scope` would filter nothing. The app stops for that too: when a resource has a method that looks like `Query`, `Can` (a `CanEdit` too), `Form`, `Filters`, `Actions`, `Tabs` or `Relations` under another name, and none under the right one. Give a helper of your own a name that starts with a small letter.

The methods without an `r` know nothing of a request, at startup least of all: the signed-in user, `lang.Get` and `date.Now(r)` are not to be had there. `time.Now()` is, and as the panel calls them again for each request, a tab of this week's orders does not go stale. What hangs on the user goes in `Can`, `Query`, `InMenu` or a `VisibleTo`.

Every column name you write as text is checked against the model this way: table and detail columns, form fields, filters, tab conditions, totals, `DefaultSort`, `Search`, the column a relation shows (`Display`), the column a `HasMany` goes by and the one a `Count` or `CountPerDay` widget reads. Names within a form are checked against the form, an action's, a page's, the settings' and the profile's included: `VisibleWhen`, a `Slug`'s source and a `Repeater`'s `ItemLabel`. Names of tables outside the model, those of a `Unique` rule, a pivot, `TableCount` and `TableCountPerDay`, are in the database rather than the code: [`admin:doctor`](../production/) checks those.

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

Add your conditions to the `q` you are given. An OR is fine: the panel puts what you add in parentheses, so `q.WhereEq("published", true).OrWhereEq("owner_id", u.ID)` never reaches past the record being opened or the current tenant.

## Can: what a user may do

`Can` allows or denies each operation. `record` is the record in question, or nil for questions about the resource as a whole: may this user list it, may they create one at all?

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

A save asks twice. `OpCreate` comes with nil first, which decides about the button, then with the new record as it would be saved; `OpUpdate` comes with the record as it is, then as it would be. So a rule such as "editors write drafts only" can look at the values, and [refuse one of them](../forms/#a-rule-of-your-own) under its field.

A resource without a `Can` refuses nothing: everyone `CanAccess` lets in may view, create, change and delete its records, unless [roles](../roles/) are on, which then decide. Write one for every resource that not all your users may change.

Write it as an allow list that ends in a refusal, as above: an operation added in a later version is then denied until you decide about it. The message of an `auth.Deny` is shown to the user.

A record that others still point to with a foreign key is not deleted: the panel says it is in use. To say why in your own words, or to ask before the database does, refuse `OpDelete` in `Can`.

## InMenu: out of the menu

Some resources need no place of their own: the lines of an order are read below the order, the rooms of a school are picked in a form. `InMenu` keeps one out of the menu, for everyone or for some users:

```go
func (OrderLines) InMenu(r *web.Request) bool { return false }

func (Rooms) InMenu(r *web.Request) bool { return isOffice(r) }
```

It is then out of the menu, the pages Ctrl+K offers and the dashboard's latest records, and nowhere else: its records are listed below the ones they belong to, picked in forms, named in columns and found by the search, and its pages open by their address. It is no permission. To keep a resource from someone, refuse `OpView` in `Can`; the names it gives to pickers and columns go with it.

## Hiding a column or field from some users

`VisibleTo` on a column removes it for users it does not allow, everywhere at once: the list, the record page, the form's field of the same name, exports, search, filters, writes and the activity log. What would tell the value another way goes with it: a tab with a condition on the column, a list of related records tied by it, the suggestions of a shared tags column, and the value an [action's form](../actions/#starting-from-the-record) starts with, whose field then opens empty. Other resources that show the column as a label, through a `BelongsTo`, show the record's number to those users, such as `#12`.

```go
column.Money("cost").Currency("EUR").VisibleTo(isManager)
field.Money("cost").Currency("EUR")
```

On a field, `VisibleTo` is about the form: others do not get the field, and a value they send for it is ignored. A column of the same name stays, with its filter, its search and its changes in the activity log, for a value many may read and few may change, such as a price: an `Editable()` one is then plain text to them. To hide the value itself, put `VisibleTo` on the column; a value that has no column needs it on the field.

```go
column.Money("price").Currency("EUR").Editable()
field.Money("price").Currency("EUR").VisibleTo(isManager)
```

Prefer it to leaving a field out of the form by hand: a hand-made rule tends to forget the export. An [action](../actions/#who-may-run-it) takes `VisibleTo` too. One thing does tell: an action with `.When("state", "unpaid")` is offered row by row, to those who may not see `state` as well. Give such an action a rule in `Can`, or its own `VisibleTo`.

## Generating a resource

`laravel admin:resource Company` reads `models/` and writes `panel/companies.go`, guessing columns, fields and filters from the model's fields and types. Pass `--models` and `--out` for other folders and `--force` to overwrite. Read what it wrote: a guess is a starting point.
