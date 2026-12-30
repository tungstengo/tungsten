# Admin panel for Laravel for Go

A ready-made admin panel for [Laravel for Go](https://laravel.com/go) apps: describe a model in a few lines of Go and get list, search, filters, forms, detail pages with related records, uploads, bulk actions, a trash, CSV export, an activity log and a dashboard with charts at `/admin`. The interface is a React app embedded in the package, so your app needs no Node or Vite of its own.

![The panel in ten seconds: dashboard, a filtered list with tabs and a saved view, Ctrl+K search, a form with a photo gallery and opening hours, dark theme](docs/demo.gif)

**Try it:** [demo.tungstengo.com](https://demo.tungstengo.com/admin), a car dealership's site and panel (sign in as dealer@example.com / password). [full.tungstengo.com](https://full.tungstengo.com/admin) is the repository's demo app with all seven official plugins and three roles (admin@, editor@ or viewer@example.com / password). Both reset every hour.

**Docs:** [tungstengo.com/docs](https://tungstengo.com/docs/), and the same pages for this version in [`docs/`](docs/README.md), one Markdown file a topic, so you and your AI agent can read them offline.

## Install

In your app's root:

```sh
go get github.com/tungstengo/tungsten/admin@latest
go run github.com/tungstengo/tungsten/admin/cmd/install
```

Add `--sqlite` to the second line on a computer with no PostgreSQL: a new app expects one, and the installer moves it to a SQLite file. The installer writes a resource for each model in `models/` (`panel/companies.go`, …), `panel/panel.go` with the resource list and who may use the panel, and `admin.New(panel.Configure)` in `bootstrap/app.go`. It also adds `ADMIN_EMAILS=` to `.env` and copies the panel's agent skill. It leaves what is already there alone, so it is safe to run again; `--dry-run` shows what it would do. Then:

```sh
go run . migrate
go run . admin:make-user   # your account; adds your email to ADMIN_EMAILS
go run . serve             # open /admin and sign in
```

`admin:make-user` asks for a name, an email and a password, or takes them as `--name`, `--email` and `--password` (as an AI agent would). The installer's `--migrate` runs `migrate` for you. Only signed-in users listed in `ADMIN_EMAILS` get in until you write your own rule in `panel/panel.go`.

### By hand

```sh
go get github.com/tungstengo/tungsten/admin
```

Register the panel, which gives the app its `admin:` commands:

```go
// bootstrap/app.go
Packages: []laravel.Package{
    admin.New(func(c *admin.Config) {
        c.CanAccess = func(r *web.Request) error {
            u := models.CurrentUser(r)
            return auth.Allow(u != nil && u.IsAdmin) // IsAdmin is a field of your own
        }
    }),
},
```

Then write a resource and add it beside `CanAccess`:

```sh
laravel admin:resource Company          # writes panel/companies.go from models.Company
```

```go
c.Resources = []admin.Resource{panel.Companies{}}
```

Open `/admin`. Without `CanAccess` the panel stays locked.

## Your brand

```go
admin.New(func(c *admin.Config) {
    c.Brand = "Acme"                     // ADMIN_BRAND
    c.Logo = "/brand/logo.svg"           // ADMIN_LOGO; a path in public/ or an https URL
    c.LogoDark = "/brand/logo-dark.svg"  // optional, for the dark theme
    c.Color = "#0e7c66"                  // ADMIN_COLOR; replaces the blue accent
    c.Favicon = "/brand/icon.png"
})
```

The colour is written into the page itself, so there is no flash of the default; the dark theme uses a lighter mix of it. A colour that is not `#rrggbb`, or a logo that is not a path or an http(s) URL, stops the app at startup instead of breaking the page.

## A resource

```go
type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta {
    return admin.Meta{Slug: "companies", Label: "Companies", Singular: "company", Icon: "building", DefaultSort: "-created_at"}
}

func (Companies) Table() []column.Column {
    return []column.Column{
        column.Image("logo"),
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Badge("published").Map(map[any]string{true: "Live", false: "Draft"}),
        column.Date("created_at").Since().Sortable(),
    }
}

func (Companies) Form() []field.Field {
    return []field.Field{
        field.Text("name").Required().Max(160),
        field.BelongsTo("category_id", "categories").Required(),
        field.File("logo").Image(),
        field.Toggle("published"),
    }
}

func (Companies) Filters() []filter.Filter {
    return []filter.Filter{filter.BelongsTo("category_id", "categories"), filter.Boolean("published"), filter.DateRange("created_at")}
}

func (Companies) Actions() []action.Action {
    return []action.Action{action.Bulk("publish", "Publish").Handle(publish)}
}
```

Optional `Query(r, q)` narrows every query for a user (records outside it answer 404), and `Can(r, op, record)` allows or denies each operation. See [`.agents/skills/admin-panel/SKILL.md`](.agents/skills/admin-panel/SKILL.md), which `laravel admin:skills` copies into your app for AI agents.

| | |
| --- | --- |
| Fields | Text, Textarea, Markdown (with preview), Number, Money (`.Currency("EUR")`, stored as integer cents, typed as 12,50 or 12.50), Time ("09:30"), Email, Password (hashed), Select, Radio, CheckboxList (several options, a JSON array), Tags, Toggle, Color, Slug (filled from another field), KeyValue (ordered pairs, e.g. opening hours), Repeater (a list of small forms, e.g. a company's branches), RichText (cleaned HTML), Date, DateTime, BelongsTo (searchable picker), BelongsToMany (multi-picker over a pivot table), File / Image (`.Multiple(8)` for a gallery), Hidden; `field.Section` (with `.Columns(1–4)` and `.Span(n)`; `column.Section` does the same for the detail page in `Detail()`), `field.Tab` for a tabbed form or `field.Step` for a wizard, and `.Half()` lay the form out; `.Default`, `.ReadOnly`, `.VisibleWhen("delivery", true)`, `.OnlyOnCreate` |
| Columns | Text, Number, Money (formatted by currency, totals too), Badge, Boolean, Toggle (switch in the row), Date (absolute or "3 days ago"), BelongsTo, BelongsToMany, KeyValue, Repeater, Image, Tags, Color, Markdown; `.HiddenByDefault()` starts one switched off; `.Editable()` changes a Text, Number, Money or Select value right in the table, through the form field of the same name and its rules |
| Detail pages | `Detail()` picks the fields, `column.Section` groups them in cards; every value with a form field has a pencil to edit it where it stands; `Relations()` with `admin.HasMany` lists related records under them, and New / Edit there open the form in a dialog over the page |
| Tables | `column.Number(...).Sum().Avg()` totals over all pages, saved personal views (`Config.SavedViews`), tabs with counts (`Tabs()`: "Live", "Drafts"…), CSV import with a dry run (`Meta{Import: true}`, all rows or none), column picker, page size, CSV or Excel export of every page (streamed; numbers, amounts and dates typed in Excel, header frozen, times in the viewer's time zone), trash with restore and delete forever (`Meta{SoftDeletes: true}`, the model needs `DeletedAt *time.Time`) |
| Actions | Bulk and row actions, header actions above the list (`action.Header`, run on no record), confirmations, actions that ask for input first (`.Form(fields...).Handle(...)`, checked like a form; one handler type, `func(r, action.Input) (action.Result, error)`) |
| Safety | `VisibleTo(func(r) bool)` hides a column from some users everywhere (list, record, form, export, search, filters, writes, activity), or only the form's field; saves made on an outdated record answer 409 and the form asks; unsaved changes ask before leaving |
| Pages | `Config.Profile = admin.Profile[models.User]()` (own name, email, password with the current one), `Config.Settings` read with `admin.Setting(ctx, name)` |
| Custom pages | `Config.Pages = []page.Page{page.New("reports", "Reports").Icon("chart").Blocks(...)}` at `{path}/p/{slug}`: blocks `page.Widgets`, `page.Markdown`, `page.Table(label, rows).With(columns...)`, `page.Form(name, label, fn).With(fields...).Confirm()`; `.Half()` puts two side by side, `.Can(...)` hides the page and its forms |
| Your own components | `Config.Scripts = []string{"/js/admin.js"}`; in it `Admin.register("field", "stars", Stars)` (also `"column"`, `"widget"`), using the panel's React (`Admin.h`). Then `field.Number("rating").Component("stars")`, `column.Number("rating").Component("stars")`, `widget.Custom("Map", "city-map", fn)`. Fields keep their type's server rules; a missing or failing component falls back to the built-in one |
| Security | Strict CSP with a per-request nonce and security headers on every panel response; `Config.PasswordReset = admin.PasswordReset[models.User]()` (email links); `Config.TwoFactor = admin.TwoFactor[models.User]()` (authenticator codes, recovery codes); `Config.Roles` (a role × resource × operation matrix edited in the panel). See SECURITY.md |
| Tenancy | `Config.Tenancy = &admin.Tenancy{Column: "team_id", Of: myTeams}`: a workspace picker in the menu; every model with the column is narrowed, new records get the tenant, other tenants' records 404; `admin.CurrentTenant(ctx)` for your own widgets |
| Notifications | `Config.Notifications` and `admin.Notify(ctx, userID, admin.Notification{Title, URL})`: a bell with an unread count |
| Dashboard | `Config.Widgets`: `widget.Count`, `widget.CountPerDay` (what a resource's list shows), `widget.TableCount`, `widget.TableCountPerDay` (a whole table), or your own `widget.NewStat`, `widget.Line`, `widget.Bar` |
| Everywhere | Sign-in page, Ctrl+K search across resources, menu groups (`Meta.Group`) and counts, light/dark/system theme, seven interface languages (English, Arabic right to left, German, Spanish, French, Brazilian Portuguese, Turkish) with [your labels in them too](docs/languages.md), keyboard shortcuts (`?`), `Config.ActivityLog` for who changed what |
| Filters | Select, Boolean, DateRange, NumberRange, BelongsTo, Tags |
| Validation | Required, Min, Max, Email, Regex, Unique, plus option and relation checks; errors per field in the user's language |
| Security | Only form columns are written, only sortable columns sort, only declared filters filter; uploads are typed from their bytes and stored under random names |

## Media library

`field.Media("photos").Image().Multiple(8)` attaches files to any record without a column for them: the panel keeps them in its own table (`admin_media`, added by `migrate` once a form has a Media field), in a collection named after the field, with each file's name, size, order and, for pictures, alt text, size in pixels and two smaller copies (a 320 px thumbnail and a 1280 px preview, made with Go's own image packages). `column.Media("photos")` shows the first picture in the list and every file on the detail page.

- A save may attach only files the same user uploaded for that field (the stored name is signed with the app key over the user, resource and field, so nothing is kept in the session and parallel uploads never clash), each once, and keep only files that belong to that record: a request cannot point a record at someone else's file.
- Uploads are capped at 10 MB unless the field says `MaxKB(n)`. Thumbnails are made before the save's transaction, never while it holds the database; pictures share 192 MB while they are decoded, and one too large for that (about 50 megapixels, 25 for a 16-bit PNG or a progressive JPEG) is kept without them.
- Files left out of a save are removed, their rows with the save and their files after it commits; a record deleted for good takes its files along.
- In your own code: `admin.MediaOf(ctx, "products", id, "photos")` reads a collection (with `URL`, `Thumb`, `Preview`, `Alt`), and `admin.AddMedia(ctx, admin.NewMedia{...})` attaches a file already on a disk, from a seeder or an import.

## User dashboards

`c.Dashboards = true` adds **Dashboards** to the menu: each user builds their own from the lists they can see (a number, a line or bar chart, or a table; count, total, average, lowest or highest of a Number or Money column; per day, week or month of a Date column, or split by a column's values; narrowed to a tab and the last days) and may share one with everyone in their tenant. There are no data sources to declare: every widget is the resource's own query, scope, tenant and tab included, run with the viewer's rights, so a shared dashboard never shows anyone what they may not see. Charts group by local day, week (from Monday) or month, across summer-time changes too. Run `migrate` after turning it on.

## Translations

`c.ContentLocales = []string{"en", "tr"}` names the content languages, the default first; `field.Text("name").Translatable()` (also Textarea, Markdown, RichText) then keeps one value per language in the column as JSON (`{"en": "Tea", "tr": "Çay"}`). The form gets a language switcher; `Required` asks for the default language, the other rules apply to each. Lists, detail pages, pickers and search show the user's content language, falling back to the default; a value stored as plain text before counts as the default language, so making a field Translatable needs no data migration. An edit that sends plain text (the API, an editable table cell) changes the default language and keeps the others. In your code: `admin.Translation(product.Name, "tr", "en")`, and `admin.Translations(product.Name, "en")` for the languages it has a text in.

## Shared tags

`field.Tags("topics").Shared()` keeps tags in the panel's tag tables instead of a column: as the user types, the form suggests the tags in use, most used first; "Vegan" and " vegan" are one tag; `filter.Tags("topics")` finds records by tag and `column.Tags("topics").Shared()` shows them. `Shared("product")` lets fields of several resources share one pool; under tenancy each tenant has its own. Suggestions come only from records the user may see, so they never show another tenant's tags or those on rows a scope hides. `admin.TagsOf(ctx, "products", id, "topics")` reads them in your code.

## Themes

Each user picks a theme, light or dark mode and a density on the Appearance page (in the user menu); the change applies at once, with no build and no reload. The panel ships three themes, and an app or a plugin can add more.

| Classic | Slate | Contrast |
| --- | --- | --- |
| ![Classic](docs/themes/classic-light.png) | ![Slate](docs/themes/slate-light.png) | ![Contrast](docs/themes/contrast-light.png) |

```go
c.Theme = "slate"      // the starting theme (ADMIN_THEME); users may pick another
c.Density = "compact"  // or "comfortable" (ADMIN_DENSITY)
c.Themes = []admin.Theme{{Name: "forest", Label: "Forest", Stylesheet: "/css/forest.css"}}
```

A theme is one CSS file that sets the panel's tokens under its name, light and dark at once:

```css
[data-theme='forest'] {
    --color-canvas: light-dark(#f4f6f1, #0f1410);
    --color-accent: light-dark(#2f6b3a, #8fd19c);
    --radius-md: 0.5rem;
    --font-heading: 'Fraunces', Georgia, serif;
}
[data-theme='forest'] .adm-sidebar { color-scheme: dark; background: #1f3a26; }
```

Themes change colours, corners, shadows, fonts and one signature touch through the hooks `.adm-sidebar`, `.adm-main`, `.adm-card`, `.adm-table` and `.adm-input`; layout and controls stay the same everywhere. `color-scheme: dark` on a hook turns everything inside it to the dark palette, which is how a theme gets a dark menu in a light panel. The token list is on `admin.Theme`. `Config.Color` is Classic's accent. Badges take meaningful colours with `column.Badge("status").Tones(map[any]string{"paid": "positive", "refunded": "danger"})`.

A plugin can bring themes of its own, with their fonts, through `Registry.Themes`; see the [plugins docs](https://tungstengo.com/docs/plugins/).

## Large tables

The list reads only the page it shows: ids first (`LIMIT`/`OFFSET` on an index), then those rows; counts, sums and the widgets of dashboards built in the panel are cached for a few seconds, and a widget written in Go is when you give it `CacheFor`. That is fast only if the database can walk an index in the list's order, so index what your lists sort and filter by. On a table with `SoftDeletes` on SQLite or MySQL, **start each of those indexes with `deleted_at`**: every list asks for `deleted_at is null`, and a `deleted_at` index of its own (which rules out almost nothing) tempts SQLite into sorting the whole table.

```go
schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
	table.Index("deleted_at", "created_at") // the default sort
	table.Index("deleted_at", "name")       // a sortable column
	table.Index("deleted_at", "city")       // a filter
})
```

PostgreSQL cannot walk those pairs in the list's order. There, put the sort column first and keep `deleted_at` first only for filters: `table.Index("created_at", "id", "deleted_at")`. For searches, add a `pg_trgm` index over every searched column. The [performance docs](https://tungstengo.com/docs/performance/) have both.

On a million companies in PostgreSQL this took page 1 from 338 ms to 10 ms with its count cached ([bench/README.md](../bench/README.md)).

## Settings

| Variable | Default | |
| --- | --- | --- |
| `ADMIN_PATH` | `/admin` | Where the panel lives |
| `ADMIN_BRAND` | `Admin` | Name in the sidebar |
| `ADMIN_LOCALE` | the app's | Panel language for users who have not picked one, in place of `APP_LOCALE`: `en`, `ar`, `de`, `es`, `fr`, `pt-BR`, `tr`, or `auto` (the browser's) |
| `ADMIN_IDLE_MINUTES` | `0` | Signs a user out after that many minutes without using the panel; `0` leaves it to `SESSION_LIFETIME` |
| `ADMIN_COLOR`, `ADMIN_LOGO` | | Brand colour (`#rrggbb`) and logo path |

## Developing the UI

```sh
cd admin/ui && npm install && npm run build   # writes admin/dist, which is committed
```

`scripts/admin-demo.ps1` builds the UI, rebuilds `demo-app` and serves it at http://127.0.0.1:8000/admin (`-Fresh` reseeds the demo data).
