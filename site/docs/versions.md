# Versions and limits

What a release promises, what it does not yet, and the limits worth knowing before you build on the panel.

## Versions

Each part of the repository is a Go module with tags of its own: the panel is `github.com/tungstengo/tungsten/admin` (tags `admin/v…`), each official plugin is `github.com/tungstengo/tungsten/plugins/<name>` (tags `plugins/<name>/v…`).

- **Semantic versioning.** Until 0.1 the releases are alphas (`v0.1.0-alpha.N`), then release candidates (`v0.1.0-rc.N`). An alpha may change the public API. From the first candidate on only faults are fixed, and a public name changes only if the stable Laravel for Go leaves no other way. Every such change is in the [changelog](https://github.com/tungstengo/tungsten/blob/main/CHANGELOG.md) under **Changed**, with what to write instead. CI holds the panel and each official plugin to this: on every change it compares their public API with their last release, and a breaking change that the changelog does not name fails. From 0.1 on, a patch release (0.1.x) never breaks your code; before 1.0 a minor release (0.2) may, and lists how.
- **Migrations are forward-only.** A released migration is never renamed or edited, so an upgrade only adds tables or columns: run `migrate` after updating ([Upgrading](../upgrading/)).
- **Plugins.** The `Plugin` interface is two methods and stays so; what a plugin may do grows as new `Registry` methods, which never break a plugin already written. A plugin's `go.mod` names the panel release it needs ([plugin compatibility](../plugins/#compatibility)). The official plugins follow that rule, so the panel releases in their `go.mod` files differ on purpose: each names the oldest it works with, the table below. CI builds each plugin on that release and on the current panel. The examples, other than the plugin starter, and the demo app in the repository build against the panel beside them (a `replace`), so the release their `go.mod` names says nothing.
- **Releases.** An alpha comes out when fixes or features land, on many days more than one; a release candidate, when a fault is fixed. Each has notes on GitHub and its own part in the changelog.

## Compatibility

| Panel | Laravel for Go | Go | Databases | Status |
| --- | --- | --- | --- | --- |
| `admin/v0.1.0-alpha.60` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Current |
| `admin/v0.1.0-alpha.59` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, where an action's form that fails keeps what was typed |
| `admin/v0.1.0-alpha.58` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, where what is typed while a record is saved is not lost |
| `admin/v0.1.0-alpha.57` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, where an old Roles page gives no right back |
| `admin/v0.1.0-alpha.56` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, where a list's actions run only on rows it shows |
| `admin/v0.1.0-alpha.55` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which lists records with a text id on MySQL |
| `admin/v0.1.0-alpha.54` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, where nobody can pass for someone else in the activity log |
| `admin/v0.1.0-alpha.53` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.52` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.51` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.50` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.49` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.48` | v0.7.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.47` | v0.6.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: the last for v0.6.0, without the security fixes since |
| `admin/v0.1.0-alpha.46` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: the last for v0.5.0. On v0.6.0 upgrade to the current release, which closes a security hole |
| `admin/v0.1.0-alpha.45` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.44` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.43` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.42` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.41` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.40` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.39` | v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.38` | v0.4.0, v0.5.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: the last for v0.4.0, without the security fixes since |
| `admin/v0.1.0-alpha.37` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.36` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.35` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.34` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.33` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.32` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.31` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.30` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.29` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.28` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.27` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.26` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.25` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.24` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.23` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.22` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.21` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.20` | v0.4.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `admin/v0.1.0-alpha.19` | v0.3.0 | 1.27 | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | Superseded: the last for v0.3.0, without the security fixes since |
| `admin/v0.1.0-alpha.1` to `alpha.18` | v0.3.0 | 1.27 | SQLite, PostgreSQL 17, MySQL 8.4 | Superseded: upgrade to the current release, which closes security holes |
| `main` | v0.7.0, and the newest each night | 1.27, and the newest stable each night | SQLite, PostgreSQL 17 and 18, MySQL 8.4 | In development |

| Official plugin | Release | Needs the panel at least | Laravel for Go at least |
| --- | --- | --- | --- |
| Queue monitor | `plugins/queue/v0.1.0-alpha.8` | `alpha.45` | v0.7.0 |
| System health | `plugins/health/v0.1.0-alpha.5` | `alpha.44` | v0.6.0 |
| Log viewer | `plugins/logs/v0.1.0-alpha.6` | `alpha.45` | v0.7.0 |
| Backups | `plugins/backup/v0.1.0-alpha.12` | `alpha.44` | v0.7.0 |
| Impersonation | `plugins/impersonate/v0.1.0-alpha.9` | `alpha.44` | v0.7.0 |
| Calendar | `plugins/calendar/v0.1.0-alpha.11` | `alpha.44` | v0.7.0 |
| AI assistants | `plugins/mcp/v0.1.0-alpha.7` | `alpha.44` | v0.7.0 |

Updating a plugin moves your app to at least that Laravel for Go, so update the panel with it.

Only the current release gets fixes until 0.1; from 0.1 on, the newest patch of the newest minor does. A newer Laravel for Go is supported once a panel release names it here: until then, keep the version above, as the panel's own `go.mod` does.

## Laravel for Go

The panel is built on [Laravel for Go](https://laravel.com/go), which is itself in beta. Each panel release names the Laravel for Go version it is tested with (today v0.7.0) and is tested against it on SQLite, PostgreSQL and MySQL. When Laravel for Go changes an API, a panel release follows; the parts of the panel most likely to feel such a change (model and table mapping, SQL for each database) sit in one internal package, so the fix is made once.

Every night, CI also runs the Go tests against the newest published Laravel for Go, betas included, and the newest stable Go: every module on SQLite, the panel and the demo app on PostgreSQL and MySQL too. A failure opens an issue in the repository, so a Laravel for Go release that breaks the panel is known the day it ships, before anyone upgrades. `scripts/compat.sh v0.7.0` does the same move on your machine. Contract tests hold the places where the panel relies on the framework beyond its documented API, such as how a model's fields map to columns, to the framework's own answer on each database.

## The road to 0.1

0.1 is planned for early January 2027, with the stable release of Laravel for Go. It comes when:

- the public API has had no breaking change for two alphas in a row,
- no security issue is open,
- every feature has its page in these docs and an [upgrade note](../upgrading/) for each change since the first alpha,
- the official plugins build against it.

## Browsers

The panel runs in Chrome and Edge 123, Safari 17.5 and Firefox 128 or later, all out since the middle of 2024. Its colours use `light-dark()`, which older ones do not know: there the page has no colours of its own.

## Known limits

- **Two ready-made widgets read the whole table.** `widget.TableCount` and `widget.TableCountPerDay` count rows inside the current tenant, but not through a resource's `Query`. Use `widget.Count` and `widget.CountPerDay`, which count what the user's list shows, or give the table ones `VisibleTo` ([Dashboard](../dashboard/)).
- **Row visibility belongs in `Query`.** A `Can` that refuses to view one record does not take it out of a list; `Query` does ([Security](../security/)).
- **Searching translated text on PostgreSQL needs version 16 or later.** The search asks PostgreSQL whether a value is JSON with a function that version 16 added ([Translations](../tags-and-translations/)).
- **Plugins run inside your app.** A plugin has the app's own rights, as a Go package does. Install the ones you trust.
- **An account's sign-in limit can be filled by anyone.** Thirty wrong passwords an hour for one account, from any address, hold its sign-in for up to an hour. Browsers that signed in as the account before may still try, so its owner gets in from their usual browser, but not from a new one in that hour. Two-factor sign-in is the stronger answer ([Security](../security/)).
- **One maintainer so far.** The project is young; issues, discussions and pull requests are welcome ([CONTRIBUTING.md](https://github.com/tungstengo/tungsten/blob/main/CONTRIBUTING.md)).
- **The history starts on 11 December 2026.** Earlier work was folded into the first commit when the history was cleaned of files that did not belong in it.
