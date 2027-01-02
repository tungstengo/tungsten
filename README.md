<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="brand/logo-dark.svg">
    <img src="brand/logo.svg" alt="Tungsten" height="72">
  </picture>
</p>

# Tungsten

[![CI](https://github.com/tungstengo/tungsten/actions/workflows/ci.yml/badge.svg)](https://github.com/tungstengo/tungsten/actions/workflows/ci.yml)
[![Nightly compatibility](https://github.com/tungstengo/tungsten/actions/workflows/compat.yml/badge.svg)](https://github.com/tungstengo/tungsten/actions/workflows/compat.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/tungstengo/tungsten/admin.svg)](https://pkg.go.dev/github.com/tungstengo/tungsten/admin)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Laravel for Go v0.7](https://img.shields.io/badge/Laravel%20for%20Go-v0.7-FF2D20)](https://laravel.com/go)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

The admin panel for [Laravel for Go](https://laravel.com/go). Describe a model in a few lines of Go and get lists with search, filters and tabs, forms with validation, detail pages, bulk actions, exports, roles, two-factor sign-in and dashboards at `/admin`. The interface is a React app embedded in the package, so the panel needs no Node or build step: `go build` gives one binary with the panel inside.

![The admin panel: dashboard, filtered list, Ctrl+K search, a form, dark theme](admin/docs/demo.gif)

**Try it:** [demo.tungstengo.com](https://demo.tungstengo.com/admin), a car dealership's site and panel, with the system health and log viewer plugins (sign in as dealer@example.com / password). For everything at once, [full.tungstengo.com](https://full.tungstengo.com/admin) runs the demo app in this repository with all seven official plugins and three roles (admin@, editor@ or viewer@example.com / password). [hotel.tungstengo.com](https://hotel.tungstengo.com) is the largest example: four hotels, their booking site and their back office, with roles, a room chart and charts that compare the houses (sign in at `/admin` with the accounts on the page). All three reset every hour.

**Docs: [tungstengo.com/docs](https://tungstengo.com/docs/)** · Status: before v0.1 (January 2027) · Go 1.27+ · MIT

## Why

- **One Go binary.** The panel and its interface compile into your app: no Node, no PHP, no asset step to deploy.
- **Fast under load.** With 100 users signed in at once, five times the pages per second of Filament 5 on Octane, at 90 MB of memory against 378 ([bench/README.md](bench/README.md), and a workflow to run it yourself).
- **Your users' language.** The interface in English, Arabic (right to left), German, Spanish, French, Brazilian Portuguese and Turkish; each user picks theirs. All but English and Turkish are machine translations so far; corrections are welcome.
- **Safe before you configure anything.** Closed until you say who may enter, a strict CSP, rich text cleaned on the server, uploads checked by their bytes ([SECURITY.md](SECURITY.md)).

## A resource

```go
type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta {
    return admin.Meta{Slug: "companies", Label: "Companies"}
}

func (Companies) Table() []column.Column {
    return []column.Column{
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Toggle("published"),
        column.Date("created_at").Since().Sortable(),
    }
}

func (Companies) Form() []field.Field {
    return []field.Field{
        field.Text("name").Required().Max(160),
        field.BelongsTo("category_id", "categories").Required(),
        field.Toggle("published"),
    }
}
```

That is a list with search, sorting and toggles that save in place, a validated form and a detail page. A trash, filters, tabs, actions, roles and dashboards are one method or `Config` field each.

## Install

In your Laravel for Go app's root:

```sh
go get github.com/tungstengo/tungsten/admin@latest
go run github.com/tungstengo/tungsten/admin/cmd/install
```

Add `--sqlite` to the second line on a computer with no PostgreSQL. The installer writes a resource for each model, registers the panel in `bootstrap/app.go`, adds `ADMIN_EMAILS` to `.env` and copies the panel's agent skill, and never overwrites your files. Then `go run . migrate`, `go run . admin:make-user` (your account, added to `ADMIN_EMAILS`) and `go run . serve`, and open `/admin`. [admin/README.md](admin/README.md) has the whole guide.

Working with an AI agent? [This text](admin/docs/installation.md#let-your-ai-agent-do-it) has it install the panel for you.

## Official plugins

Each is a Go module of its own: `go get` it, add it to `c.Plugins`, run `migrate`.

| Plugin | What it adds |
| --- | --- |
| [Queue monitor](plugins/queue) | Jobs pending, delayed and running; failed jobs with Retry; the scheduler's heartbeat and each task's runs |
| [System health](plugins/health) | The database, cache, disk, queue, scheduler and production settings checked; memory, uptime and the running build |
| [Log viewer](plugins/logs) | The app's warnings and errors from its server and workers, searchable, kept 14 days |
| [Backups](plugins/backup) | The database copied every day and on demand, the last few kept, to download |
| [Impersonation](plugins/impersonate) | "Sign in as" on your users, with a banner and one click back |
| [Calendar](plugins/calendar) | Records of any resource with a date by month, by week or as a list, as each user may see them |
| [AI assistants](plugins/mcp) | Claude and other assistants read the records you open to them over MCP, each as its user; nothing can be written |

```go
c.Plugins = []admin.Plugin{queuepanel.New(), health.New(), logs.New(), backup.New(), impersonate.New[models.User](), mcp.New[models.User]().Resources("orders")}
```

Backups and "Sign in as" are for the super role. In a panel without roles nobody may use them until your app says who.

Writing your own is a type with two methods; [Plugins](https://tungstengo.com/docs/plugins/) has the guide and what a plugin may count on.

## Run the examples locally

[`demo-app/`](demo-app) is a Laravel for Go app that uses the panel on a business-directory dataset; [`examples/shop`](examples/shop) is a shop's back office; [`examples/gallery`](examples/gallery) is a car dealership whose public site and back office are one binary; [`examples/hotel`](examples/hotel), the largest, is four hotels with their booking site and back office.

```sh
cd demo-app && cp .env.example .env
go run . key:generate             # sessions and two-factor secrets need an app key
go run . migrate:fresh --seed     # admin@example.com / password
go run . serve                    # http://127.0.0.1:8000/admin
```

## Versions and limits

An alpha (`admin/v0.1.0-alpha.N`) may change the API. From the first release candidate (`admin/v0.1.0-rc.1`) on, only faults are fixed, and a public name changes only if the stable Laravel for Go leaves no other way. Each change is in the [changelog](CHANGELOG.md) with what to write instead, and migrations are forward-only. The panel is built on Laravel for Go, itself in beta (tested with v0.7.0). 0.1 is planned for early January 2027, with the stable release of Laravel for Go. [Versions and limits](https://tungstengo.com/docs/versions/) has the promises, the compatibility table, the road to 0.1 and the known limits: row visibility belongs in `Query`, plugins run inside your app, and the project has one maintainer so far. Every night CI tests the panel against the newest Laravel for Go.

## parity

Moving a Laravel PHP app to Go? [**parity**](https://github.com/tungstengo/parity), from the same organization, sends the same requests to the old app and its port and reports every difference: status codes, JSON, Inertia props and database rows.

## Developing

```sh
cp demo-app/.env.example demo-app/.env     # once: the demo app's tests read DATABASE_URL from .env
go test ./admin/... ./demo-app/... ./examples/shop/... ./examples/gallery/... ./examples/hotel/... ./examples/plugin-starter/... \
  ./plugins/backup/... ./plugins/calendar/... ./plugins/health/... ./plugins/impersonate/... ./plugins/logs/... ./plugins/mcp/... ./plugins/queue/...
golangci-lint run ./...                    # in each module; config in .golangci.yml
cd admin/ui && npm ci && npm test && npm run build   # the panel's UI; commit admin/dist
```

[CONTRIBUTING.md](CONTRIBUTING.md) lists what a pull request needs.
