---
name: admin-panel
description: Adds and changes admin panel screens (resources) in a Laravel for Go app that uses github.com/tungstengo/tungsten/admin. Use when asked to add a model to the admin panel, change its list columns, form fields, filters or actions, restrict who sees what, or test admin screens.
---

# Admin panel for Laravel for Go

The panel lives at `/admin` (`ADMIN_PATH`). Each model it manages is a **resource**: a small Go type in the app's `panel/` package that embeds `admin.Base[T]` and describes the screens. The package does the database work (list, search, sort, paginate, create, update, delete) through `model.Query[T]`.

## Add a model to the panel

1. Generate a starting resource from the model struct, then review its guesses:

   ```sh
   laravel admin:resource Company        # reads models/, writes panel/companies.go
   ```

2. List it in `bootstrap/app.go`:

   ```go
   admin.New(func(c *admin.Config) {
       c.CanAccess = func(r *web.Request) error { /* who may use the panel */ }
       c.Resources = []admin.Resource{panel.Companies{}, panel.Categories{}}
   }),
   ```

3. Every `BelongsTo` field, `BelongsTo` column and `BelongsTo` filter names another resource by its slug; that resource must be registered too.

## A resource

```go
type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta {
    return admin.Meta{Slug: "companies", Label: "Companies", Singular: "company", Icon: "building", DefaultSort: "-created_at"}
}

func (Companies) Table() []column.Column {            // required: the list
    return []column.Column{
        column.Image("logo"),
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Badge("published").Map(map[any]string{true: "Live", false: "Draft"}),
        column.Date("created_at").Since().Sortable(),
    }
}

func (Companies) Form() []field.Field {                // optional: without it the resource is read-only
    return []field.Field{
        field.Text("name").Required().Max(160),
        field.BelongsTo("category_id", "categories").Display("name").Required(),
        field.Select("city").Options(cities).Required(),
        field.Email("contact_email"),
        field.File("logo").Image().MaxKB(2048),
        field.Toggle("published"),
    }
}

func (Companies) Filters() []filter.Filter {           // optional
    return []filter.Filter{
        filter.Select("city").Options(cities),
        filter.Boolean("published").Labels("Live", "Draft"),
        filter.BelongsTo("category_id", "categories"),
        filter.DateRange("created_at"),
    }
}

func (Companies) Actions() []action.Action {           // optional; bulk delete is built in
    return []action.Action{
        action.Bulk("publish", "Publish").AlsoRow().Handle(publish),
    }
}
```

Rules that matter:

- **Names are database columns**, not Go field names: `category_id`, not `CategoryID`. A `db:"..."` tag on the model wins over the snake-case name.
- **Only columns in `Form()` are ever written.** Do not add a field for something users must not change.
- **Only `Sortable()` columns sort, only declared filters filter**; anything else in the query string is ignored.
- `field.Password` values are hashed with `hash.Make` and never sent back; an empty password on edit keeps the old one.
- Validation runs on the server. Rules: `Required`, `Min`, `Max` (characters for text, value for numbers), `Email`, `Regex`, `Unique(table, column)`; `Select` values must be one of its options and `BelongsTo` ids must exist in the related resource's scope. Errors come back as `422` with rule codes; the frontend writes the message.
- An action may ask for input first: `action.Bulk("move", "Move").Form(field.BelongsTo("category_id", "categories").Required()).Handle(func(r *web.Request, in action.Input) (action.Result, error) { ... })`; the values (`in.Values.String("x")`, `.Float`, `.Bool`) pass the fields' rules before the handler runs. An action without `Handle` is a startup error.
- `.VisibleTo(func(r *web.Request) bool)` on a field or column hides it from users it does not allow, in every response and write; prefer it to leaving a column out of the form "by hand".
- An action handler gets the request and an `action.Input`: the selected records' ids (typed like the model's id; nil for a header action) and the form's values. It returns an `action.Result`:

  ```go
  func publish(r *web.Request, in action.Input) (action.Result, error) {
      n, err := model.Query[models.Company]().WhereIn("id", in.IDs).Update(r, db.Values{"published": true})
      return action.Message("%d published", n), err
  }
  ```

## Layout, detail pages and more

