# Security

Please report a vulnerability privately, through GitHub's **Report a vulnerability** button on this repository's Security tab, rather than in a public issue. You will get an answer within a few days, and credit in the release notes if you want it.

The admin panel serves uploaded files and renders user-entered rich text, so issues in those areas (XSS, path traversal, access checks in `Can` and `Query`) are especially welcome.

## What the admin panel does by default

The panel aims to be safe without configuration; each item below is covered by tests in `admin/`.

| Threat | Default |
| --- | --- |
| Anyone opening `/admin` | Closed until the app sets `CanAccess`; a valid account without access is signed out again |
| Password guessing | Failed sign-ins limited three ways: 5 a minute per email and address, 20 a minute per address whatever the email, 30 an hour per account whatever the address (anyone can fill the last to keep its owner out for up to an hour, so a demo account, whose password is public, has none; two-factor is the stronger answer); optional two-factor codes (TOTP, `Config.TwoFactor`): 5 wrong codes a minute and 30 a day at sign-in, 5 a minute when turning it on, each code step and recovery code used once, secrets encrypted with the app key, recovery codes stored only as HMACs keyed with the app key and bound to their user |
| Signing in around two-factor | A user with two-factor on shows a code in every session before the panel opens, however the session started (the panel's sign-in, the app's own login, social login, a remember-me cookie) |
| Account takeover through a left-open session | Turning two-factor off, making new recovery codes, and changing the profile's password or email ask for the password, 5 wrong tries a minute |
| Password reset abuse | Same answer whether or not the email has an account, 5 requests per address per minute, 10 wrong links per address per minute, signed single-use links valid for an hour, every session ended after a reset |
| Cross-site scripting | Rich text cleaned on the server on the way out (detail page and edit form alike, each language of a translatable field), Markdown escaped before formatting with links kept to http(s), mailto and same-site paths, and a Content-Security-Policy with a per-request nonce, no `unsafe-inline` or `unsafe-eval`, no frames, and the app's https scripts allowed by exact address |
| Clickjacking, MIME sniffing, leaking URLs | `frame-ancestors 'self'`, `X-Frame-Options: SAMEORIGIN`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin` |
| Records left in caches | `Cache-Control: no-store` on every API answer, every plugin endpoint and the panel page, which carries the first rows of a list |
| Cross-site requests | CSRF token on every write, checked by the panel itself with Laravel for Go's `ValidateCSRFToken`, so an app that takes it out of its web group does not take it from the panel; an expired token tells the user to reload |
| Reaching records one may not | `Query` decides which rows a user sees, on every read: lists, counts, totals, exports, search, pickers, tag suggestions, dashboards. `Can` decides each operation, sees the record whenever one is named (opening, editing, deleting, an action) and, on an update, sees it both before and after the change. Keep row visibility in `Query`: a `Can` that refuses to view one record does not take it out of a list. The role matrix (`Config.Roles`) is checked first, so both must allow; it refuses anything it has no row for; a user without a role may do nothing; with a matrix, settings, pages without `Can` and dashboard widgets without `VisibleTo` are the super role's (`admin.CanView` shows a widget to those the matrix and the resource's `Can` let view it); the profile page and actions may not write the columns the panel keeps or take uploads; the edit form's values need update permission; the import template needs import permission |
| What the activity log tells | Only entries about records the reader may open (their `Query` and `Can`), only their tenant's under Tenancy, hidden fields left out |
| Tenants | Every model with the tenant column narrowed to the current tenant on every read, count, export, search and picker; new records get the tenant and keep it. Shared dashboards and tag pools are per tenant |
| Dashboards and tag suggestions | Every widget of a user's dashboard (`Config.Dashboards`) runs the resource's own query, scope and tenant with the viewer's rights; the ready-made `widget.CountStat` and `widget.PerDay` read a table directly, inside the tenant only (trashed rows and rows `Query` hides included), so give them a `VisibleTo` for people who may see the whole table. A page's widgets follow the page's `Can`; columns come only from the table the viewer sees and are quoted. Tag suggestions come only from rows the user may see |
| Writing columns the form does not show | Only form fields are written; a form that would write `id`, `created_at`, `updated_at` or `deleted_at` stops the app at startup; only declared filters filter and only sortable columns sort |
| Malicious uploads | Type detected from the file's bytes and checked against a list of allowed kinds (pictures, PDF, text, office documents, audio, video, archives): HTML, SVG, XML feeds, scripts and unknown binaries are refused; stored names carry an HMAC keyed with the app key over the user, the resource and the field. A save puts in a File or Media field only the record's own files and uploads that same user made for that field (a Media upload once), never another path on the disk. 60 uploads per user a minute and 500 MB a day (`UploadQuotaMB`); uploads no save used are deleted after 24 hours by the hourly `admin-prune-uploads` task, which first looks for the path in every File field and the media table; 5 MB a file by default for File fields and 10 MB for Media, 64 MB at most; pictures are decoded within a fixed memory budget, two at a time |
| Keeping the server busy | Per user and address: 10 exports and 10 imports a minute (an export holds at most 1,000,000 rows, an import 5,000), 60 dashboard, widget or page loads a minute, 60 uploads a minute per user; past the limit a 429 with `Retry-After` |
| CSV formula injection | Exported cells that start with `=`, `+`, `-` or `@` are escaped |
| The app's own scripts | `Config.Scripts` accepts only same-origin paths and https URLs, each loaded with the page's nonce |
| Links in notifications | `admin.Notify` takes only a path on the site or an http(s) address, so a link built from user input never runs as `javascript:` |

## What the panel relies on the app for

Some protections live in the app's configuration, not in the panel's code. [Production](https://tungstengo.com/docs/production/) covers each:

- **HTTPS** in front of the app, with HSTS, and session cookies marked `Secure` (`SESSION_SECURE_COOKIE`).
- **Trusted proxies** behind a load balancer: without them every visitor has the balancer's address, so the per-address sign-in limit (20 failures a minute) is shared by everyone at once.
- **A shared cache store** (`CACHE_STORE=database` or `redis`) when the app runs on more than one server, so the rate limits count across servers.
- **`Config.CSP` left strict.** The default policy is what stops markup that slipped past escaping from running; loosening it (`unsafe-inline`) gives that back.
- **A Go release with the standard library's fixes.** The panel is a library: your build uses your Go. Build with the newest patch of your Go version (1.27.5 or later at the time of writing); `govulncheck ./...` in your app says what applies.

## How this is checked

Each row above has tests in `admin/`. Before the first release the panel had an independent security review (a separate reviewer reading the code without its authors' notes, as a signed-in low-privilege user, a tenant, an anonymous visitor and a malicious upload would); its findings, from a two-factor gap through activity-log scoping to the upload list, are fixed and each has a test. CI also runs `govulncheck`, the race detector, a fuzz test of the list parameters (sort, search, filters, pages) and browser tests (`admin/ui/e2e`) that fail on any CSP violation.
