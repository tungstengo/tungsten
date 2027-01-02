# Plugins

A plugin adds a part someone else wrote: a blog, a shop's orders, an audit report, a set of themes. It is an ordinary Go package; an app adds it with `go get` and one line:

```go
c.Plugins = []admin.Plugin{blog.New()}
```

## Official plugins

| Plugin | What it adds |
| --- | --- |
| [Queue monitor](../queue-monitor/) | Jobs pending, delayed and running; failed jobs with Retry; jobs per hour; the scheduler's heartbeat and each task's runs |
| [Backups](../backups/) | The database copied every day and on demand (SQLite with VACUUM INTO, PostgreSQL and MySQL with their dump tools), the last few kept, to download |
| [Log viewer](../log-viewer/) | The app's warnings and errors from its server and workers, searchable and filtered by level, kept 14 days |
| [System health](../system-health/) | Checks the database, cache, disk, queue, scheduler and production settings; memory, uptime and the running build |
| [Impersonation](../impersonation/) | "Sign in as" on your users, to see the app as one of them; a banner with the way back; each start and return logged |
| [Calendar](../calendar/) | The records of any resource with a date by month, by week or as a list, each a link to its record, in tones you pick |
| [AI assistants (MCP)](../mcp/) | Claude and other assistants read the resources you name, each as the user who connected it and with a key of its own; nothing can be written |

