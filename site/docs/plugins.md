# Plugins

A plugin adds a part someone else wrote: a blog, a shop's orders, an audit report, a set of themes. It is an ordinary Go package; an app adds it with `go get` and one line:

```go
c.Plugins = []admin.Plugin{blog.New()}
```

## Official plugins

| Plugin | What it adds |
| --- | --- |
| [Queue monitor](https://github.com/tungstengo/tungsten/tree/main/plugins/queue) | Jobs pending, delayed and running; failed jobs with Retry; jobs per hour; the scheduler's heartbeat and each task's runs |

```shell
go get github.com/tungstengo/tungsten/plugins/queue
```

## Writing one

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
    r.Widgets(widget.CountStat("Posts", "posts"))
    return nil
}
```

`Register` runs once at startup, after the app's own configuration.

| Registry method | Adds |
| --- | --- |
| `Resources(...)` | Resources, in the menu after the app's own |
| `Pages(...)` | [Pages](../pages-and-settings/) |
| `Widgets(...)` | Dashboard widgets |
| `Settings(...)` | Fields on the Settings page; name them `<plugin>_...` |
| `Migrations(...)` | The plugin's tables, run by the app's `migrate` |
| `Routes(func(*routing.Router))` | Endpoints at `{path}/plugins/{name}/`, behind the panel's sign-in and `CanAccess` |
| `Assets(fs.FS)` | Files served at `{path}/plugins/{name}/assets/` |
| `Script(file)` | One of its Assets loaded as a script, for [custom components](../custom-components/) |
| `Themes(...)` | Themes whose stylesheets are files of its Assets |
| `App()` | The app's own Laravel for Go registrar, for event listeners, scheduled tasks, commands and jobs; name them after the plugin |

## Rules

- **Names are unique.** A plugin's name is lowercase letters, digits and dashes. Two parts claiming one name, a resource slug, a page, a setting or a migration, stop the app with both owners named.
- **Same rules as the app.** A plugin's resources are checked at startup like the app's, answer to `Can`, `Query`, roles and tenancy, and appear in search and the activity log.
- **Stable on purpose.** The `Plugin` interface is two methods. What a plugin may add grows as new `Registry` methods, which never break a plugin already written.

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
