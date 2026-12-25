# Troubleshooting

The problems people meet first, with what causes each and what fixes it. If yours is not here, [ask in Discussions](https://github.com/tungstengo/tungsten/discussions/categories/q-a) or [open an issue](https://github.com/tungstengo/tungsten/issues/new/choose).

## A page fails because a table or column does not exist

A feature that keeps data (the activity log, notifications, file uploads, media, tags, a plugin) adds a migration that has not run, or a model has a field its table lacks. Run `go run . admin:doctor`: it names each missing migration, table and column with what to do, those a `Unique` rule, a pivot or a `TableCount` widget names included. Usually that is `go run . migrate`.

## "This account cannot use the admin panel."

The password was right, but `CanAccess` refused the user. An app set up with the installer lets in only the emails in `ADMIN_EMAILS`, so with none listed the panel stays locked for everyone. Put your email in `.env`, comma-separated for more, and restart the app:

```ini
ADMIN_EMAILS=you@example.com
```

A new app has no users yet: `go run . db:seed` makes `test@example.com` with the password `password`. [Sign-in and access](../access/) has how to replace the rule with your own, a role for example.

## "The admin panel is locked: set admin.Config.CanAccess."

The panel is closed until you say who may use it, and says so under the refusal at its sign-in page. Set `CanAccess` in the panel's configuration; the installer writes one that reads `ADMIN_EMAILS`.

## "The panel needs a signed-in user"

The full message names the fix: append `auth.Session[models.User]{}` to the web middleware group in `bootstrap/app.go`, after `StartSession`. The panel signs people in with your app's own session guard, and without it there is none. A new app from `laravel new --go` has it already.

## The database refuses to connect after `laravel new --go`

A new Laravel for Go app uses PostgreSQL by default (`DATABASE_URL=postgres://postgres@127.0.0.1/laravel` in `.env`). Start a PostgreSQL server and create the database, or point `DATABASE_URL` at the PostgreSQL server you have. The panel works on MySQL and SQLite too, but a new app is built with the PostgreSQL driver alone: name the other one in `Drivers` in `bootstrap/app.go`. The installer's `--sqlite` does it for SQLite.

## `laravel new` does not know `--go`

An older `laravel` command earlier on your `PATH` is answering, such as the one Laravel Herd installs. Run the Laravel CLI that supports Go apps by its full path, or put its folder first on your `PATH`.

## "Your session has expired."

A save was refused because you are no longer signed in, or because the page's security token no longer matches the session: the session ran out, or the app's key changed (a new `APP_KEY`, say, after a deploy). The form keeps what you typed. Copy it, reload the page, sign in if asked, and save again. If it happens on every save, check that the app's key and session settings are the same on every server.

## "400 Bad Request" on every page

With `APP_ENV=production`, Laravel for Go answers only the host in `APP_URL` and its subdomains. Set `APP_URL` to the address people open, and open that one: the server's IP address or `127.0.0.1` gets a 400 even when all is well. An app that serves other hosts too lists them in [`TrustHosts`](https://laravel.com/go/docs/middleware#trusting-hosts).

## One person's wrong passwords lock out everyone

Behind a load balancer every visitor seems to come from the balancer's address, so the sign-in limits, which count per address, are shared by all. Trust the load balancer as the [production guide](../production/#behind-a-load-balancer) shows.

## The system health page says the scheduler has never run

The [health plugin](../plugins/) checks that `schedule:run` runs every minute. Add it to cron (or your platform's scheduler) as the Laravel for Go deployment guide shows. An app that has no scheduler, or no queue worker, can leave those checks out:

```go
health.New().Skip("queue", "scheduler")
```

## "Vite has no build" in the logs

That warning is your app's, not the panel's: its own pages have no built front end yet. Run `npm run build` in the app (or `npm run dev` while you work). The panel's interface is built into the package and needs neither.

## After "Sign in as", I can't get back

While you are signed in as someone else, the panel shows a banner with **Back to my account**, also when that user may not use the panel: open `/admin` and it is there. Your app's own pages can offer the same button; the [impersonation plugin's README](https://github.com/tungstengo/tungsten/tree/main/plugins/impersonate) shows how.
