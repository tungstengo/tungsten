# Upgrading

How to move an app to a newer panel, and what an app made with an alpha has to look at on the way to 0.1.

0.1 is [planned for early January 2027](versions.md#the-road-to-0-1). This page holds everything up to the current release, so an app that has done it all has nothing left but what the releases until then add here.

## Every upgrade

First note the panel's release in your `go.mod`, and read the parts [below](#from-an-alpha-to-0-1) for the releases after it: some things have to be looked at before you update. Then commit your work, take a [backup](backups.md) of the database and run, in your app's root:

```sh
go get github.com/tungstengo/tungsten/admin@latest
go mod tidy
go run . migrate
go run . admin:doctor
```

`migrate` adds the tables and columns a release brought; a migration of the panel never drops or rewrites what you have. `admin:doctor` then compares the panel with your database and names what is missing, with what to do.

Official plugins have releases of their own. Update the ones you use the same way, such as `go get github.com/tungstengo/tungsten/plugins/queue@latest`; [Versions](versions.md#compatibility) lists the current ones.

If AI agents work on your app, refresh the panel's skill too, so that they know what is new: `laravel admin:skills --force`.

Start the app and open the panel. A name the panel cannot place, such as a column the model lacks, stops the app, and `migrate` with it, with a message that says which one and how to fix it.

## From an alpha to 0.1

Up to alpha.35 no release removed or changed one of the panel's public names. Before 0.1 freezes them, alpha.36 renames a few, so that each says what it does, and alpha.50 takes away the last four that only the panel itself used. The plugins do the same with theirs in the releases of 31 December 2026. The compiler finds every one. What else changed is below: read the parts for the releases after the one your app was on.

### Your app's own access rule

*Coming from alpha.41 or before. Do this first.*

The installer wrote a `CanAccess` rule into your `panel/panel.go`, and an update of the panel cannot change your file. The old rule compared emails with `strings.EqualFold`, which takes some letters outside ASCII for plain ones, so in an app where anyone may sign up a stranger could make an account that passes for an admin's. If your file has it, replace it:

```go
// Before
return auth.Allow(u != nil && slices.ContainsFunc(emails, func(e string) bool {
    return strings.EqualFold(strings.TrimSpace(e), u.Email)
}))

// After
return auth.Allow(u != nil && slices.Contains(emails, u.Email))
```

`ADMIN_EMAILS` must now hold each address exactly as its account has it, capital and small letters included; `strings` goes from the imports if nothing else there uses it. If your `commands/admin_user.go` has `strings.EqualFold(e, email)`, write `e == email` there. Then look through your users for an address you do not know that looks like an admin's.

### Names that changed

*Coming from alpha.35 or before; the row of `Tab.Spec()`, from alpha.49 or before; the last row, if you have the queue monitor, the log viewer or the AI assistants plugin.*

| Was | Now |
| --- | --- |
| `Config.Locales` | `Config.ContentLocales`: the content languages, next to `Config.Locale`, the panel's own language |
| `widget.CountStat`, `widget.PerDay` | `widget.TableCount`, `widget.TableCountPerDay`: they read a whole table; `widget.Count` and `CountPerDay` read what a resource's list shows |
| `admin.DashboardWidget.Title` | `Label`, as everywhere else; saved dashboards keep working |
| `column.BadgeTones` | `column.BadgeTones()`, a function |
| `column.Sum`, `column.Avg` (constants) | gone; the `.Sum()` and `.Avg()` methods stay |
| `admin.RowsQuery.Order` | `Sort`, as `Meta.DefaultSort`; `Order` still works, and goes with 0.2 |
| `widget.Spec`, `Widget.Spec()` | gone: the panel's own reading of a widget; `Widget.Data(r)` stays |
| `page.Spec`, `page.BlockSpec`, `Page.Spec()`, `Content()`, `Guarded()`, `Allowed()`, `Block.Spec()`, `WidgetList()`, `ColumnList()`, `FieldList()`, `Handler()`, `Text()`, `Rows()` | gone: the panel's own reading of a page; building one is unchanged |
| `filter.Spec`, `Filter.Spec()` | gone: the panel's own reading of a filter |
| `column.Spec`, `Column.Spec()`, `column.Pivot`, `column.Humanize`, `column.MinorDigits` | gone: the panel's own reading of a column and its helpers |
| `field.Spec`, `field.Rules`, `field.Condition`, `Field.Spec()`, `IsInput()`, `Children()`, `Pattern()`, `WithoutUnique()` | gone: the panel's own reading of a field; building one is unchanged |
| `action.Spec`, `Action.Spec()`, `Conditions()`, `Holds()`, `Fields()`, `Handler()` | gone: the panel's own reading of an action; `action.Handler`, `Input`, `Result`, `Values` and `Invalid` stay |
| `admin.Roles.Of` returning a `string` | returning a `[]string`, the user's roles: write `[]string{user.Role}` for one |
| `Tab.Spec()`, `admin.TabSpec`, `Relation.Spec()`, `admin.RelationSpec` | gone: the panel's own reading of a tab and a relation; building one is unchanged |
| `queuepanel.FailedJob`, `FailedJobs`, `TaskRun`, `TaskRuns` and `Keep`, `logs.Entry` and `Entries`, `mcp.Key` | gone: what these plugins alone use; setting one up is unchanged. Code of yours that read a plugin's table with one of them needs a struct of its own |

### Your app moves to Laravel for Go v0.7.0

*Coming from alpha.47 or before.*

The panel needs Laravel for Go v0.7.0 since alpha.48, so updating the panel updates your app as well. The panel itself asks nothing of you; four things in your own code to look at:

- Two `numeric.Decimal` amounts are compared with `a.Equal(b)`: `==` between them, or an amount as a map key, no longer compiles. Two values of type `any` that hold amounts still compile, and that comparison now panics.
- A chain's `Catch` takes a job that has a `Catch` method. Without one, `Dispatch` returns an error and nothing is queued.
- If `ASSET_URL` is set, your own pages now load their built files from it: upload `public/build` there first, or remove the variable. The panel's files come from the app as before.
- A command that asks something and runs from a schedule or a deploy now fails if its default answer would not pass its own check. Run it once with `--no-interaction`.

Laravel's [upgrade guide](https://github.com/laravel/go-framework/blob/v0.7.0/docs/upgrade.md#v0-7-0) lists every change.

### Your app moves to Laravel for Go v0.6.0

*Coming from alpha.46 or before.*

The panel needs Laravel for Go v0.6.0 since alpha.47, so updating the panel updates your app as well.

Everyone is signed out once, "Remember me" included, and signs in again as usual: Laravel ties a session to the user's two-factor sign-in since then, and does not know the older ones. Pick a quiet hour: a form that is open then stays on the screen but is not saved, and the panel asks its user to copy what they typed and to reload the page.

Four things to look at in your code:

- If `bootstrap/app.go` names your load balancer, `m.Proxies` is now `m.TrustedProxies`; the compiler finds it.
- A few models without a `TableName` method now read another table, such as `feedback` instead of `feedbacks` for `Feedback`. The compiler does not see that: compare the names of your models with the list in Laravel's guide, and run `go run . admin:doctor`, which names a table that is not there.
- A command, job or workflow with an optional method of the wrong signature, such as `Aliases` or `JobOptions`, was started without it; now the app does not start and names the method.
- `auth.Attempt` now allows five sign-ins a minute by itself. If your own sign-in form counts them too, that code can go.

Laravel's [upgrade guide](https://github.com/laravel/go-framework/blob/v0.6.0/docs/upgrade.md#v0-6-0) lists every change.

This version also brings [two-factor sign-in](https://laravel.com/go/docs/two-factor-authentication) of Laravel's own. The panel asks for its code; [Security](security.md#two-factor-sign-in) says which of the two to use.

### Your app moves to Laravel for Go v0.5.0

*Coming from alpha.38 or before.*

The panel needs Laravel for Go v0.5.0 since alpha.39, so updating the panel updates your app as well. An app that writes its own mailables or notifications has one thing to change, and the compiler names each place: both now take a context first.

| Before | After |
| --- | --- |
| `func (m OrderShipped) Build() mail.Message` | `func (m OrderShipped) Build(ctx context.Context) mail.Message` |
| `func (n InvoicePaid) Messages(user *models.User) (notification.Messages, error)` | `func (n InvoicePaid) Messages(ctx context.Context, user *models.User) (notification.Messages, error)` |

If the database connection drops while a query outside a transaction runs, Laravel now runs it once more, writes included. A write the database had already kept then happens twice. The panel adds each new record in a transaction, which is never run again; for writes of your own that must not happen twice, use a transaction or keep a unique index. Laravel's [upgrade guide](https://github.com/laravel/go-framework/blob/v0.5.0/docs/upgrade.md#v0-5-0) lists every change.

### The panel's language follows your app's

Since alpha.39 a panel without `ADMIN_LOCALE` or `Config.Locale` opens in your app's language, `APP_LOCALE`, where it was always English. If yours is one the panel speaks and you want the panel in English, set `ADMIN_LOCALE=en`. What users picked in the user menu is kept.

### Your app moves to Laravel for Go v0.4.0

*Coming from alpha.19 or before.*

The panel needs Laravel for Go v0.4.0 since alpha.20, so updating the panel updates your app as well. It renames some relationship methods, such as `WhereHas` to `HasWhere`, and moves the relationship's name to the end of others. The compiler finds most of them. Search for `model.Attach` and `model.Detach` with string ids yourself: those compile, and fail when they run. Laravel's [upgrade guide](https://github.com/laravel/go-framework/blob/v0.4.0/docs/upgrade.md#v0-4-0) lists every change.

### Mistakes that now stop the app

*Coming from alpha.57 or before; the second column says which rows are for you.*

Each of these used to start and then fail, or do nothing, when someone opened the screen. The app now refuses to start and names the place:

| What | Since | What to do |
| --- | --- | --- |
| A form that writes `id`, `created_at`, `updated_at` or `deleted_at` | alpha.2 | Make the field `ReadOnly`, or take it out |
| A Profile field for an id, a timestamp, `deleted_at`, a File or Media; a File or Media field in an action's form | alpha.3 | Take it out |
| A `BelongsTo`, an action's field, a setting or a relation that names a resource the panel does not have | alpha.11 | Register the resource, or fix the slug |
| A filter on a column the model lacks | alpha.11 | Fix the name, or add the field to the model |
| A table column, detail column or form field the model lacks | alpha.13 | The same |
| A typo in `DefaultSort`, `Search`, a Slug's source, a Repeater's `ItemLabel`, or the column of a `Count` or `CountPerDay` widget | alpha.14 | Fix the name |
| Fields that are `VisibleWhen` each other, in a circle | alpha.22 | Take one of the conditions out; none of them was ever shown |
| A Media, password or shared tags field in `Config.Settings` | alpha.17 | Take it out; keep secrets in `.env` |
| A Media field on a page form | alpha.27 | Take it out; a page form has no record for the files to belong to, so it never saved them |
| `Min` or `Max` on a KeyValue field | alpha.36 | Use `MaxItems(n)` to cap the pairs; `Max` never capped them |
| A resource's method that looks like `Query`, `Can` (a `CanEdit` too), `Form`, `Filters`, `Actions`, `Tabs` or `Relations` under another name, and none under the right one | alpha.45 | Rename it: the panel never called it, so a filter called `Scope` hid nothing. Start the name of a helper of your own with a small letter |
| `.Sortable()` or `.Searchable()` on a column of links, media or shared tags | alpha.45 | Take it out, and give the user a filter instead; sorting by it failed, and `.Searchable()` failed every search of the list |
| An action `InTrash` on a resource without `SoftDeletes` | alpha.45 | Take `InTrash` out, or set `SoftDeletes`; there is no trash to show it in |
| A `HasMany` by a column the related model lacks; a `filter.Tags` of a pool the resource does not use | alpha.45 | Fix the name |
| A `VisibleWhen`, a Slug's source or a `Display` that names nothing in the form of an action, a page, the settings or the profile; `Min` or `Max` on a KeyValue there | alpha.45 | The same as in a resource's form |
| `Unique` on a `Translatable` field | alpha.45 | Take it out, or keep the unique name in a field of its own; it compared all languages together, so it never found two alike |
| A `Logo`, `LogoDark` or `Favicon` at a plain `http://` address | alpha.45 | Use https or a path of your own; the page never loaded one |
| `column.Money` on a decimal model field | alpha.45 | Keep minor units in an integer field, or show it with `column.Number`; 12.50 was shown as 0.13 |
| A `VisibleWhen` that looks at a `BelongsToMany`, `Media`, `KeyValue`, `Repeater`, shared `Tags` or translatable field | alpha.50 | Look at another field; the server never saved the one that waited |
| A `Repeater` in an action's form, the settings or the profile without a `Schema`, or with a field that cannot go in one | alpha.52 | The same as in a resource's form; it was drawn as a line of text and could not be filled in |
| A `Translatable` field in the settings, the profile or the form of an action or a page, without `Config.ContentLocales` | alpha.58 | List the languages, or take `Translatable` out; what was typed there was stored empty |
| A Profile field that is no column of the user's model, a `BelongsToMany` or shared tags there | alpha.58 | Fix the name, or take it out; every save of the profile was a server error |
| A `Translatable` field in a `Repeater` | alpha.60 | Give each language a field of its own; the text was lost, or came back as the JSON it is stored in |
| `OnlyOnEdit` on a field of an action's or a page's form, the settings or a `Repeater`, and `OnlyOnCreate` in the profile | alpha.60 | Take it off; the field was shown, and what was typed there was not saved |

### Links added twice on MySQL

*Coming from alpha.55 or before, with MySQL and a text for an id.*

If a record on either side of a `BelongsToMany` field has a text for an id, such as a UUID, the form showed its links as empty, and a link picked again was added a second time. A pivot table with a primary key or a unique index over both columns holds none. In another one, look for them, here with posts and their tags:

```sql
SELECT post_id, tag_id, COUNT(*) FROM post_tag
GROUP BY post_id, tag_id HAVING COUNT(*) > 1;
```

If it finds some, update the panel and take a backup first. For a pivot table of these two columns only, this then keeps each link once:

```sql
START TRANSACTION;
CREATE TEMPORARY TABLE links_once AS SELECT DISTINCT post_id, tag_id FROM post_tag;
DELETE FROM post_tag;
INSERT INTO post_tag (post_id, tag_id) SELECT post_id, tag_id FROM links_once;
COMMIT;
```

### A note after ADMIN_EMAILS

*Coming from alpha.56 or before.*

`admin:make-user` is a file of your app, `commands/admin_user.go`, so an update of the panel does not change it. It added a new admin's address after a note at the end of the line, where it is part of the note:

```sh
ADMIN_EMAILS=ada@example.com # the owner,bo@example.com
```

Whoever was added so is not let in: move the address before the ` #`. To have the command do it right, keep the note apart in its `addAdminEmail`:

```go
// Before the line with "var emails []string"
note := ""
if at := strings.Index(value, " #"); at >= 0 {
    value, note = value[:at], value[at:]
}

// The line that puts the addresses together
lines[i] = "ADMIN_EMAILS=" + strings.Join(append(emails, email), ",") + note
```

### Things only you can check

These do not stop the app, so look for them yourself:

- **Text in several languages in a `Repeater`** (alpha.59 or before). An item kept the languages of a `Translatable` field as one text, `{"en": "Mug", "tr": "Kupa"}`, and the form showed just that. Once each language has a field of its own, as the app now asks at startup, the old text is in the one that kept the name: type text that starts with `{` again, or split it in code with [`admin.Translation`](tags-and-translations.md#translations).
- **What a listener of `RecordChanged` gets** (alpha.57 or before). A relation's id was a text in `Values`, `"1"`, and a number or a text in `Changes`; in an action's form it was the related record's name. It is the id now, as the model holds it, in all of them, and a number has the model's type on both sides of a change. If a listener of yours compares or converts such a value, such as `v.(string)`, look at it ([Events](events.md)).
- **Settings and profile fields in several languages** (alpha.57 or before). Their box showed the stored JSON, `{"en": "Mug"}`, and what was typed over it was kept as the text of the default language. If you have a `Translatable` field there, open the page: text that starts with `{` has to be typed again.
- **Large imports** (alpha.57 or before). One that took longer than 30 seconds answered with an error. If its rows were in by then and only the activity log and your listeners were still to be told, the records stayed, and part of them was neither logged nor heard. If someone tried such a file again, its records may be there twice.
- **Rights that came back** (alpha.57 or before). A Roles page left open gave back, with its next save, a right that someone had taken away meanwhile. Look at the matrix once.
- **Amounts changed right in a list** (alpha.56 or before). An amount typed into a cell with its thousands set apart was saved right, but the cell then showed another one: 0.01 for `1.000`, nothing for `1,000`. If someone clicked that cell again and then away, what it showed was saved. If your users change amounts in lists, look for ones that are far too small or empty; the [activity log](pages-and-settings.md#activity-log) has who saved a value, and when.
- **Records saved into another tenant** (alpha.56 or before). A user who changed the tenant with an unsaved form open, and chose to stay on it, saved that form into the tenant they had changed to. If your users work in several tenants, a record that one of them misses may be in the other.
- **Amounts in a currency people write without decimals** (alpha.49 or before). In AFN, ALL, COP, HUF, IDR, IRR, KPW, LAK, LBP, MGA, MMK, PKR, SLL, SOS, SYP and YER (and RSD in some browsers), an amount typed in the panel's form as plain digits was stored as whole units, 125000 for 125000 forint. One typed with a thousands mark, `125,000`, went by hundredths, the minor unit these currencies have on paper (ISO 4217), and so did an import, an export, a filter and your own code. All of them now go by hundredths. So look at the list **before you update**: an amount that reads right there is stored as whole units and would read 1,250 afterwards, so multiply it by 100 once, `update products set price = price * 100 where id in (…)`; one that reads a hundred times too large is stored right and reads right after the update, so leave it. In IQD the difference is a thousand, not a hundred.
- **Numbers typed with a thousands mark** (alpha.48 or before). `25.000` typed into a `field.Number` in a Turkish panel, or `25,000` in an English one, was saved as 25 without a warning; so was `25.000` in a whole-number column of an imported file. If your users write such numbers, look for ones a thousand times too small; the [activity log](pages-and-settings.md#activity-log) has who saved a value, and when. Money fields were affected only in a currency with three decimals (BHD, IQD, JOD, KWD, LYD, OMR, TND), in alpha.49 too. Now a number is read as the user's language writes it. The JSON API is as it was: a dot is the decimal mark there.
- **The SQLite file in git** (installed with `--sqlite`, alpha.44 or before). The installer did not keep the database out of git. Check that `.gitignore` has `/storage/*.sqlite*`. If the file was committed, the accounts in it, with their hashed passwords, are in the repository's history: take it out, and have new passwords set.
- **Imports of more than 1,000 rows by id** (alpha.53 or before). A file that names its `BelongsTo` records by id was read up to a thousand rows; the rest was left out, and the import said that it had succeeded. Compare the number of records with the file, and import the missing rows.
- **Other files in `backups/`** (the backup plugin, alpha.10 or before). It took every `.gz` file there for one of its own, so it deleted other ones as old backups. If you keep files of your own there, look whether they are still there.
- **MySQL backups with `localhost` in the address** (the backup plugin, alpha.10 or before, on Linux and macOS). `mysqldump` ignored the port, so with a second MySQL server on the machine the backup could be that one's. Look into one of them.
- **Models in the log** (the log viewer plugin, alpha.4 or before). A struct logged as a field was kept with every field, also those its JSON leaves out, such as a password hash. Records that are there stay until they are deleted, after 14 days unless `Keep` says otherwise: if your app logs its users or other models, look through them.
- **Fields a model keeps out of its JSON** (alpha.49 or before). The installer and `admin:resource` wrote a field tagged `json:"-"`, such as a payment key, into the list, the filters and the form. Up to alpha.53 they still did so with one that has "password" in its name and is not the password itself, such as `old_password_hash`. Read the resources they wrote and take such fields out.
- **Backups and "Sign in as" in a panel without roles** (the backup and impersonate plugins, alpha.7 or before). Everyone the panel let in could download the database, or act as any user. Now nobody may until your app says who: `backup.New().Can(...)` ([Backups](backups.md#who-may)) and `impersonate.New[models.User]().Allow(...)` ([Impersonation](impersonation.md#who-may)). With `Config.Roles` on, or with these already set, nothing changes. The daily backup goes on either way.
- **Dashboard widgets that fail** (alpha.46 or before) were left out; now each keeps its place and says that it could not be loaded, with the reason in the log. If one of yours returned an error to hide itself from some users, return `auth.Deny(...)` there, or give it `VisibleTo` ([Dashboard widgets](dashboard.md#options)).
- **Records your app keeps when it deletes them** (alpha.45 or before). For a model with a `DeletedAt` field, the installer and `admin:resource` wrote a resource without a trash and did not say so: Delete in the panel removes such a record for good, and the records your app has deleted are in the list. Add `SoftDeletes: true` to the resource's `Meta` ([Resources](resources.md)). `admin:doctor` names each one, since alpha.46. Up to alpha.56 the same went for a model whose `DeletedAt` is in a struct it embeds.
- **`NumberRange` over a `Money` column** (alpha.44 or before) takes amounts, `12.50`, where it took the cents behind them. A saved view, a bookmark or a script of your own that filters such a column by `1250` now asks for 1,250.00: save the view again, and send amounts.
- **`MinItems` and `MaxItems`** (alpha.44 or before) hold for Tags, CheckboxList, KeyValue and BelongsToMany now. Before, a field other than a Repeater left one or both out, so records may hold more or fewer than you wrote; such a record is refused at its next save until the list fits.
- **Shared tags that differ in a sign** (alpha.49 or before), such as C, C++ and C#, were saved as the first of them. They are tags of their own now; a record that got the wrong one needs its tag typed again.
- **`Unique` on a table that is not there** (alpha.46 or before). For a plural that is irregular the installer and `admin:resource` guessed `persons`, not `people`, and the first save failed. `admin:doctor` names each one: correct the table in the field's `Unique`.
- **A panel at the root of its site** (alpha.44 or before). A plugin's `Registry.Path()` is empty there now, where it was `/`, so that `r.Path()+"/r/orders"` is right. A plugin of your own that made up for it can stop, and Impersonation needs `v0.1.0-alpha.7` or later.
- **Old browsers** (alpha.44 or before). The panel needs Chrome or Edge 123, Safari 17.5 or Firefox 128 now ([Browsers](versions.md#browsers)).
- **The trash** (alpha.43 or before) opens only for those who may restore, delete for good or run an action in it. The others had a tab they could do nothing in.
- **A tab's `WhereNot`** (alpha.44 or before) keeps the rows whose column is empty, as its words say. If a tab should leave them out, add `.WhereNotNull` with the same column.
- **The trash asks the model's hooks** (alpha.43 or before). With `SoftDeletes`, moving a record to the trash now asks the model's `Deleting` hook and keeps only its answer; before, a record the hook refuses to delete went to the trash all the same. If the hook does something outside the database, such as deleting a file, have it ask `admin.Trashing(ctx)` first ([Resources](resources.md)). To the trash and back also run the `Updating` hook and set `updated_at`.
- **`field.DateTime` is on the user's clock** (alpha.43 or before). The form took what was typed as UTC, while the lists showed it on the user's clock: 10:20 typed in Istanbul was listed as 13:20. Form and list now agree. Stored times stay as they are, so what a list showed is what the form now shows. If times typed before are off in the lists, correct them once; if your action or model moved them by the zone itself, take that out. A `Default` without a zone, and a time in an imported file, are on the user's clock too; a program that posts one to the panel's API without a zone still means UTC.
- **What a save writes** (alpha.41 or before). An edit used to write every column of the record back; it now writes those the form changed, inside a transaction that locks the row. An `Updating` hook of your model gets only the changed values; what it adds to them is saved, a change it makes to the record itself is not. A save that changes nothing writes nothing: `updated_at` stays and no `Updated` hook runs.
- **Actions on one record** (alpha.41 or before). A script that sends several ids to an `action.Row` without `AlsoRow` or `Bulk` gets a 422, where the handler ran on all of them; use a `Bulk` action. A number as an id has one spelling: `7`, not `07` or `+7`.
- **Users in the trash** (alpha.41 or before). With a users resource that has `SoftDeletes`, a user in the trash can no longer use the panel ([Sign-in and access](access.md#users-in-the-trash)).
- **Tabs and related lists on a hidden column** (alpha.41 or before) are hidden from those who may not see the column. If a tab should stay, put its condition on another column or in `Query`.
- **`admin.Super` on routes outside the panel** (alpha.41 or before) now refuses everyone; before, it could let everyone in. Check the user there yourself.
- **Long lists** (alpha.41 or before). A tags or checkbox field takes 500 values unless `MaxItems` says otherwise, and a user 50 dashboards. Records that hold more keep them until someone saves that field.
- **Roles that started with `*`** (alpha.52 or before). `*:view` in a role's `Grant` took in the lists of plugins too, such as the app's log and its failed jobs, if they were there when the roles were first set up. It means your app's own resources now, but the matrix you have stays as it is: open the Roles page and take away what a role should not see there.
- **A column with `VisibleTo` in the list or in `Detail()`, and without it in the other** (alpha.52 or before). It is hidden on both now. Before, the page that named it plainly still showed it to everyone who may open the record: if one of your resources has a `Detail()` that names such a column, check who could.
- **Columns with `VisibleTo`** (alpha.36 or before). Users who may not see a column no longer get the form's field of the same name either. Before, those who may edit the record could read its value in the form and change it, unless the field had a `VisibleTo` too: if yours had none, check who could. If you hid the column only to save room, use `HiddenByDefault()` instead. A field someone must fill in to create a record needs its column visible to them ([Resources](resources.md#hiding-a-column-or-field-from-some-users)).
- **Date filters in scripts** (alpha.36 or before). A script that calls a list's API with a date filter gets the days of the server's time zone, where it got UTC's. Send `tz=UTC`, or the zone you mean.
- **Roles and widgets** (alpha.1). With `Config.Roles` on, a dashboard widget without `VisibleTo` is shown to the super role only, except `widget.Count` and `widget.CountPerDay`, which go by their resource. Give each widget the roles that should see it, such as `.VisibleTo(admin.CanView("orders"))` ([Dashboard](dashboard.md)).
- **The scheduler** (alpha.4 or before). The panel deletes uploads no save used, a day later, in a scheduled task. Run Laravel's scheduler on the server, or run `admin:prune-uploads` by hand ([Production](production.md#the-scheduler)).
- **Fields behind hidden fields** (alpha.21 or before). When a `VisibleWhen` field looks at another `VisibleWhen` field that is itself hidden, it is hidden too, in the form and on the server. It used to go by whatever the hidden field last held.
- **Indexes on PostgreSQL** (alpha.18 or before). Our earlier advice, an index that starts with `deleted_at`, suits SQLite and MySQL. PostgreSQL needs one that starts with the column the list sorts by; without it, a large table is sorted whole for every page. Add it in a migration of your own ([Performance](performance.md#postgresql)).
- **Limits** (alpha.16 or before). Exports, imports, dashboards and searches are limited per user and address. Behind a load balancer, tell the app to [trust the proxy](production.md#behind-a-load-balancer), or every visitor has the balancer's address, and one person's wrong passwords keep everyone from signing in.
- **Links to `/new`** (alpha.28 or before). The form for a new record is at `/admin/r/{resource}/create`, as in Laravel; a link or bookmark of your own to a `/new` address no longer opens it.
- **Calls to the panel's JSON API** (alpha.28 or before). It takes exactly one JSON object as a request body; an empty body or `null` is refused with 400. The panel's own screens always send one; a script of yours that posts nothing should send `{}`.
- **Role changes in listeners and the activity log** (alpha.35 or before). A change to the role matrix is now `@roles` (`admin.ResourceRoles`) in `RecordChanged.Resource` and in the log, not `roles`. Entries logged before still show.
- **Comparing `admin.RecordChanged`** (alpha.34 or before). The event now holds maps (`Changes`, `Values`), so Go no longer lets it be compared with `==` or be a map key; such code stops compiling. Compare its fields instead ([Events](events.md)).
- **Listeners for sign-ins** (alpha.19 or before). Laravel for Go v0.4.0 announces each sign-in as `auth.LoggedIn`, and starting or ending an impersonation counts as one. If your app sends mail on it, skip those with [`impersonate.Switching(ctx)`](impersonation.md#sign-in-listeners).

### Plugins to update for security

Older releases of these have a weakness that the named one fixes:

| Plugin | At least | What it fixes |
| --- | --- | --- |
| Queue monitor | `v0.1.0-alpha.3` | With roles on, every role could open its page |
| System health | `v0.1.0-alpha.3` | With roles on, every role could open its page |
| Log viewer | `v0.1.0-alpha.5` | A struct logged as a field was kept with what its JSON leaves out, such as a password hash |
| Backups | `v0.1.0-alpha.11` | The database's password could still reach the dump tool's environment or command line in some addresses; before `v0.1.0-alpha.8`, in a panel without roles, everyone could download the database; before `v0.1.0-alpha.6` other users of the server could see the database's password while a backup ran |
| Impersonation | `v0.1.0-alpha.8` | In a panel without roles, everyone could act as any user; before `v0.1.0-alpha.6` an impersonation outlived the move of the admin's account to the trash; before `v0.1.0-alpha.5` whoever signed in over one, in a browser left open, kept the way back to the admin's account; before `v0.1.0-alpha.2` it also outlived a change of the admin's password |
| AI assistants | `v0.1.0-alpha.3` | More keys, or many calls in one request, got around the limit of requests; the names of keys showed to all who may read the activity log |
| Log viewer | `v0.1.0-alpha.2` | On PostgreSQL, bytes a visitor sent could keep other records out of the log |

If you wrote down how to restore a backup before `plugins/backup/v0.1.0-alpha.4`, replace it with [the current steps](backups.md#restoring): two of the old ones were wrong. The backups themselves are fine.

## If something goes wrong

[Troubleshooting](troubleshooting.md) has the messages people meet most. The [changelog](https://tungstengo.com/changelog/) says what each release brought, and [CHANGELOG.md](https://github.com/tungstengo/tungsten/blob/main/CHANGELOG.md) every detail. If an upgrade broke your app and this page did not warn you, that is a mistake of ours: please [open an issue](https://github.com/tungstengo/tungsten/issues/new/choose).
