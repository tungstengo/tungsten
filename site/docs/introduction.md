# Introduction

Tungsten is an admin panel package for [Laravel for Go](https://laravel.com/go). You describe each model in a few lines of Go, and the panel gives you lists with search, filters and sorting, forms with validation, record pages, bulk actions, exports, roles and two-factor sign-in at `/admin`.

The interface is a React app embedded in the Go package. The panel needs no Node, no Vite and no build step: `go build` produces one binary with the panel inside. (`laravel new` sets up Node and Vite for your app's own pages in `resources/`; the panel works whether or not they are built.)

## What a resource looks like

Each model the panel manages is a **resource**: a small Go type that embeds `admin.Base[T]` and says what the screens show.

```go
type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta {
    return admin.Meta{Slug: "companies", Label: "Companies", Icon: "building"}
}

func (Companies) Table() []column.Column {
    return []column.Column{
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Date("created_at").Since().Sortable(),
    }
}

func (Companies) Form() []field.Field {
    return []field.Field{
        field.Text("name").Required().Max(160),
        field.BelongsTo("category_id", "categories").Required(),
    }
}
```

That is a complete, working screen: a sortable, searchable list, a create and edit form with server-side validation, a record page and delete with confirmation. Everything else (filters, tabs, actions, related records) is an optional method on the same type.

## How it fits together

- **Go describes, the package does the work.** Lists, search, sorting, paging, writes and checks run through Laravel for Go's own `model.Query[T]`, in your app's process, against your database.
- **Safe by default.** Without an access rule the panel stays locked. Only the columns in a form are ever written, only sortable columns sort, only declared filters filter. Uploads are typed from their bytes. Every page of the panel carries a strict Content-Security-Policy.
- **Checked at startup.** A resource that names a missing column, a relation to an unregistered resource or a wrong method signature stops the app with a message that says what to change, instead of failing on the first request.
- **Fast on big tables.** The list reads only the page it shows; on 1,000,000 indexed rows the first page answers in 3 to 8 ms, or 0.1 to 0.3 s when its counts have to be made anew ([Performance](../performance/)).

## Where to go next

1. [Install the panel](../installation/) into your app with one command.
2. [Build a complete CRUD](../quick-start/) on one page: migration, model, resource, permissions and tests.
3. [Write your first resource](../first-resource/) by hand to see each part.
4. [Decide who may sign in](../access/).

> Laravel for Go is not Laravel PHP. Its APIs differ, so read the docs that come with the version you have installed (`go list -m -f '{{.Dir}}' go.laravel.com`, then `docs/`) rather than guessing from PHP.