- Group a form with `field.Section("Contact")`; every field after it, up to the next Section, belongs to it. `.Half()` puts two fields side by side.
- Many-to-many: `field.BelongsToMany("amenities", "amenities").Through("amenity_company", "company_id", "amenity_id")` picks rows of another resource; the links live only in the pivot table (no model field). `column.BelongsToMany` with the same `Through` shows them as chips. Saving replaces the links the user can see, in one transaction.
- Richer fields: `field.Radio`, `field.Tags` (stored as "a, b"), `field.Markdown`, `field.Color` ("#rrggbb"), `field.Slug("slug", "name")` (filled from name on create).
- A record's page shows `Detail() []column.Column` (default: the table's columns) and the lists of `Relations()`:

  ```go
  func (Categories) Relations() []admin.Relation {
      return []admin.Relation{admin.HasMany("companies", "category_id").Label("Companies")}
  }
  ```

- Field options: `.Default("Ankara")` fills the create form; `.ReadOnly()` shows a value the panel never writes; `.VisibleWhen("delivery", true)` shows a field only while another holds one of the values (hidden fields are neither checked nor written); `.OnlyOnCreate()` / `.OnlyOnEdit()`.
- `field.KeyValue("hours").Keys("Monday", "Tuesday").Labels("Day", "Hours")` stores ordered pairs as JSON text in a string column; `column.KeyValue` shows them.
- List tabs with counts:

  ```go
  func (Companies) Tabs() []admin.Tab {
      return []admin.Tab{admin.NewTab("live", "Live").Where("published", true), admin.NewTab("no_logo", "No logo").WhereNull("logo")}
  }
  ```

  Tab rules must name model columns (checked at startup). More filters: `filter.NumberRange("employees")`, `filter.Text("phone")`.
- `Meta{Import: true}` adds CSV import: the header names form fields by name or label, every row goes through the form's rules and `Can`, and one bad row imports nothing. Cells may hold a BelongsTo's label instead of its id.
- `column.Number("price").Sum().Avg()` adds totals under the table, over every page of the filtered list.
- Money: `field.Money("price").Currency("EUR").Min(0)` with `column.Money("price").Currency("EUR")`. The model field must be an integer (`int64`, cents): the panel stores minor units and refuses to start on a float. Through the JSON API a number is cents and a string is an amount ("12.50"); `Min`/`Max` are in whole amounts.
- `field.Time("opens_at")` stores "09:30" in a string column. `field.CheckboxList("payments").Options(...)` stores the picked values as a JSON array in a text column; show it with `column.Tags("payments").Map(...)` for labels.
- `field.File("photos").Image().Multiple(8)` is a gallery (a JSON array of paths in a text column; `column.Image` shows the first). `field.RichText("body")` is a formatting editor; the panel keeps only safe tags, on save and on display.
- Panel pages and per-user features in `admin.Config`: `Profile = admin.Profile[models.User]()`; `Settings = []field.Field{...}` (+ `CanSettings`), read in the app with `admin.Setting(ctx, "name")` / `admin.SettingString(ctx, "name", fallback)`; `Notifications = true` and `admin.Notify(ctx, userID, admin.Notification{Title: "...", URL: "/admin/r/..."})`; `SavedViews = true`. Each adds its own migration: run `migrate`.
- `column.Toggle("published")` is a switch in each row; it needs a `field.Toggle` of the same name in the form.
- `column.Text("phone").Editable()` (also Number, Money, Select) edits the value in the table: click, Enter saves, Escape cancels. It saves through the form field of the same name, with its rules and `Can(OpUpdate)`; the app refuses to start if that field is missing, read-only, conditional or create-only.
- The list's download button offers CSV and Excel (`/api/r/{resource}/export?format=xlsx`); both follow the list's filters, search, sort and visible columns, and need `OpExport`.
- `Meta{SoftDeletes: true}` keeps deleted records in a trash. The model needs `DeletedAt *time.Time` and the table `table.SoftDeletes()`. Index such a table for its list with pairs that start with `deleted_at` (`table.Index("deleted_at", "created_at")`, one per sortable column and filter), never `deleted_at` alone: that one makes SQLite sort the whole table on every page.
- `Meta{Group: "Directory"}` puts the resource under a menu heading.
- Dashboard numbers and charts go in `admin.Config.Widgets`: `widget.CountStat("Companies", "companies")`, `widget.PerDay("New companies", "companies", "created_at", 30)`, or `widget.NewStat` / `widget.Line` / `widget.Bar` with your own function. Charts are one series each.
- `admin.Config.ActivityLog = true` records every write made in the panel (it adds a migration: run `migrate`).

