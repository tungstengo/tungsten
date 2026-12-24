# Your first resource

This page builds a resource for a `Company` model by hand, one method at a time, so you know what each part does. The installer and `laravel admin:resource` write the same shape for you.

It assumes an app with a `Company` and a `Category` model, their tables, and a `Categories` resource beside this one. The code leaves out the `package` line and the imports; for files to paste, start from the [installation](../installation/).

## The model

A resource works on a Laravel for Go model. Column names come from the fields in snake case (`CategoryID` is `category_id`) unless a `db:"..."` tag says otherwise, and a struct field tagged `db:",embed"` stands for its own columns (`Total Money` gives `total_amount` and `total_currency`), as Laravel for Go maps them; fields and columns name those.

```go
// models/company.go
type Company struct {
    ID         int64
    Name       string
    CategoryID int64
    City       string
    Email      *string
    Logo       *string
    Published  bool
    CreatedAt  time.Time
    UpdatedAt  time.Time
}
```

## The resource type

Resources live in your app's `panel` package. Embed `admin.Base` with the model:

```go
// panel/companies.go
package panel

type Companies struct{ admin.Base[models.Company] }
```

`Base` does the database work. You add methods to describe the screens; only `Meta` and `Table` are required.

## Meta: names and defaults

```go
func (Companies) Meta() admin.Meta {
    return admin.Meta{
        Slug:        "companies",  // the URL: /admin/r/companies
        Label:       "Companies",  // the menu and page title
        Singular:    "company",    // "New company"
        Icon:        "building",   // one of the panel's icons
        DefaultSort: "-created_at",
    }
}
```

The slug is how other resources refer to this one, in pickers and relations.

## Table: the list

```go
func (Companies) Table() []column.Column {
    return []column.Column{
        column.Image("logo"),
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Text("city").Sortable(),
        column.Badge("published").Map(map[any]string{true: "Live", false: "Draft"}),
        column.Date("created_at").Since().Sortable(),
    }
}
```

Only columns marked `Sortable` can be sorted, and the search box matches only `Searchable` columns. A filter the request asks for that you did not declare is ignored, and a sort leaves the list in its `DefaultSort`. See [Tables](../tables/) for every column type.

## Form: create and edit

```go
func (Companies) Form() []field.Field {
    return []field.Field{
        field.Text("name").Required().Max(160),
        field.BelongsTo("category_id", "categories").Required(),
        field.Select("city").Options([]string{"Ankara", "Istanbul", "Izmir"}).Required(),
        field.Email("email"),
        field.File("logo").Image().MaxKB(2048),
        field.Toggle("published"),
    }
}
```

Without `Form` the resource is read-only (`Deletable` in `Meta` lets its records be deleted all the same). With it, the panel writes **only** these columns: a request that sends anything else has it dropped. Rules run on the server and come back to the form per field. See [Forms](../forms/).

## Register it

Add the resource to the panel's configuration, in `panel/panel.go` if the installer wrote one, or in `bootstrap/app.go`:

```go
c.Resources = []admin.Resource{Companies{}, Categories{}}
```

`BelongsTo("category_id", "categories")` names the `categories` resource by its slug, so that resource must be registered too; the app refuses to start if it is not. Then run `go run . migrate`: the first file field in a panel needs a table of its own. Go compiles the app when it starts, so stop the server that is running (Ctrl+C) and start it again with `go run . serve`, or use `laravel dev`, which restarts it when a Go file changes.

Open `/admin/r/companies`: the list, search, sorting, the form with its checks, the record page and delete all work.

## What else a resource can have

Each is one more method on the same type:

| Method | What it adds | Page |
| --- | --- | --- |
| `Filters()` | Filter chips above the list | [Filters and tabs](../filters-and-tabs/) |
| `Tabs()` | Tabs with counts: "Live", "Drafts" | [Filters and tabs](../filters-and-tabs/) |
| `Actions()` | Bulk, row and header actions | [Actions](../actions/) |
| `Detail()` | What the record page shows | [Detail pages and relations](../detail-and-relations/) |
| `Relations()` | Related records under a record | [Detail pages and relations](../detail-and-relations/) |
| `Query(r, q)` | Which rows a user may see at all | [Resources](../resources/) |
| `Can(r, op, record)` | Who may do what | [Resources](../resources/) |