Each has a page of its own, with its options and who may use it. All seven run in the [full demo](https://full.tungstengo.com/admin), which resets every hour. Backup downloads and keys for assistants are off for its demo accounts, which everyone shares.

```shell
go get github.com/tungstengo/tungsten/plugins/queue
go get github.com/tungstengo/tungsten/plugins/backup
go get github.com/tungstengo/tungsten/plugins/health
go get github.com/tungstengo/tungsten/plugins/logs
go get github.com/tungstengo/tungsten/plugins/impersonate
go get github.com/tungstengo/tungsten/plugins/calendar
go get github.com/tungstengo/tungsten/plugins/mcp
```

## Writing one

The quickest start is the [plugin starter](https://github.com/tungstengo/tungsten/tree/main/examples/plugin-starter): a small plugin with its own table, a resource, a page, a dashboard widget, a setting, a banner and tests, to copy and rename.

```shell
go run golang.org/x/tools/cmd/gonew@latest github.com/tungstengo/tungsten/examples/plugin-starter example.com/you/yourplugin
```

A plugin has a name and a `Register` method that adds its parts through the `Registry` it is given:

```go
package blog

type Plugin struct{}

func New() *Plugin { return &Plugin{} }

func (*Plugin) Name() string { return "blog" }

func (*Plugin) Register(r *admin.Registry) error {
    r.Resources(Posts{}, Authors{})
    r.Migrations(db.Migration{Name: "2026_12_01_000000_create_posts_table", Run: createPosts})
    r.Settings(field.Text("blog_title").Required())
    r.Widgets(widget.Count("Posts", "posts"))
    return nil
}
```

`Register` runs once at startup, after the app's own configuration.

| Registry method | Adds |
| --- | --- |
| `Resources(...)` | Resources, in the menu after the app's own |
| `Pages(...)` | [Pages](../pages-and-settings/) |
| `Widgets(...)` | Dashboard widgets |
| `Settings(...)` | Fields on the Settings page; name them `<plugin>_...`, with `_` for each dash of the plugin's name |
| `Migrations(...)` | The plugin's tables, run by the app's `migrate` |
| `Routes(func(*routing.Router))` | Endpoints at `{path}/plugins/{name}/`, behind the panel's sign-in and `CanAccess` |
| `ClientRoutes(signIn, func(*routing.Router))` | Endpoints at the same address for programs instead of the browser: [below](#endpoints-for-programs) |
| `Assets(fs.FS)` | Files served at `{path}/plugins/{name}/assets/`, to anyone, signed in or not: put nothing secret in them |
| `Script(file)` | One of its Assets loaded as a script, for [custom components](../custom-components/) |
| `Themes(...)` | Themes whose stylesheets are files of its Assets |
| `Banner(func(*web.Request) *admin.Banner)` | A line above every panel page while it returns one, with an optional button that POSTs to a path on this site; a signed-in user the panel refuses sees it too |
| `Path()` | What the panel's addresses start with, for links the plugin builds: `/admin`, or nothing for a panel at the root of its site, so `r.Path()+"/r/orders"` is right in both |
| `Check(func() error)` | A check run once every plugin has registered and the panel knows all its resources; its error stops the app, with the plugin's name |
| `ListColumns(slug)` | A resource's list columns, inside a `Check`: to refuse at startup a name the plugin was given that the list does not have |
| `App()` | The app's own Laravel for Go registrar, for event listeners, scheduled tasks, commands and jobs; name them after the plugin. A listener on `admin.RecordChanged` hears every write the panel makes ([Events](../events/)) |

## Reading a resource's records

A plugin that shows records another way, on a calendar, a map or a report, reads them with `admin.Rows`, as the signed-in user may see them in the resource's list: its roles, `Can`, `Query`, tenant and hidden columns all apply, so the plugin cannot show more than the list would.

```go
set, err := admin.Rows(r, "reservations", admin.RowsQuery{
    Columns: []string{"arrival", "departure", "guest_id"},
    Where:   []admin.Where{{Column: "arrival", Op: "<", Value: "2027-02-01"}, {Column: "departure", Op: ">=", Value: "2027-01-01"}},
    Sort:    "arrival",
})
// set.Data: one map per record, with its id; set.Labels["guest_id"][id]: the guest's name
// set.Total: how many records match, on every page
```

- **Columns** are list columns the user may see; `id` is always there. Another column, or a condition or an order on one, is an error.
- **Where** takes `=`, `!=`, `>`, `>=`, `<` and `<=`; the conditions all hold. With no value, `=` finds the records where the column is empty and `!=` those where it is not; with a value, `!=` keeps the empty ones too, as they do not hold it. **Search** finds what the list's search box finds.
- A condition's `Value` is what the column stores. `Text` in its place is the value as people write it, for one that a person or a program typed: `12.50` for an amount, `2026-12-24` or `2026-12-24 14:30`, `true`, a badge's label, the id of a BelongsTo's record. A day compared with a column of times is that whole day in the request's time zone. One that the column cannot hold is refused with a sentence that says what it holds, and so is any text for a column of tags, files, rich text, pairs, a Repeater or several languages, and `!=` for a column of times.
- **The time zone** is the one that `tz` in the request's address names, as the panel's lists send their reader's (`?tz=Europe/Istanbul`), and the app's without one. Times in `set.Text` are in it too. For a request that is not the panel's own, and where the zone must be the app's whatever the address says, empty `r.URL.RawQuery` first.
- **Limit** is at most `admin.MaxRows`, 1000, the default. **Page** 2 is the next so many.
- **Text** fills `set.Text`: each value as the list's export writes it, for a reader who is not a program. An amount is `12.50` where `set.Data` has the 1250 the column holds, a BelongsTo the related record's name, a badge its label. `set.Columns` says what each column is: its label, its type, a Money column's currency.
- A resource the panel does not have is `admin.ErrNoResource`; one the user may not view is the resource's own `auth.Deny`, which `web.Fail` answers with 403. A query the list could not answer is `admin.ErrBadQuery`; its text says what is wrong with the query and nothing of the records.

`admin.Record(r, slug, id)` reads one record's page the same way: the columns of its `Detail` that the user may see, with their text. A record that is not there, is out of the user's sight or is refused by the resource's `Can` is `admin.ErrNoRecord`; which of them is not told.

### Totals and groups

`admin.Totals` has the database work out figures over the records, by the same rules, so a report need not read them all to add them up:

```go
set, err := admin.Totals(r, "reservations", admin.TotalsQuery{
    Totals: []admin.Total{{Func: "sum", Column: "price"}, {Func: "avg", Column: "nights"}},
    By:     "arrival",
    Every:  "month",
})
// set.Groups: one for each month that has records: Text "2027-01", Count, and Totals {"18240.00", "2.4"}
```

- **Totals** are `sum`, `avg`, `min` and `max` of Number and Money columns, written as people write them: `12.50` for an amount. The least, the most or the average of no values is empty. `Count` is always there, and without `By` there is one group: all records.
- **By** is a list column the user may see. A group's `Value` is what the column stores, `nil` for the records without a value, and its `Text` what the list shows: a BelongsTo's name, a badge's label. A column of tags, files, rich text or several languages has no single value to group by.
- **Every** is needed with a column of days or times: `day`, `week` (from Monday), `month` or `year`, in the request's time zone as above, summer time included. A stretch without records is left out.
- **Sort** is `total` (the first figure, or the count without one) or `group`, with `-` before it for descending. Without it, days and times are in their order, and other groups have the largest total first. **Limit** is at most 1000, and `set.More` tells that there are more.
- **Where** and **Search** are those of `admin.Rows`, and so are the errors.

`admin.AboutResource(r, slug)` gives what a link to the resource needs: its label, the list columns the user may see, whether they may create one, and the fields they may fill on a new record's form (it takes `?field=value` for each, except passwords, files and BelongsToMany). It says false for a resource the user may not view.

A plugin's page or endpoint that should be the super role's, as a page without `Can` is, uses `admin.Super` as its rule. It knows the user from the panel's own check, so on a route outside the panel (`Registry.App`) it refuses everyone: check the user there yourself. `admin.IsSuper(r)` tells whether roles are on and the user has the super one, for a page that shows such a user everyone's records and others their own.

With roles off `admin.Super` lets in everyone who may use the panel. Where that is too many, such as for a file that holds the whole database, refuse while neither `admin.IsSuper(r)` nor a rule of the app's own says yes, and tell the developer what to set: the backups and impersonation plugins do.

While an admin is signed in as someone else with the [impersonation plugin](../impersonation/), `admin.Behind(r)` names the admin; it is empty otherwise. Refuse there what only the user themselves should do: a key made in their name would outlive the visit.

On a public demo, everyone shares the accounts on the sign-in page. A plugin that hands out something a shared account should not get, such as a file with other people's data, checks `admin.IsDemoAccount(r)` first: the backups plugin lists backups to a demo account without download links.

## Endpoints for programs

`Routes` are for the panel's pages: they need the session of someone signed in to the panel, and a CSRF token to write. A command-line tool, a script or an assistant has neither. `ClientRoutes` adds endpoints for those, with a sign-in the plugin writes: a middleware that says whose request it is, such as `auth.Via` returns.

```go
r.ClientRoutes(auth.Via(func(r *web.Request) (*models.User, error) {
    return userOfKey(r, r.BearerToken()) // nil for a wrong key: the answer is 401
}), func(route *routing.Router) {
    route.Get("/orders", orders) // GET /admin/plugins/shop-api/orders
})
```

Behind it the panel's own checks run on every request, as they do for a page: `CanAccess`, the tenant and the roles. `admin.Rows`, `admin.Record` and `admin.Totals` read what that user may see, no more. Every error is JSON.

- **No cookie is read.** Being signed in to the panel in a browser opens nothing here, so another site cannot use a visitor's session. There is no session either: `r.Session()` stops with an error, in the app's own `Can`, `Query` and `VisibleTo` too, so ask `r.HasSession()` first where you use it.
- **The two-factor code is not asked for,** and the idle sign-out does not apply: both live in the session. Make whatever your sign-in accepts, such as a key, on a page of the panel, which is behind them.
- **Keep keys as you keep passwords:** store only a hash, show a key once, give it an end date, and let its owner revoke it. Limit how often a wrong one may be tried, as the panel does not know what your sign-in reads.
- **With [tenancy](../tenancy/),** say which tenant the program works in: `next(admin.InTenant(r, key.TenantID))` in the sign-in. `Tenancy.Of` still decides, and a user who may no longer work there is refused, never served in another. Without it the panel works in the user's first.

## Rules

- **Names are unique.** A plugin's name is lowercase letters, digits and dashes. Two parts claiming one name, a resource slug, a page, a setting or a migration, stop the app with both owners named (a migration of your app's own is outside this: `migrate` refuses two of one name).
- **Same rules as the app.** A plugin's resources are checked at startup like the app's, answer to `Can`, `Query`, roles and tenancy, and appear in search and the activity log.
- **Its words are English, with translations it may bring.** Write labels in English, and put what your code says through `lang.Get(r, "...")`. The app's owner can then translate both. To bring translations yourself, embed `tr.json`, `de.json` and so on, the English text as the key, and hand them over in `Register` with `r.App().Translations(files)`: `r.App()` is the app's registrar, `files` an `fs.FS` with the files at its root. A line in the app's own file wins over yours, and `admin:lang` lists only what you left out.
- **Stable on purpose.** The `Plugin` interface is two methods. What a plugin may add grows as new `Registry` methods, which never break a plugin already written.

## Compatibility

What a plugin author can count on, and what to do in return:

- **Name the panel you need.** Require the oldest panel release that has every `Registry` method and package you use (`go get github.com/tungstengo/tungsten/admin@v0.1.0-alpha.7`), not the newest. Go's module resolution then gives each app the newer of its own and yours, so your plugin keeps working as the app upgrades.
- **Additions only.** A new panel release may add `Registry` methods, `Config` fields, field and column types and options; adding never breaks a plugin. Until 0.1 an alpha may also rename or change something public, and a release candidate only if the stable Laravel for Go leaves no other way: the [changelog](https://github.com/tungstengo/tungsten/blob/main/CHANGELOG.md) lists each such change under **Changed** with what to write instead. From 0.1 on, a patch release changes nothing public, and before 1.0 a minor release lists every break.
- **Laravel for Go is shared with the app.** Your plugin's resources, migrations and handlers use the app's Laravel for Go: the version is the app's choice, within what the panel release supports ([Versions](../versions/#compatibility)). Use only its documented API, and leave model and table mapping to the panel.
- **Test against the panel you name and the current one.** `go test` with your `go.mod` as it is, then with `go get github.com/tungstengo/tungsten/admin@latest`. In a workspace, set `GOWORK=off` for the first: a `go.work` hides what your `go.mod` lacks.
- **Tag your releases** as `plugins/<name>/vX.Y.Z` in this repository, or plain `vX.Y.Z` in your own, and say in the notes which panel release you need.

The official plugins follow these rules, and so does the starter: each change to this repository tests them on the panel their `go.mod` names and on the newest. The table in [Versions](../versions/#compatibility) lists what each needs.

## A theme pack

```go
//go:embed assets
var assets embed.FS

func (*Pack) Register(r *admin.Registry) error {
    files, _ := fs.Sub(assets, "assets")
    r.Assets(files)
    r.Themes(admin.Theme{Name: "forest", Label: "Forest", Stylesheet: "forest.css", Pack: "Woodland"})
    return nil
}
```
