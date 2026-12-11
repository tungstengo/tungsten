# Security

Please report a vulnerability privately, through GitHub's **Report a vulnerability** button on this repository's Security tab, rather than in a public issue. You will get an answer within a few days, and credit in the release notes if you want it.

The admin panel serves uploaded files and renders user-entered rich text, so issues in those areas (XSS, path traversal, access checks in `Can` and `Query`) are especially welcome.

## What the admin panel does by default

The panel aims to be safe without configuration; each item below is covered by tests in `admin/`.

| Threat | Default |
| --- | --- |
| Anyone opening `/admin` | Closed until the app sets `CanAccess`; a valid account without access is signed out again |
| Password guessing | 5 failed sign-ins per email and address per minute; optional two-factor codes (TOTP, `Config.TwoFactor`): 5 wrong codes a minute and 30 a day at sign-in, 5 a minute when turning it on, each code step and recovery code used once, secrets encrypted with the app key, recovery codes stored only as HMACs keyed with the app key and bound to their user |
| Signing in around two-factor | A user with two-factor on shows a code in every session before the panel opens, however the session started (the panel's sign-in, the app's own login, social login, a remember-me cookie) |
| Account takeover through a left-open session | Turning two-factor off, making new recovery codes, and changing the profile's password or email ask for the password, 5 wrong tries a minute |
| Password reset abuse | Same answer whether or not the email has an account, 5 requests per address per minute, 10 wrong links per address per minute, signed single-use links valid for an hour, every session ended after a reset |
| Cross-site scripting | Rich text cleaned on the server on the way out (detail page and edit form alike), Markdown escaped before formatting with links kept to http(s), mailto and same-site paths, and a Content-Security-Policy with a per-request nonce, no `unsafe-inline` or `unsafe-eval`, no frames, and the app's https scripts allowed by exact address |
| Clickjacking, MIME sniffing, leaking URLs | `frame-ancestors 'self'`, `X-Frame-Options: SAMEORIGIN`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin` |
| Records left in caches | `Cache-Control: no-store` on every API answer and on the panel page, which carries the first rows of a list |
| Cross-site requests | CSRF token on every write |
| Reaching records one may not | `Can` and `Query` on every read and write, and `Can` on an update sees the record both before and after the change; the role matrix (`Config.Roles`) checked first, so both must allow, and it refuses anything it has no row for; a user without a role may do nothing; with a matrix, settings and pages without `Can` are the super role's; the edit form's values need update permission; the import template needs import permission |
| What the activity log tells | Only entries about records the reader may open (their `Query` and `Can`), only their tenant's under Tenancy, hidden fields left out |
| Tenants | Every model with the tenant column narrowed to the current tenant on every read, count, export, search and picker; new records get the tenant and keep it. Shared dashboards and tag pools are per tenant |
| Dashboards and tag suggestions | Every widget runs the resource's own query, scope and tenant with the viewer's rights; columns come only from the table the viewer sees and are quoted. Tag suggestions come only from rows the user may see |
| Writing columns the form does not show | Only form fields are written; only declared filters filter and only sortable columns sort |
| Malicious uploads | Type detected from the file's bytes and checked against a list of allowed kinds (pictures, PDF, text, office documents, audio, video, archives): HTML, SVG, XML feeds, scripts and unknown binaries are refused; random stored names. A Media file is attached only by the user who uploaded it, for that field, and only once (its name carries an HMAC keyed with the app key); uploads are capped at 10 MB by default; pictures are decoded within a fixed memory budget, two at a time |
| CSV formula injection | Exported cells that start with `=`, `+`, `-` or `@` are escaped |
| The app's own scripts | `Config.Scripts` accepts only same-origin paths and https URLs, each loaded with the page's nonce |

## How this is checked

Each row above has tests in `admin/`. Before the first release the panel had an independent security review (a separate reviewer reading the code without its authors' notes, as a signed-in low-privilege user, a tenant, an anonymous visitor and a malicious upload would); its findings, from a two-factor gap through activity-log scoping to the upload list, are fixed and each has a test. CI also runs `govulncheck`, the race detector, a fuzz test of the list parameters (sort, search, filters, pages) and browser tests (`admin/ui/e2e`) that fail on any CSP violation.
