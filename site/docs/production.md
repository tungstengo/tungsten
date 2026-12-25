# Production

The panel is part of your app's binary, so you deploy it the way you deploy the app: follow the [Laravel for Go deployment guide](https://laravel.com/go/docs/deployment) for the build, the server, the process manager and the load balancer. This page lists only what the panel adds to it.

## Build

The panel's interface is built into the Go package, so it needs no Node step and no files next to the binary. `go build` is enough; run `npm run build` first only if your app has a frontend of its own.

```shell
go build -o app .
```

Build with the newest patch of your Go version (1.27.5 or later at the time of writing): the panel is a library, so your binary carries your Go's standard library and its fixes. `govulncheck ./...` in your app says what applies.

## Migrations

The panel creates its own tables, and only for the features you turn on: the activity log, settings, notifications, roles, two-factor sign-in, media, shared tags, user dashboards and saved views each add one, and a File or Media field adds `admin_uploads`, its note of each upload. Run the migrations on every deploy, before the new version serves requests, so a feature you turn on finds its table:

```shell
./app migrate --force
```

The panel's migrations are never renamed or edited once released, so upgrading the package only adds new ones.

Then check the panel against the database it will run on:

```shell
./app admin:doctor
```

It reports any of the panel's or its plugins' migrations that has not run, any resource whose table is missing or lacks a column its model has, and any `Unique` rule or `BelongsToMany` pivot that names a table or column the database lacks (which the startup checks cannot see: they read your Go code, not the database). Each problem comes with what to do, and the command exits with status 1, so a deploy script stops on it. A resource without a trash whose model keeps what it deletes is a warning, which does not stop the script. `--json` prints the same as JSON.

## Environment

```sh
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:...
APP_URL=https://example.com
ADMIN_EMAILS=you@example.com
```

| Variable | Why the panel needs it |
| --- | --- |
| `APP_KEY` | Encrypts two-factor secrets and keys the recovery codes and the signatures on uploaded file names. Keep it stable; to change it, list the old key in `APP_PREVIOUS_KEYS` so users keep their two-factor sign-in. |
| `APP_URL` | The address people open. In production, Laravel for Go answers only this host and its subdomains; any other gets a [400](../troubleshooting/#400-bad-request-on-every-page). |
| `APP_DEBUG=false` | With debug on, a server error's page shows its message to anyone. |
| `ADMIN_EMAILS` | Who may open the panel, if you kept the installer's `CanAccess` rule ([Access](../access/)). |
| `ADMIN_PATH` | Where the panel lives, `/admin` by default. |

Never set `Config.DemoAccounts` in a real app: it prints the passwords on the sign-in page.

## The scheduler

A file is uploaded when it is picked, before its form is saved, and a form may never be saved. The panel notes each upload, marks it when a save puts it in a record, and deletes those no save used for 24 hours, every hour at seventeen past through Laravel's scheduler. Run the scheduler as Laravel for Go's [scheduling guide](https://laravel.com/go/docs/scheduling#running-the-scheduler) says: one cron entry, every minute.

```cron
* * * * * cd /path/to/app && ./app schedule:run >> /dev/null 2>&1
```

Without it, nothing is deleted: `./app admin:prune-uploads` does the same by hand. Before deleting a file the panel looks for its path in every File field and in the media table, and files uploaded before it kept this note are never touched. One user may upload 500 MB a day (`ADMIN_UPLOAD_QUOTA_MB`).

## Images from elsewhere

The panel loads images from your site and from any https address. In an app whose users write rich text, name the hosts you use in `Config.ImageSources` or `ADMIN_IMAGE_SOURCES`, so that a picture pasted from another site does not tell that site who opened the record: see [Branding](../branding/#assets-from-elsewhere).

## More than one server

- **Rate limits and sessions.** Sign-in, two-factor and password-reset limits are kept in the app's cache store. The default `memory` store is per process and empties on every restart, so set `CACHE_STORE=database` or `redis`, and `SESSION_DRIVER=database` or `redis`, so every server shares them.
- **Counts and totals.** Each server caches list counts and totals for 15 seconds and the widgets of dashboards built in the panel for a minute; a widget written in Go is computed on every load, or kept for its `CacheFor`. The user who made a write is given only counts computed after it, on the server that served it; everyone else, and every other server, sees it within that time.
- **Files.** Upload and media fields write to the disk you name with `.Disk(...)`, or the `public` disk. A local disk belongs to one server, and many hosts erase it on deploy: use a disk every server shares, such as an [S3-compatible disk](https://laravel.com/go/docs/filesystem#s3-compatible-disks).

## HTTPS

Serve the app over HTTPS only, with HSTS (`Strict-Transport-Security`) at the proxy or CDN, and mark session cookies `Secure` (`SESSION_SECURE_COOKIE=true`): the panel's sign-in, two-factor and password reset carry credentials.

## Behind a load balancer

Trust your load balancer as the deployment guide shows (`m.Proxies`). The panel's rate limits count per visitor address, and without that every visitor has the load balancer's address, so one person's wrong passwords would lock out everyone; links the panel writes out, such as the MCP plugin's address, would also start with `http://`.

The panel sends its own security headers, including a Content-Security-Policy with a per-request nonce ([Security](../security/)). If your proxy or CDN adds headers, let the panel's `Content-Security-Policy` through unchanged.

## Checklist

- `APP_DEBUG=false`, a production `APP_KEY`, `APP_URL` with `https://`
- `./app migrate --force` in every deploy, then `./app admin:doctor`
- The scheduler running (`schedule:run` every minute), if a form takes files
- `CACHE_STORE` and `SESSION_DRIVER` shared by every server
- Upload and media fields on a shared disk
- HTTPS with HSTS, and `SESSION_SECURE_COOKIE=true`
- Trusted proxies set, and the panel's headers passed through
- `Config.CSP` left strict
- No `DemoAccounts`