## Who sees what

- `admin.Config.CanAccess` guards the whole panel. Without it every request is denied.
- `Query` narrows everything the panel does for a resource, including opening a record by id (rows outside the scope answer 404):

  ```go
  func (Companies) Query(r *web.Request, q *model.Builder[models.Company]) *model.Builder[models.Company] {
      return q.WhereEq("owner_id", models.CurrentUser(r).ID)
  }
  ```

- `Can` allows or denies each operation; `record` is nil for questions about the resource as a whole (list it, create one). Denying `admin.OpView` with a nil record hides the resource from the menu. The operations are `OpView`, `OpCreate`, `OpUpdate`, `OpDelete`, `OpRestore`, `OpForceDelete`, `OpExport`, `OpImport` and `OpAction` (`admin.ActionName(r)` names the action). Write `Can` as an allow list: a `switch` that denies by default does not let a new operation through. Its signature is checked at startup; a wrong one (record by value, a pointer receiver on a value resource) stops the app with the expected signature.

  ```go
  func (Companies) Can(r *web.Request, op admin.Op, c *models.Company) error {
      if op == admin.OpDelete && c != nil && c.Published {
          return auth.Deny("Unpublish the company first.")
      }
      return nil
  }
  ```

## Pages, roles, tenants, plugins

- **Own pages:** `c.Pages = []page.Page{page.New("reports", "Reports").Icon("chart").Can(onlyAdmins).Blocks(...)}` at `{path}/p/{slug}`. Blocks: `page.Markdown`, `page.MarkdownFunc`, `page.Widgets(...)`, `page.Table(label, rowsFn).With(column...)`, `page.Form(name, label, handler).With(field...).Submit("Run").Confirm()`; `.Half()` puts two side by side. A form's handler has the action signature, `func(r *web.Request, in action.Input) (action.Result, error)`, and its values pass the fields' rules first.
- **Roles:** `c.Roles = &admin.Roles{Of: func(r) string { return user's role }, Super: "admin", List: []admin.Role{{Name: "editor", Label: "Editor", Grant: []string{"companies:view", "companies:update"}}}}`. Grants are `resource:op` (`view`, `create`, `update`, `delete`, `restore`, `force_delete`, `export`, `import`, `action`); the Super role edits the matrix in the panel and is never limited by it. With Roles on, a page without `Can` and settings without `CanSettings` are Super-only. A resource's own `Can` still applies on top of the matrix.
- **Tenants:** `c.Tenancy = &admin.Tenancy{Column: "team_id", Of: func(r) []admin.Tenant {...}}`. Every resource whose model has the column is narrowed to the current tenant everywhere (lists, counts, search, export, pickers, record by id); new records get it; the user switches in the menu. Your own handlers, widgets and pages read `admin.CurrentTenant(r)` and narrow their own queries.
- **Accounts:** `c.TwoFactor = admin.TwoFactor[models.User]()` (authenticator codes on the user's Security page, recovery codes), `c.PasswordReset = admin.PasswordReset[models.User]()` (the model needs a `MailAddress` method), `c.Profile = admin.Profile[models.User]()`. Each adds migrations: run `migrate`.
- **Widgets that cost:** `widget.NewStat(...).CacheFor(time.Minute)` keeps a widget's value per user (and tenant) for that long; `CountStat` and `PerDay` are cached already.
- **Plugins:** a plugin is a Go package with `Name() string` and `Register(r *admin.Registry) error`; the app adds it with `c.Plugins = []admin.Plugin{blog.New()}`. Through the Registry it adds `Resources`, `Pages`, `Widgets`, `Settings` (named `<plugin>_...`), `Migrations`, `Routes` (mounted at `{path}/plugins/{name}/`, behind the panel's sign-in) and `Assets`/`Script`. Two parts claiming one name stop the app, naming both owners.
- **Reacting to writes:** every write made in the panel dispatches `admin.RecordChanged{Resource, RecordID, Action, UserID}` after its transaction commits; listen with `laravel.Listen(func(ctx context.Context, e admin.RecordChanged) error {...})` to reindex search, clear a cache or notify someone.

## Installing into an app

- In an app without the panel: `go run github.com/tungstengo/tungsten/admin/cmd/install@latest` from its root, then set `ADMIN_EMAILS` in `.env` and `go run . migrate`. It writes `panel/` and edits `bootstrap/app.go`; rerunning changes nothing. A model added later gets its resource with `laravel admin:resource Name` and a line in `panel.Configure`.

## Media

- `field.Media("photos").Image().Multiple(8).Disk("public")` attaches files with no model column; `column.Media("photos")` shows them. Prefer it to `field.File(...).Multiple(n)` when files need alt text, thumbnails or more than a handful. Run `migrate` after adding the first one. Uploads are capped at 10 MB unless `MaxKB(n)` says otherwise; CSV import leaves Media fields out.
- A save attaches only files the same user uploaded through `/api/upload` for that field (the name is signed), each once. Do not build paths yourself in a client; to attach files from code, use `admin.AddMedia`.
- Read files in app code with `admin.MediaOf(ctx, "products", id, "photos")`; attach existing files (seeders, imports) with `admin.AddMedia(ctx, admin.NewMedia{Resource: "products", RecordID: id, Collection: "photos", Disk: "public", Path: p, Alt: "..."})`.

## User dashboards

- `c.Dashboards = true` lets users build and share their own dashboards from the resources; nothing to declare. Only Table columns the user sees can be measured (Number/Money), dated (Date) or grouped (Text, Badge, BelongsTo, Boolean). Run `migrate`.

## Translations

- `c.Locales = []string{"en", "tr"}` (default first) and `field.Text("name").Translatable()` (Text, Textarea, Markdown, RichText): the column keeps JSON per language. Read it with `admin.Translation(value, "tr", "en")`, never by parsing the JSON yourself. Columns need no change.

## Shared tags

- `field.Tags("topics").Shared()` + `column.Tags("topics").Shared()` + `filter.Tags("topics")`: tags kept by the panel (no column), suggested while typing, filterable. Use `field.Tags` without `Shared` for a plain "a, b" column. Run `migrate` after adding the first one.

## Themes

- Users pick theme, mode (system, light, dark) and density (comfortable, compact) at `{path}/appearance`; it is kept in their browser. `c.Theme` and `c.Density` are the starting values: built-in `classic`, `slate`, `contrast`.
- A new theme is a CSS file under `[data-theme='name']` that sets tokens with `light-dark(light, dark)`: `--color-canvas`, `--color-surface`, `--color-ink`, `--color-accent` (see `admin.Theme`), `--radius-md/lg/xl`, `--font-heading`. Register it with `c.Themes = []admin.Theme{{Name, Label, Stylesheet: "/css/x.css"}}` (served by the app) or a plugin's `r.Themes(...)` with a file of its `r.Assets`. Never change layout in a theme.
- Give status badges meaning: `column.Badge("status").Tones(map[any]string{"active": "positive", "draft": "neutral", "archived": "warning"})`. Tones: neutral, accent, positive, warning, danger.

## Testing a resource

Use the app's `tests.New(t)` client against the panel's JSON API, which is what the UI calls:

```go
client.GetJSON("/admin/api/r/companies?filter[city]=Ankara").AssertOK().AssertJSONPath("total", 3)
client.PostJSON("/admin/api/r/companies", map[string]any{"name": ""}).
    AssertUnprocessable().AssertJSONPath("errors.name.0.rule", "required")
client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{1, 2}}).AssertOK()
```

Endpoints: `GET /api/r/{resource}/counts`, `POST /api/r/{resource}/import[?dry_run=1]` (multipart `file`), `GET /api/schema`, `GET /api/dashboard`, `GET|POST /api/r/{resource}`, `GET|PATCH|DELETE /api/r/{resource}/{id}`, `POST /api/r/{resource}/actions/{action}`, `GET /api/r/{resource}/options/{field}?q=`, `POST /api/upload?resource=&field=`.
