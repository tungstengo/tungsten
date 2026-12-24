# Detail pages and relations

Each record has a page of its own at `/admin/r/{resource}/{id}`: its values, the records related to it and its history. A value that has a form field gets a pencil, so it can be changed where it stands; the title, files, passwords and the items of a Repeater are changed with Edit.

## Detail

`Detail()` chooses what the page shows; without it, the page shows the table's columns. `column.Section` groups the values into cards:

```go
func (Companies) Detail() []column.Column {
    return []column.Column{
        column.Section("Company").Columns(2),
        column.Text("name"),
        column.BelongsTo("category_id", "categories"),
        column.Text("city"),
        column.Text("email"),
        column.Section("Shop"),
        column.Money("min_order").Currency("EUR"),
        column.KeyValue("hours"),
        column.Media("photos"),
        column.Markdown("about").Span(2),
    }
}
```

`.Columns(n)` sets how many values sit side by side in a section, and `.Span(n)` widens one. The record's title and its first `Image` are the page's heading, so they are not repeated in a section. Long values such as Markdown, rich text and galleries show in full here, where the list shows a line.

## HasMany

`Relations()` lists other resources' records that point at this one, under its values:

```go
func (Categories) Relations() []admin.Relation {
    return []admin.Relation{
        admin.HasMany("companies", "category_id").Label("Companies in this category"),
    }
}
```

`HasMany(resource, foreignKey)` shows the records of `resource` whose `foreignKey` column holds this record's id, with that resource's own columns, sorting, `Query` and `Can`. New and Edit there open the form in a dialog over the page, with the foreign key filled in. A new record belongs to this one also when its form has no field for the foreign key, or one the user cannot change.

The same resource may be listed more than once, by different columns: `admin.HasMany("invoices", "billed_to").Label("Billed")` and `admin.HasMany("invoices", "shipped_to").Label("Shipped")`.

## BelongsTo

A record that points at another, such as a company's category, uses a `BelongsTo` column and field. Both name the related resource by its slug:

```go
column.BelongsTo("category_id", "categories")              // shows the category's title, linked
field.BelongsTo("category_id", "categories").Display("name") // a searchable picker
```

The title shown is the related resource's `name`, `title`, `label`, `number`, `code` or `email` column, the first it has, unless `.Display` picks another. The picker searches the related resource within its `Query`, so a user can only pick records they may see, and the server checks the id again on save.

## Many to many

A link table between two resources, such as companies and their amenities:

```go
field.BelongsToMany("amenities", "amenities").Through("amenity_company", "company_id", "amenity_id")
column.BelongsToMany("amenities", "amenities").Through("amenity_company", "company_id", "amenity_id")
```

The links live only in the pivot table; the model needs no field for them. Saving replaces the links the user can see, in one transaction, and leaves alone links to records outside their `Query`.

## History

With `Config.ActivityLog = true`, the record page shows who changed what and when: each save with the fields it changed (before and after), deletes, restores and actions. The reader's own changes say so: "Maud Keeper (you) created". A user sees only entries about records they may open and fields they may see, and a related record by its name only if they may see that record too, else by its number, such as `#12`. [`Config.ActivityAccess`](../pages-and-settings/#activity-log) keeps the history to the users you name. Run `go run . migrate` after switching it on.
