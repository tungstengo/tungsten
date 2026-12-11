<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="brand/logo-dark.svg">
    <img src="brand/logo.svg" alt="Tungsten" height="72">
  </picture>
</p>

# Tungsten

The admin panel for [Laravel for Go](https://laravel.com/go). Describe a model in a few lines of Go and get lists with search, filters and tabs, forms with validation, detail pages, bulk actions, exports, roles, two-factor sign-in and dashboards at `/admin`. The interface is a React app embedded in the package, so your app needs no Node of its own: `go build` gives one binary with the panel inside.

![The admin panel: dashboard, filtered list, Ctrl+K search, a form, dark theme](admin/docs/demo.gif)

**Try it:** [demo.tungstengo.com](https://demo.tungstengo.com/admin), a car dealership's site and panel (sign in as dealer@example.com / password). It resets every hour.

**Docs: [tungstengo.com/docs](https://tungstengo.com/docs/)** · Status: before v0.1 (January 2027) · Go 1.27+ · MIT

## Install

In your Laravel for Go app's root:

```sh
go run github.com/tungstengo/tungsten/admin/cmd/install@latest
```

It writes a resource for each model, registers the panel in `bootstrap/app.go`, adds `ADMIN_EMAILS` to `.env` and copies the panel's agent skill, and never overwrites your files. Then put your email in `ADMIN_EMAILS`, run `go run . migrate` and open `/admin`. [admin/README.md](admin/README.md) has the whole guide.

## Try the demo

[`demo-app/`](demo-app) is a Laravel for Go app that uses the panel on a business-directory dataset; [`examples/shop`](examples/shop) is a shop's back office; [`examples/gallery`](examples/gallery) is a car dealership whose public site and back office are one binary.

```sh
cd demo-app && cp .env.example .env
go run . migrate:fresh --seed     # admin@example.com / password
go run .                          # http://127.0.0.1:8000/admin
```

## parity

Moving a Laravel PHP app to Go? [**parity**](https://github.com/tungstengo/parity), from the same organization, sends the same requests to the old app and its port and reports every difference: status codes, JSON, Inertia props and database rows.

## Developing

```sh
cp demo-app/.env.example demo-app/.env     # once: the demo app's tests read DATABASE_URL from .env
go test ./admin/... ./demo-app/... ./examples/shop/... ./examples/gallery/...
golangci-lint run ./...                    # in admin/, examples/shop/ and examples/gallery/; config in .golangci.yml
cd admin/ui && npm ci && npm test && npm run build   # the panel's UI; commit admin/dist
```

[CONTRIBUTING.md](CONTRIBUTING.md) lists what a pull request needs.
