# Security

The panel aims to be safe without configuration: each protection below is on by default and covered by tests. What you write, `CanAccess`, `Query` and `Can`, decides who may do what; the panel makes sure nothing gets around it.

## Defaults

| Threat | What the panel does |
| --- | --- |
| Anyone opening `/admin` | Closed until `CanAccess` allows; without it every request is denied |
| Password guessing | Failed sign-ins limited per email and address (5 a minute), per address (20 a minute) and per account (30 an hour, which anyone can fill to keep its owner out for up to an hour); optional two-factor codes, limited too |
| Signing in around two-factor | A user with two-factor on gives a code in every session before the panel opens, however the session started: the panel's sign-in, your app's own login, a remember-me cookie |
| A session left open | Turning two-factor off, new recovery codes, and changing the profile's email or password ask for the password |
| Password reset abuse | The same answer whether or not an account exists, rate limits on requests and on wrong links, signed single-use links valid for an hour, every session ended after a reset |
| Cross-site scripting | Rich text cleaned on the server on the way out, each language of a translatable field too, Markdown escaped, and a Content-Security-Policy with a per-request nonce: no `unsafe-inline`, no `unsafe-eval`, no frames |
| Clickjacking, sniffing | `frame-ancestors 'self'`, `X-Frame-Options`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin` |
| Records in caches | `Cache-Control: no-store` on every API answer, plugin endpoints and the panel's page |
| Cross-site requests | A CSRF token on every write, checked by the panel itself, whatever the app's web middleware group holds |
| Reaching records one may not | `Query` narrows every read (lists, counts, exports, search, pickers, dashboards); `Can` decides every operation and sees the record when one is named; on an update it sees it before and after the change |
| Writing hidden columns | Only form fields are written; a form that would write `id`, timestamps or `deleted_at` stops the app at startup; only declared filters filter, only sortable columns sort |
| Malicious uploads | Type read from the bytes against a list of allowed kinds; HTML, SVG, XML, scripts and unknown binaries refused; names signed to their user and field, so a save takes only the record's own files and its user's uploads; 60 uploads a user a minute and 500 MB a day; uploads no save used are deleted after a day ([Production](../production/#the-scheduler)) |
| Keeping the server busy | Exports and imports (10 a minute each), dashboards and pages (60 a minute) and uploads (60 a minute) are limited per user and address |
| Spreadsheet formulas | Exported CSV cells starting with `=`, `+`, `-` or `@` are escaped |
| Links in notifications | Only a path on the site or an http(s) address |

## Two-factor sign-in

```go
c.TwoFactor = admin.TwoFactor[models.User]()
```

Users turn it on from their Security page with any authenticator app and get recovery codes. Secrets are stored encrypted with your app's key; recovery codes only as HMACs keyed with it and bound to their user, so a leaked table cannot be searched offline. Wrong codes are limited to 5 a minute and 30 a day at sign-in, and 5 a minute while turning it on; each code and recovery code works once.

## Password reset

```go
c.PasswordReset = admin.PasswordReset[models.User]()
```

Adds "Forgot password?" to the sign-in page. The user model needs a `MailAddress()` method besides `auth.Authenticatable` (which a Laravel for Go v0.3 app's `User` has), and your app's mailer sends the link.

## Writing safe rules

- **Put row visibility in `Query`, not `Can`.** `Query` narrows every list, count, export and search; `Can` decides what a user may do with a record they reach. A `Can` that refuses to view one record does not take it out of a list.
- **Write `Can` as an allow list** that ends in a refusal, so an operation added later is denied until you decide.
- **Use `VisibleTo`** for a column or field some users may not see, rather than leaving it out of one screen: it covers the list, the record, the form, exports, search, filters and the activity log at once.
- **Narrow your own code.** Widgets, pages and action handlers run your queries: check the user and, under tenancy, the tenant. With roles on, a dashboard widget is the super role's until `VisibleTo` says otherwise; `admin.CanView("orders")` shows it to those who may view orders (the role matrix and the resource's `Can`). The ready-made `CountStat` and `PerDay` count the whole table, trashed rows and rows `Query` hides included; a page's widgets follow the page's `Can`.
- **Keep the profile to the user's own details.** Every Profile field is the user's to change: never a role or a flag that grants rights.
- **Mind the app's side.** HTTPS, secure session cookies, trusted proxies and a shared cache store are the app's settings: [Production](../production/) lists them.
- **Keep `Scripts` your own.** Scripts in `Config.Scripts` run with the signed-in user's rights.

## Reporting a vulnerability

Please report it privately, through **Report a vulnerability** on the repository's [Security tab]({{repo}}/security), not in a public issue. The repository's `SECURITY.md` lists how each default is tested.
