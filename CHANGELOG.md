# Changelog

Tungsten follows [semantic versioning](https://semver.org). Until 1.0 a minor release (0.x) may change the public API; every such change is listed here under **Changed** with what to write instead. Database migrations are forward-only and never renamed, so upgrading never loses data: run `migrate` after updating.

## Unreleased

First public release of the admin panel (`github.com/tungstengo/tungsten/admin`). parity, which used to live here, has [its own repository](https://github.com/tungstengo/parity).

### Admin panel

- Resources described in Go (`admin.Base[T]`): list with search, sorting, filters, tabs with counts, totals, saved views, column toggles; forms with sections, tabs, steps, repeaters, key-value pairs, rich text, uploads and galleries; detail pages with related records; bulk, row and header actions with forms; trash; CSV import and streamed CSV export; activity log; dashboard widgets.
- Own pages (`page.New`), notifications, settings, profile page, password reset, two-factor sign-in, a role matrix (`Config.Roles`), tenants (`Config.Tenancy`), plugins (`Config.Plugins`) and the `admin.RecordChanged` event.
- Every optional resource method is checked at startup, as are actions without a handler and resource slugs.
- Large tables: the list reads only its page (ids from an index, then those rows); counts, totals and widgets are cached for 15 seconds and dropped after a write. Measured on 1,000,000 rows (`bench/README.md`).
- Money (integer cents, formatted by currency), Time and CheckboxList fields; the activity log shows them readably and no longer reports JSON values that only differ in key order as changes.
- Editable table cells (`column.X(...).Editable()`), saved through the form field with its rules and permissions.
- Excel export next to CSV: a streamed workbook with numbers, amounts and dates as real values and the header frozen; 100,000 rows in 9 s with the server at 48 MB.
- Plugins reach the app's own Laravel for Go registrar with `Registry.App()`, for event listeners, scheduled tasks, commands and jobs.
- The first official plugin, the queue monitor (`plugins/queue`): the default queue's counts, failed jobs with Retry, jobs per hour, the scheduler's heartbeat and each scheduled task's runs.
- A bar chart with more columns than room for their labels shows every few, as a line chart does.
- Uploads no save used are deleted after 24 hours: the panel notes each upload in `admin_uploads` (run `migrate`), marks it when a save puts it in a record, and an hourly scheduled task (`admin:prune-uploads` by hand) deletes the rest, after looking for the path in every File field and the media table. Files uploaded before this are never touched. One user may upload 500 MB a day (`UploadQuotaMB`, `ADMIN_UPLOAD_QUOTA_MB`).
- Exports and imports (10 a minute each) and dashboards, widgets and pages (60 a minute) are rate-limited per user and address, so one source cannot keep the database busy; people sharing an account do not use up each other's.
- The panel checks the CSRF token on every write itself, so an app that takes `ValidateCSRFToken` out of its web group no longer takes it from the panel. Failed sign-ins are now limited per address (20 a minute) and per account (30 an hour) as well as per email and address (5 a minute).
- A write that breaks a unique index (a second user with the same email, say) answers as the form's error on that field instead of the database's message. The installer's Users resource checks that the email is unique and asks for a password of at least 8 characters on create, and its next steps, like the docs, say how to get a first user.
- On a record page, a click on a picture (a Media column or a gallery) opens it large over the page instead of in a new tab: the arrow keys step through the others, Escape closes it, and the original is one link away. Other files still open in the browser.
- Second security review: `admin.CanView` also asks the resource's own `Can`; the profile page refuses `id`, the timestamps, `deleted_at` and uploads at startup, and an action's form refuses uploads; the notification bell drops a stored link that is not a same-site path or http(s); lists and the dashboard clean rich text columns, and the dashboard's latest records show a Translatable value in the user's language instead of its JSON. `SECURITY.md` says that `CountStat` and `PerDay` read the whole table and that a page's widgets follow the page's `Can`.
- Security review fixes: a translatable rich text is cleaned per language on the way to the editor and the record page; a File field takes only the record's own files and uploads its user made for it, as Media does (upload names are signed); uploads are limited to 60 a user a minute; with roles on, a dashboard widget without `VisibleTo` is the super role's (`admin.CanView` ties one to a resource); plugin endpoints send `Cache-Control: no-store`; `admin.Notify` takes only same-site paths and http(s) links; a form that would write `id`, timestamps or `deleted_at` stops the app at startup. `SECURITY.md` now says that row visibility belongs in `Query`, and what the panel relies on the app for.
- Built for Laravel for Go v0.3: `admin.TwoFactor` and `admin.PasswordReset` take a user type that implements `auth.Authenticatable`, as a new app's `User` does; an expired session's 403 (`X-CSRF-Error`) tells the user to reload instead of reporting a missing right.
- `examples/gallery`: a car dealership whose public site (a listing with filters, a page per car, a question form) and back office are one binary on the same tables; a question sent from the site lands under the staff's bell.
- `admin.MediaOfMany` reads the files of a page of records in one query, for an app's own list pages.
- The dashboard's latest records lead with a Media column's first picture, as with an Image column, instead of showing the media as the title.
- A Linux benchmark against Filament on PHP-FPM and on Octane, in the browser and under load, that anyone can run from the Actions tab (`bench/README.md`).
- `examples/shop`: an online shop's back office (orders, products, customers, coupons, a sales dashboard and report) built only from the panel and Go, with no Node; its rules (only paid orders ship, managers refund and the stock comes back, clerks never see prices) are tested.
- Widgets take `.Currency("EUR")`; tabs take `WhereLt`, `WhereLe`, `WhereGe`; one `Option` type serves fields and filters; a BelongsTo without `Display` shows the related row's name, title, label, number, code or email; each resource's table, form, filters, actions and tabs are built once at startup, so a mistake in them stops the app with the resource's name instead of failing a page; 60 more menu icons.
- User dashboards: `Config.Dashboards` lets each user build dashboards (numbers, line and bar charts, tables) from the resources they may see and share them; every widget runs the resource's own query with the viewer's rights.
- Translations: `Config.Locales` and `field.X(...).Translatable()` keep one value per language as JSON, with a language switcher on the form and each user's language in lists; existing plain values count as the default language; `admin.Translation` for app code.
- Shared tags: `field.Tags(...).Shared()` keeps tags in the panel's tables with suggestions while typing, `filter.Tags` finds records by tag, one pool per tenant; `admin.TagsOf` for app code.
- Media library: `field.Media` and `column.Media` attach files to any record in collections kept by the panel, with alt text, order and thumbnails made without extra packages; saves attach only files the session uploaded; `admin.MediaOf` and `admin.AddMedia` for app code.
- Themes: an Appearance page where each user picks a theme, light or dark mode and density, applied at once with no build. Built in: Classic, Slate, Contrast. Apps add themes with `Config.Themes`, plugins with `Registry.Themes`; `Config.Theme` and `Config.Density` set the start. Badges take meaningful colours with `Tones`. Text on accent and danger fills now reads in dark mode too.
- English and Turkish interface; light, dark and system themes.
- Fixed on PostgreSQL: shared tag suggestions failed with a bindings error; a relation filter with a value that is not an id answered 500 and now matches nothing; a search with a NUL byte or invalid UTF-8 answered 500 and now searches for the rest of the text.
- The test suite runs on PostgreSQL and MySQL as well as SQLite (`ADMIN_TEST_DATABASE_URL`), as CI does.

### Changed before the first release

These names changed while the API was reviewed; code written against an earlier checkout needs them:

| Before | Now |
| --- | --- |
| `column.Relation(name, resource)` | `column.BelongsTo(name, resource)` |
| `column.X(...).Hidden()` | `.HiddenByDefault()` |
| `action.Handle(func(r, ids) (string, error))`, `HandleForm(func(r, ids, values) (string, error))` | `Handle(func(r *web.Request, in action.Input) (action.Result, error))`; ids in `in.IDs`, values in `in.Values`, `action.Message(...)` for the result |
| `page.Table(...).Columns(...)`, `page.Form(...).Fields(...)` | `.With(...)` for both |
| `page.Form(...).Confirm(question)` | `.Confirm()` or `.Confirm(question)` |
| `field.KeyValue(...).Max(n)` for the number of pairs | `.MaxItems(n)` |
| Restore and force delete asked `Can` for `OpDelete`, export for `OpView`, import for `OpCreate` | `OpRestore`, `OpForceDelete`, `OpExport`, `OpImport` |
