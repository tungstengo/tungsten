The changelog page: newest first, one part for each release. The line under a
heading is its date, then "security" if it fixes a weakness and "action" if
some apps must do something when they upgrade. Keep each to what a user would
notice; the release on GitHub has the rest. This paragraph is not shown.

## admin/v0.1.0-alpha.60
2027-01-02 action

Each rule of a form is now tested in every form of the panel, which found most of these. No public name changed.

- **An action's form that fails stays open**, says why at its top, and keeps what was typed. It closed, and all of it was gone.
- **The app says at startup which fields a form showed and did not save:** a `Translatable` one in a `Repeater`, and `OnlyOnEdit` or `OnlyOnCreate` on a form that has no such moment. [What to write instead](/docs/upgrading/#mistakes-that-now-stop-the-app)
- A `BelongsTo` among the settings or in the profile offers its records. Its list stayed empty.
- The form of an action and of a page have the switch for the language of their `Translatable` fields.
- A page's form, the settings and the profile go to the first field that was refused.
- On a page of your own, the list of a Select opens past the edge of its form's card, which cut it off. Thanks to [@andrew-southwell](https://github.com/andrew-southwell), whose first contribution this is.

## admin/v0.1.0-alpha.59
2027-01-01

A review of the whole panel found these. No public name changed.

- **What you type while a record is being saved stays.** The form closed over it with "Saved.", and it was gone. Now it stays open and says what is not saved yet.
- **A listener or a banner of yours that panics takes nothing down with it.** The listener made a saved record look refused, the banner closed the whole panel. Both are logged now. [Events](/docs/events/#listening)
- The Roles page, a page's form and an action's form ask before they are left with something unsaved.
- An import's error names the line that a spreadsheet shows, also after empty lines.
- The first save of the settings no longer undoes what someone else saves at the same moment.

## plugins/backup/v0.1.0-alpha.12
2027-01-01

- The steps to restore a SQLite backup have you check it before the database is moved away. They had you delete the database first. [Restoring](/docs/backups/#restoring)

## admin/v0.1.0-alpha.58
2027-01-01 security action

Another search for faults, through the settings, the roles, imports and events, found these. No public name changed.

- **An old Roles page gives no right back.** One left open gave back, with its next save, a right that someone had taken away meanwhile: [look at the matrix once](/docs/upgrading/#things-only-you-can-check).
- **Settings and profile fields in several languages open as text.** They opened with the stored JSON, and a save put that into the text.
- **A large import is no longer cut off after 30 seconds.** It has ten minutes, and the activity log has all of its records.
- **A `RecordChanged` listener gets each value as the model holds it.** A relation came as a number, a text or a name, depending on where the change was made: [look at your listeners](/docs/upgrading/#things-only-you-can-check).
- The app says at startup what was stored empty or failed on every save before: a `Translatable` field without languages, and a Profile field that is no column.
- A list can be read on a phone on its side, or on a page at 200%.

## admin/v0.1.0-alpha.57
2027-01-01 action

A search through the browser side of the panel, the installer and the resource generator found these. No public name changed.

- **Rows of a page on its way out cannot be ticked.** Until the next page, search or sort of a list was there, they could be, and Delete then took records that were no longer shown.
- **An amount typed into a list as "1.000" is shown as it was saved.** The cell showed one cent, and the next click on it and away saved that: [look for such amounts](/docs/upgrading/#things-only-you-can-check).
- **Changing the tenant asks about an unsaved form first.** A form that stayed open was saved into the other tenant.
- Enter in a picker of several records and in the search (Ctrl K) waits for the answer to what you typed. It took the first of the list before.
- Smaller faults in lists, forms and signing in are gone, such as a blank page for a filter's impossible date.
- The installer writes code that compiles for more models, and `--sqlite` leaves an app alone that has a database already. `admin:make-user` adds an address before a note in `ADMIN_EMAILS`, not into it: [an installed app](/docs/upgrading/#a-note-after-admin-emails) keeps its copy of the command.

## admin/v0.1.0-alpha.56
2026-12-31 action

A last search for faults before 0.1, on SQLite, PostgreSQL and MySQL, found these. No public name changed.

- **Records with a text id, such as a UUID, are in their list again on MySQL.** The list counted them and showed none. The form left their BelongsToMany links empty, and one picked again was added a second time: [look for such doubles](/docs/upgrading/#links-added-twice-on-mysql), as updating does not take them out.
- On PostgreSQL, a dashboard's chart by a column's values shows the largest groups, where groups without a sum could take their places.
- A Number in an action's form or a Repeater takes 12.5 when a whole-number column has the same name.
- A Profile with a Select or a Radio over a yes-or-no column saves. It was a server error.
- Charts by day have each day once and end today where the clocks go forward at midnight, as in Egypt, Lebanon, Chile and Cuba.
- A user can switch to a tenant whose id is a number from 1,000,000 on.
- A search result whose first text is empty is no longer an empty line.

## plugins/queue/v0.1.0-alpha.8
2026-12-31

- On PostgreSQL, a scheduled task that failed with an error that is not plain text is on the page. It was missing there.

## plugins/calendar/v0.1.0-alpha.11
2026-12-31

- A record whose title is empty is on the calendar as "Visits #12". It was a bar without a word.

## admin/v0.1.0-alpha.55
2026-12-31 security

A small release on the way to 0.1: three faults that a last reading of the code found, and what a first reader of the docs would have tripped over.

- **Nobody can pass for someone else in the activity log.** A user who gave themselves a name such as "Bo → Ada" made their own changes look like Bo's, signed in as Ada.
- One unused upload that cannot be deleted no longer keeps the hourly clean-up from the others.
- A signed-out program that asks for JSON first but takes other answers too, as axios does, is told in JSON to sign in. It got the sign-in page.
- If your app comes from alpha.46 or before, [everyone is signed out once](/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-6-0) when you update.

## plugins/impersonate/v0.1.0-alpha.9
2026-12-31

- The way back to your own account answers a program such as axios in JSON, not with a redirect.
- Needs Laravel for Go v0.7.0.

## plugins/queue/v0.1.0-alpha.7
2026-12-31 action

- The Go names that only the plugin used, such as `queuepanel.FailedJob`, are no longer public. Setting it up is unchanged. [If your code uses one](/docs/upgrading/#names-that-changed), the compiler finds it.

## plugins/logs/v0.1.0-alpha.6
2026-12-31 action

- `logs.Entry` and `logs.Entries`, which only the plugin used, are no longer public. Setting it up is unchanged. [If your code uses one](/docs/upgrading/#names-that-changed), the compiler finds it.

## plugins/mcp/v0.1.0-alpha.7
2026-12-31 action

- `mcp.Key`, which only the plugin used, is no longer public. Setting it up is unchanged. [If your code uses it](/docs/upgrading/#names-that-changed), the compiler finds it.

## admin/v0.1.0-alpha.54
2026-12-30 security action

This release closes what a search of the whole panel for faults and weaknesses found: records that could not be saved, imports that left rows out, and values that reached someone who may not see them.

- **An import by id reads the whole file.** Where the file names its related records by id, everything after a thousand rows was left out, and the import said that it had succeeded. [If you imported such a file](/docs/upgrading/#things-only-you-can-check), compare the number of records with it.
- **What a user may not see stays hidden in more places:** in the activity log of a record in the trash, in the suggestions of shared tags, and in a private file that two records were saved with at the same moment.
- **Records save again** when they hold a whole number longer than a browser keeps, a related record that is in the trash, or an option that is no longer offered; a new one also without a picture.
- An exported CSV is read back as it was: names with a comma, texts that start with a quote, headings of the list, and times in the hour that comes twice in autumn.
- Rows chosen in a list are let go when the number of rows per page changes. A Delete from the bar took records that were no longer on the screen.
- Signing in as a user with two-factor sign-in goes on after their code is entered, and signing out then leaves the user's own devices signed in.
- A picture millions of pixels wide, and a very long rich text full of links, no longer keep the server busy.
- `admin.Translations` tells your code which languages a text has. [Translations](/docs/tags-and-translations/)

## plugins/backup/v0.1.0-alpha.11
2026-12-30 security action

- **Only the plugin's own files are counted and deleted.** Another `.gz` file in `backups/` was deleted as if it were an old backup. [If you keep other files there](/docs/upgrading/#things-only-you-can-check), look whether they are still there.
- With MySQL and `localhost` in the address, the backup is of the database the app uses, also with a second server on the machine.
- Two more ways the database's password could reach the dump tool's environment or command line are closed.
- It signs in with the password the app itself uses, such as a short-lived token, and never waits for one in the terminal. [How a backup is made](/docs/backups/#how-a-backup-is-made)

## plugins/logs/v0.1.0-alpha.5
2026-12-30 security action

- **A logged struct is kept as its JSON,** so without what it leaves out there, such as a model's password hash. [If your app logs its users or other models](/docs/upgrading/#things-only-you-can-check), look through the records that are there.
- A record with a value that JSON has no word for keeps its other fields, and a level of your own is found under the one it counts as.

## plugins/calendar/v0.1.0-alpha.10
2026-12-30

- An appointment that falls at midnight UTC, such as 16:00 in Los Angeles, is shown at its time and on its day, not as a whole day.

## plugins/queue/v0.1.0-alpha.6
2026-12-30

- The last run of a scheduled task is the run itself. With `OnOneRunner` and several servers, the one that passed the task over hid that it had failed on the other.

## plugins/mcp/v0.1.0-alpha.6
2026-12-30

- An assistant that asks for a record by a very long number, such as another system's id, gets that record. The number was rounded, and could be another one's.

## admin/v0.1.0-alpha.53
2026-12-29 security action

Before 0.1 every page of the docs was read against the code. Where the code did not do what a page says, it does now; where the page was wrong, or left out what a reader has to know, the page is put right.

- **A hidden column is hidden on both pages.** `VisibleTo` on a column of the list did not hold for a `Detail()` that names the same column without it. [If a resource of yours does](/docs/upgrading/#things-only-you-can-check), check who could see it.
- **`*` in a role is your app's own resources.** It took in the lists of plugins too, such as the app's log. A matrix that is there stays as it is: look at it on the Roles page.
- An AVIF picture is a picture in the media library too, with an address in `Thumb` and `Preview`.
- A user's dashboard can be changed while it holds a widget they may no longer see, and a dashboard that could not be made or deleted says why.
- The docs say [what to look at in an app made with an early alpha](/docs/upgrading/#things-only-you-can-check), such as a SQLite file in git, and what [a foreign key does](/docs/resources/#can-what-a-user-may-do) when a record is deleted. The [password reset](/docs/access/) email needs a queue worker.

## plugins/backup/v0.1.0-alpha.10
2026-12-29

- `pg_dump` and `mysqldump` no longer get the database's address, with its password, in their environment.

## admin/v0.1.0-alpha.52
2026-12-29

This release closes faults in the panel's forms, lists and dashboards: a choice that was lost, a button that was missing, a message that was wrong.

- **A list of small forms works everywhere.** A `Repeater` in the settings, the profile, an action or a page of your own was drawn as a line of text. It is now what it is in a record's form, and a `Hidden` field stays out of sight.
- A form saves again after a list in it was refused as a whole, such as for too few items.
- A tab, a sort or a filter chosen right after typing in the search box stays.
- A user who may not open a list's trash saves views of it too.
- A dashboard keeps every change made to it in quick succession, and shows it at once. A widget that failed says so, instead of telling the user that they may not see it, and the log says why.

## admin/v0.1.0-alpha.51
2026-12-29

This release keeps what the user has done: what they typed into a form, the file they picked for it, and the change they made a moment ago.

- **What is typed into a form stays.** When the connection was gone for a moment, or a newer answer came late, and someone else had saved the record meanwhile, the form began again with their version. It now keeps what was typed and asks on saving, in records, settings and the profile.
- **A form waits for its files.** Saved while a file was still going up, a record was stored without it. The button says "Uploading…" until the files are in.
- A change shows everywhere at once: a value changed in the list is in the form opened next, and a record deleted in its form is in the activity.
- A chart or a total no longer runs without end over the last day of a leap year in an app built with a Go before 1.27.5. [Build with 1.27.5 or later](/docs/production/#build).
- A unique index over two fields refuses the two together, instead of blaming one of them.
- The docs say how the [first admin](/docs/roles/#the-first-admin) gets the role.

## admin/v0.1.0-alpha.50
2026-12-28 security action

Before 0.1 the whole panel was read and tried once more, looking for places where the form, the server, a file and a dashboard take the same value for different ones, and for values shown to someone the form would not show them to. This release fixes what that turned up.

- **An amount is worth the same in the form and everywhere else, in every currency.** In forint, rupiah, Pakistani rupee and a dozen others people write without decimals, the form stored an amount typed as plain digits as a hundredth of what an import, an export and a filter took it for. [If your app has one of them](/docs/upgrading/#things-only-you-can-check), look at its amounts before you update. Euro, dollar, pound and lira are not affected.
- **What only the form shows stays with those who may use the form.** The activity log showed such values to everyone who may view the record, and a `Private` file could be saved in a second record by its uploader.
- Dashboards and charts count a column of days as days: "Today" could take in tomorrow, or yesterday, depending on the time zone.
- An exported file is read back as it was: phone numbers that start with `+`, opening hours with a break, times with their seconds, and names in several languages.
- A value a unique index refuses, and a number out of its column's reach in a filter, are said where they were typed. They were server errors.
- C, C++ and C# are three shared tags, and a condition on an empty field or on one box of a list holds on the server as in the form.
- The installer leaves out of the list and the form what a model marks `json:"-"`. Look through the resources it wrote before for a key or an account number.
- The docs say how the [super role and tenants](/docs/tenancy/#roles-and-tenants) go together, and what [`admin.Setting`](/docs/pages-and-settings/#settings) returns for each field.

## plugins/calendar/v0.1.0-alpha.9
2026-12-28

- A title is written as the list shows its column: an amount as an amount, a badge as its label.

## plugins/backup/v0.1.0-alpha.9
2026-12-28

- Copies made with the button are counted apart, so pressing it many times deletes no daily backup.

## admin/v0.1.0-alpha.49
2026-12-27 action

An invoicing app was built on the last release, with customers, VAT, discounts and payments, every amount in an exact number. The sums were right to the last cent; typing and showing the numbers was not.

- **A number is read as the user's language writes it.** `25.000` typed in a Turkish panel, or `25,000` in an English one, was saved as 25 without a warning; now it is 25000. Money fields were affected only in a currency with three decimals, such as the dinar. [Look for such numbers in your data](/docs/upgrading/#things-only-you-can-check).
- **A value larger than its column holds is refused at its field,** with the most it takes. It was a server error on PostgreSQL and MySQL. An import names every such line.
- An exact number (`numeric.Decimal`) shows every digit it has, and the total under a list its last cent.
- A number range filter takes `1.000.000,50`, and says so when what was typed is no number. It listed every record.
- The notice of a change that failed has a warning sign, not a green check mark.

## admin/v0.1.0-alpha.48
2026-12-27 action

For Laravel for Go v0.7.0, which came out on 27 December. Trying it showed a fault of the panel's own as well: an amount in Laravel's exact number, `numeric.Decimal`, could be shown but not saved.

- **Your app moves to Laravel for Go v0.7.0.** The panel asks nothing of you for it; four things in your own code to look at: [Upgrading](/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-7-0).
- **A `numeric.Decimal` field can be saved,** from the form, the list and an import, with every digit that was typed. Each save answered with a server error. [Field types](/docs/forms/#field-types)
- `column.Number` writes such an amount in the user's language: `1.250,5` in Turkish.
- Back from a record puts the keyboard focus on the row it was opened from, not on the list's title.

## plugins/mcp/v0.1.0-alpha.5
2026-12-27

- The key of a user your app's own finder keeps out gets a `401`, also when the finder says so with an error, as Laravel for Go v0.7.0 writes one. It was a `404` or a `500`; the key was refused either way.
- Needs the panel from alpha.44 on, and Laravel for Go v0.7.0.

## admin/v0.1.0-alpha.47
2026-12-27 action

For Laravel for Go v0.6.0, which came out on 26 December. A real wholesaler's back office was also built on the last release, with prices some staff may not see, stock in kilos and invoices; this release fixes what that turned up.

- **Your app moves to Laravel for Go v0.6.0.** Two names to look at: [Upgrading](/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-6-0).
- **Security:** the panel asks for the code of Laravel's own two-factor sign-in, new in v0.6.0. Where `Config.TwoFactor` was on too, a user who had turned on Laravel's alone needed only the password. Apps on v0.5.0 are not affected. [Two-factor sign-in](/docs/security/#two-factor-sign-in)
- After five wrong passwords in your app's own form, the panel says how long to wait, not that the password is wrong.
- The generator names a resource after the model's table where the plural is irregular: `people` for `Person`.
- **A dashboard widget that fails says so in its place.** It was left out without a word. If one of yours returned an error to hide itself from some users, return `auth.Deny(...)`: [What to look at](/docs/upgrading/#things-only-you-can-check).
- "Sign in as" and "Back to my account", pressed while a page is still loading, no longer end on the sign-in page.
- The number on a list's tab is written like the one over the list: `9,040`, not `9040`.
- Picking more pictures than a field has room for says so, and the words stay.
- **A page on [testing your panel](/docs/testing/):** the addresses, the answers, and asking both ways, what a user must not see and what they must.

## plugins/backup/v0.1.0-alpha.8
2026-12-27 action

- **In a panel without roles, say who may make and download backups.** Until you do nobody may, as a backup is the whole database. One line: `backup.New().Can(...)`. [Who may](/docs/backups/#who-may)
- **In the panel's seven languages,** its labels and what it reports. A line in your app's `lang` files still wins.
- Needs the panel from alpha.44 on, and Laravel for Go v0.6.0.

## plugins/impersonate/v0.1.0-alpha.8
2026-12-27 action

- **In a panel without roles, say who may sign in as someone else.** Until you do nobody may. One line: `.Allow(...)`. [Who may](/docs/impersonation/#who-may)
- **In the panel's seven languages,** its labels and what it reports. A line in your app's `lang` files still wins.
- Needs the panel from alpha.44 on, and Laravel for Go v0.6.0.

## plugins/health/v0.1.0-alpha.5
2026-12-27

- **In the panel's seven languages,** its labels and what it reports. A line in your app's `lang` files still wins.
- What a check found, from `health.Run` too, is in the language of the context it is given.
- Needs the panel from alpha.44 on, and Laravel for Go v0.6.0.

## plugins/queue/v0.1.0-alpha.5
2026-12-27

- **In the panel's seven languages,** its labels and what it reports. A line in your app's `lang` files still wins.
- Retrying a failed job that is gone says so, instead of failing.
- Needs the panel from alpha.45 on, and Laravel for Go v0.6.0.

## plugins/logs/v0.1.0-alpha.4
2026-12-27

- **In the panel's seven languages,** its labels and what it reports. A line in your app's `lang` files still wins.
- Needs the panel from alpha.45 on, and Laravel for Go v0.6.0.

## plugins/calendar/v0.1.0-alpha.8
2026-12-27

- **In the panel's seven languages,** its labels and what it reports. A line in your app's `lang` files still wins.
- Needs the panel from alpha.44 on, and Laravel for Go v0.6.0.

## plugins/mcp/v0.1.0-alpha.4
2026-12-27

- **In the panel's seven languages,** its labels and what it reports. A line in your app's `lang` files still wins.
- Needs the panel from alpha.44 on, and Laravel for Go v0.6.0.

## plugins/calendar/v0.1.0-alpha.7
2026-12-25

- **A record whose end is still empty is on the calendar,** on the day it starts: a repair that is not done, a stay without a departure. It was left out without a word.
- Needs the panel from alpha.44 on.

## admin/v0.1.0-alpha.46
2026-12-25 action

Three apps were set up from nothing by the pages of the docs, one of them by an AI agent that had only the text of the page. This release fixes what they ran into.

- **If your app keeps what it deletes, look at its resources.** For a model with a `DeletedAt` field, the installer wrote a resource without a trash: Delete in the panel removes the record for good, and the records your app has deleted are in the list. New resources get the trash. For one you have, `admin:doctor` names it and the fix is one line: [What to look at](/docs/upgrading/#things-only-you-can-check).
- **Calendar days are guessed too.** The generator left a `date.Date` field, the framework's own type for a day, out of the list and the form.
- **A date filter over such a day takes the right days on SQLite.** It lost the first day of the range and took in the day after its last.
- **The dashboard's counts are done by the database.** The app no longer reads the dates of a large table into its memory for them.
- **A million rows, measured** on SQLite, PostgreSQL and MySQL: [Performance](/docs/performance/).
- A relation named by a time column reads `2026-12-27 09:30 UTC`, not Go's own long form.

## plugins/queue/v0.1.0-alpha.4
2026-12-25

- **Failed jobs can be deleted,** one or many at once.
- The schedule page keeps the last run of every task. A daily one fell off it when others had run often since.
- Needs the panel from alpha.45 on.

## plugins/logs/v0.1.0-alpha.3
2026-12-25

- **Records can be deleted,** one or many at once.
- A record's fields hold the request's id and the job, command or task it came from.
- A database that is down is reported to the app's own log once, not every two seconds.
- Needs the panel from alpha.45 on.

## plugins/backup/v0.1.0-alpha.7
2026-12-25

- **Back up now works for a large database.** It was cut off after 30 seconds. The copy now goes on when you leave the page, which lists it when it is done and says so when it failed. Scheduled backups were not cut off.
- Needs the panel from alpha.44 on.

## plugins/calendar/v0.1.0-alpha.6
2026-12-25

- An event near midnight is on its day for users in another time zone than the server's. It was missing or on the wrong day.
- Needs the panel from alpha.44 on.

## plugins/health/v0.1.0-alpha.4
2026-12-25

- `health.Run` takes a context, so a command or a scheduled task can run the checks too. An endpoint that passes its request needs no change.
- Needs the panel from alpha.44 on.

## plugins/impersonate/v0.1.0-alpha.7
2026-12-25

- Works with a panel at the root of its site on alpha.45. If yours is there, update both together.
- Needs the panel from alpha.44 on.

## admin/v0.1.0-alpha.45
2026-12-25 security action

Before 0.1, every promise in the docs was tried against the panel, 958 of them. Where one did not hold, the panel now does what the page says, or the page says what the panel does. Some mistakes that used to pass in silence now stop the app at startup and name the place: [What to look at](/docs/upgrading/#mistakes-that-now-stop-the-app).

- **A filter under the wrong name stops the app.** A resource with `Scope` instead of `Query` showed every user every record, and one with `Allows` instead of `Can` allowed everything, without a word.
- **A save writes only what the user changed.** A value your app had changed while the form was open went back to the old one. Someone else's new photo, tag or link counts as a change too, so the second person is told.
- **Amounts in number filters.** `filter.NumberRange` over a `Money` column takes `12.50`, not the cents behind it. Views saved with such a filter need a [look](/docs/upgrading/#things-only-you-can-check).
- **Files over 16 MB arrive,** as large as the field's `MaxKB` allows. The framework's own limit refused them.
- **The name of a related record links to it,** in lists and on record pages. Long names are cut, and a column's `.Help` opens beside its header.
- **An action with `Confirm` and a form asks its question,** above the form's button. The button ran it at once.
- **`Deletable`** offers Delete on a resource without a form, such as the messages a site's visitors send. [Resources](/docs/resources/).
- **`MinItems` and `MaxItems` hold on every list field,** and a tab's `WhereNot` keeps the records whose column is empty.
- **Themes reach further:** shadows, one part of the page, the dark menu of the docs, and Contrast's thick ring on inputs. The panel needs Chrome or Edge 123, Safari 17.5 or Firefox 128. [Browsers](/docs/versions/#browsers).
- **Rich text is cleaned on every page,** the profile, the settings and tables of your own included.

## admin/v0.1.0-alpha.44
2026-12-24 security action

Two back offices, a clinic's and a language school's, were built with alpha.43 to find where the panel falls short. This release closes what they found first. The first two items may need a look at your app: [What to look at](/docs/upgrading/#things-only-you-can-check).

- **A time in a form is on the user's clock,** as it is in the lists. A form took it as UTC, so 10:20 typed in Istanbul was listed as 13:20. Stored times stay as they are.
- **The trash asks your model's `Deleting` hook,** as deleting does: a record the hook refuses stays where it is.
- **A value whose field is hidden from a user no longer shows elsewhere.** If no column showed it either, a tab on it still told its name and count, and an action's form that starts from the record still held the value.
- **Private files.** `.Private()` on a `File` or `Media` field: only users who may see the record can open them. [Private files](/docs/media/#private-files).
- **Your own rule shows its message under the field,** when a record is saved, edited in the list or imported: "This room is taken" stands where the room is chosen. [A rule of your own](/docs/forms/#a-rule-of-your-own).
- **Actions for some users, or by what is filled in.** `.VisibleTo(isManager)` hides an action from the others, and `.WhenNot("closed_at", "")` offers it once a column holds something. [Actions](/docs/actions/).
- **A shorter menu and a dashboard of your own.** [`InMenu`](/docs/resources/#inmenu-out-of-the-menu) keeps a resource out of the menu, for some users or all, and `Config.HideLatestRecords` leaves the [dashboard](/docs/dashboard/) to your widgets.
- `Config.ActivityAccess` says who reads the [activity log](/docs/pages-and-settings/#activity-log), and the trash opens only for those who can do something in it.
- A `Date` field works on a `date.Date` of the framework. Every save of such a model failed.

## admin/v0.1.0-alpha.43
2026-12-24

- **Retry works on several failed jobs at once again.** Since alpha.42 the [queue plugin](/docs/queue-monitor/) took them one at a time only, and so did any action of yours that shares its name between a row's menu and the list's selection. Updating the panel is enough.

## plugins/impersonate/v0.1.0-alpha.6
2026-12-24 security

- **Moving an admin's account to the trash ends the sessions in which they signed in as someone else.** Those went on, with the other user's rights. Please update if your users are a resource with `SoftDeletes`.

## admin/v0.1.0-alpha.42
2026-12-24 security action

The panel had a second security review before 0.1, by three AI models, and this release fixes what they found. Please update, and **change one line in your own app** if its installer wrote it: [Your app's own access rule](/docs/upgrading/#your-app-s-own-access-rule).

- **The rule that lets admins in compares emails letter for letter.** The one the installer wrote was looser: in an app where anyone may sign up, an address made to look like an admin's could pass for it. It is in your `panel/panel.go`, which an update cannot change.
- **A save writes only what you changed,** and locks the record while it does. A right taken away or a password changed in the same moment could come back.
- **A hidden column stays hidden everywhere:** in tabs, related lists, tag suggestions, the start of an action's form and the activity log.
- A user in the trash is out of the panel, and a new password ends a sign-in that waits for its code.
- On SQLite, a visitor could type bytes that are not text into a form of your app, and the list that held the record then opened for nobody. It is shown with a sign in their place.
- Pictures and texts made to keep the server busy no longer can, and the activity log, dashboards, list fields and imports have limits. [Security](/docs/security/).
- A save that changes nothing writes nothing, and `Updating` hooks get only what changed. [What to look at in your app](/docs/upgrading/#things-only-you-can-check).

## plugins/impersonate/v0.1.0-alpha.5
2026-12-24 security

- **Whoever signs in over an impersonation ends it.** In a browser an admin left open, the way back to the admin's account stayed with them.

## plugins/mcp/v0.1.0-alpha.3
2026-12-24 security

- **The limit of 120 requests a minute is a user's,** with all their keys together, and a request holds one message. More keys, or many calls in one request, got around it.
- What a user calls a key shows in the activity log to them and the super role only.
- The keys your users made go on working. Needs the panel at alpha.42 or later; updating the plugin brings it.

## plugins/logs/v0.1.0-alpha.2
2026-12-24 security

- **A record with bytes that are not text is kept.** PostgreSQL refused it and what was written with it, so a visitor who sent such bytes could keep other records out of the log.

## plugins/calendar/v0.1.0-alpha.5
2026-12-24

- A column hidden from a user leaves out only what it says. The whole calendar failed for them. Needs the panel at alpha.41 or later.

## plugins/mcp/v0.1.0-alpha.2
2026-12-23

Your assistant can add up. "Which three houses earned the most this year" is one question to the database, where the assistant had to read every record and do the sum itself.

- **Sums, averages, least and most** of number and money columns, for all records that match or for each city, category or month. [What it can ask](/docs/mcp/#what-it-can-ask).
- The same rules hold: a record the user may not see is in no total, and a hidden column cannot be totalled or grouped by.
- The keys your users made go on working. Needs the panel at alpha.41 or later; updating the plugin brings it.

## admin/v0.1.0-alpha.41
2026-12-23

A small release, for the plugin above. There is nothing to change in your app.

- **For your own plugins:** `admin.Totals` has the database work out sums and averages over a resource's records, in groups when asked, as the signed-in user may see them. [Totals and groups](/docs/plugins/#totals-and-groups).
- A dashboard's chart grouped by a badge over true and false named its bars 1 and 0 on SQLite. They have the badge's labels.

## plugins/mcp/v0.1.0-alpha.1
2026-12-23

A new plugin: Claude and other AI assistants read the records you open to them, each as the user who connected it. [AI assistants](/docs/mcp/).

- **Read-only, and only the resources you name.** Roles, tenancy and hidden columns apply as they do in the panel's lists.
- **A key per user**, made with their password, shown once, and revoked in one click.
- Each call is in your app's log. What an assistant reads goes to the company that runs it, so name only what your users may share. Needs the panel at alpha.40 or later.

## admin/v0.1.0-alpha.40
2026-12-23

Your panel can answer an AI assistant, with the new plugin above, and an AI agent can install the panel for you. There is nothing to change in your app.

- **A text to give your AI agent.** It installs the panel, corrects the generator's guesses, asks what it cannot know and leaves your account to you. [Installation](/docs/installation/#let-your-ai-agent-do-it).
- **For your own plugins and actions:** endpoints for programs, a value shown once such as a key, and a form that asks for the user's password again.
- What the server says is in the user's language too, such as why a delete was refused. A failure without a reason is a sentence, not "Server Error".
- A save refused without naming a field showed nothing at all. The form now shows the reason.

## admin/v0.1.0-alpha.39
2026-12-23 action

The panel speaks your users' language, your own labels included, and moves to Laravel for Go v0.5.0. Updating it updates your app as well; [Upgrading](/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-5-0) has the one change to make if your app sends mail or notifications of its own.

- **Your labels in the user's language.** A line in your app's `lang/tr.json`, such as `"Price": "Fiyat"`, translates the label everywhere in the panel, exports and imports included. `laravel admin:lang tr` writes the file for you to fill in. [Languages](/docs/languages/).
- **The panel opens in your app's language** (`APP_LOCALE`) unless you name another; it was always English. Set `ADMIN_LOCALE=en` to keep English.
- Search finds the letters i of Turkish on every database: `istanbul` finds "İstanbul" and `ışık` finds "IŞIK". Options given as a map are sorted as the user's language sorts them.
- In the Ctrl+K search, the option you picked with the arrow keys stays picked when the records arrive.
- An import takes an option's label where the value differs, as the panel's own export writes it.

## admin/v0.1.0-alpha.38
2026-12-22 security

A small release with one security fix. Please update if visitors reach your app over IPv6; nothing else changes, and there is nothing to do but update.

- **On IPv6 the limits per address count the visitor's whole network.** One connection has a whole network of addresses, so a new one for each try got around the limits on sign-ins, reset links, exports, searches and guest uploads. The limit per account, 30 tries an hour, held throughout. [Security](/docs/security/).
- Tested on Laravel for Go v0.5.0 as well, which a new app now starts with. An app on v0.4.0 can stay on it.

## admin/v0.1.0-alpha.37
2026-12-22 security action

What `VisibleTo` hides is hidden in the form too, a date filter means your own days, and the whole panel works by keyboard. Please update if a column of yours has `VisibleTo`; [Upgrading](/docs/upgrading/#things-only-you-can-check) says what to look at.

- **A column hidden with `VisibleTo` hides the form's field of the same name as well.** Before, the field needed a `VisibleTo` of its own: without one, a user who may edit the record could read the value and change it. [Which to use](/docs/resources/#hiding-a-column-or-field-from-some-users).
- A date filter takes its days in your time zone, as the list shows its times. A record added at 01:30 in Istanbul is found under its own day, not the one before.
- Keyboard and screen readers: every page names its tab and takes the focus, "Skip to content" passes the menu, filters are picked with the arrows and Enter, and rows, columns and cells say what they are.
- A CSV with a Media column, such as the panel's own export, can be imported, and so can a semicolon file whose header has commas.
- Going back from an unsaved form and staying on it keeps the form's address, so a reload does not lose the form.

## plugins/calendar/v0.1.0-alpha.4
2026-12-22

- Events, "+n more" and the button that adds a record are easier to hit on a phone. Needs the panel at alpha.36 or later.

## admin/v0.1.0-alpha.36
2026-12-22 action

The public API, tidied before 0.1 freezes it. A few names change: the compiler finds every one, and [Names that changed](/docs/upgrading/#names-that-changed) says what to write instead. The official plugins keep working as they are.

- A user may hold several [roles](/docs/roles/), such as front desk and billing, and may do what any of them allows. `Roles.Of` returns a list: `[]string{user.Role}` for one role.
- An [idle timeout](/docs/access/#an-idle-timeout-for-the-panel) of the panel's own: `ADMIN_IDLE_MINUTES=15` signs a user out after that long without using it, and the sign-in page says why.
- `Config.Locales` is `ContentLocales`, and the widgets that count a whole table are `TableCount` and `TableCountPerDay`. What only the panel used of its builders is no longer public.
- A change to the role matrix is announced with the activity log off too, as `@roles`. A KeyValue field with `Max` stops the app and says to use `MaxItems`: `Max` never capped the pairs.

## admin/v0.1.0-alpha.35
2026-12-21

Search in every alphabet on SQLite, and events that say what changed. Nothing to do when you upgrade, unless your code compares `admin.RecordChanged` with `==`.

- On SQLite, `ärger` now finds `Ärger`, as on PostgreSQL and MySQL; English terms keep their fast path. Thanks to [@OpenDeernet](https://github.com/OpenDeernet).
- `admin.RecordChanged` carries the record's name, an update's changes with their old and new values, and what a create or an action wrote, passwords masked. The new [Events](/docs/events/) page shows what each panel write dispatches.
- `admin:doctor` warns of a PostgreSQL database made with the C locale, where search folds A to Z only.

## plugins/calendar/v0.1.0-alpha.3
2026-12-21

- Dates and the calendar's own words follow the panel's language, in all seven; in Arabic it reads right to left.

## admin/v0.1.0-alpha.34
2026-12-21

The panel in seven languages. Nothing to do when you upgrade.

- Arabic, German, Spanish, French and Brazilian Portuguese join English and Turkish: `ADMIN_LOCALE=de`, or `auto` for the browser's. Each user picks theirs under Language in the user menu. See [The panel's own language](/docs/tags-and-translations/#the-panel-s-own-language).
- Arabic reads right to left: the whole panel is mirrored, while phone numbers, times and addresses keep reading left to right.
- The new languages are machine translations: corrections from native speakers are welcome, one file per language.

## plugins/calendar/v0.1.0-alpha.2
2026-12-20

- A resource the panel does not have, or a column its list does not have, stops the app at startup and names the option to fix, instead of failing when the calendar is first opened. Needs the panel at `alpha.33`.

## admin/v0.1.0-alpha.33
2026-12-20

A startup check for plugins. Nothing to do when you upgrade.

- A plugin's `Registry.Check` runs once the panel knows every resource, and `Registry.ListColumns` names a resource's list columns inside it: a plugin given a wrong resource or column name now stops the app at startup, saying which. See [Plugins](/docs/plugins/).

## plugins/calendar/v0.1.0-alpha.1
2026-12-20

A new official plugin: the [calendar](/docs/calendar/).

- The records of any resource with a date by month, by week or as a list, each a link to its record, coloured by a column's value.
- Each user sees only what the resource's list shows them; a day offers a new record with the day filled in, to those who may create one.
- In the full demo (companies by the day they were added) and the hotel example (stays). Needs the panel at `alpha.32`.

## admin/v0.1.0-alpha.32
2026-12-20

What plugins need to show records another way. Nothing to do when you upgrade.

- `admin.Rows` reads a resource's records for a plugin as the user sees them in its list: roles, `Can`, `Query`, tenancy and hidden columns apply. `admin.AboutResource` names a resource and its form. See [Plugins](/docs/plugins/#reading-a-resource-s-records).
- A plugin's script gets `request`, `navigate`, `notify` and `path` from `window.Admin`. See [Custom components](/docs/custom-components/).
- A deleted record's page leads back to its list, also in a tab of its own.

## admin/v0.1.0-alpha.31
2026-12-20

What a first-time install found, fixed. Nothing to do when you upgrade.

- The homepage's steps create your first account and start the app; the demo app's steps work from a fresh clone everywhere; the [Quick start](/docs/quick-start/) says to restart the app after adding a resource.
- A profile's new email has to be in `ADMIN_EMAILS` too, so no one locks themselves out of the panel.
- A wrong address, a page your role does not have, and a deleted record each say so, with the way back. A refused delete says why in its dialog; a bulk action names the records it does not apply to.
- Long text with emoji is no longer cut in the browser. `--sqlite` moves `.env.example` too.

## plugins/backup/v0.1.0-alpha.6
2026-12-20 security

- The database's password reaches `pg_dump` and `mysqldump` in a temporary file only the app's user can read, not in the environment, which some systems show to other users.
- Two backups started in the same second no longer write over each other.

## admin/v0.1.0-alpha.30
2026-12-20

Your first account in one command. Nothing to do when you upgrade.

- The installer writes `admin:make-user` into your app: `go run . admin:make-user` creates a user and adds the email to `ADMIN_EMAILS`, asking only for what its `--name`, `--email` and `--password` leave out, so an AI agent can run it too.
- `--migrate` runs `migrate` when the installer is done, and the installer ends with the panel's address and the steps left. See [Installation](/docs/installation/).
- [Help and services](/docs/help/): where to ask, how to report a problem, and how to work with us on your panel.

## admin/v0.1.0-alpha.29
2026-12-20 security action

Sign-in limits that hold under parallel requests, an installer for a computer without PostgreSQL, and the new-record form at `/create`. Links of your own to `/new`, and scripts that post an empty body to the panel's API, need a change: see [Upgrading](/docs/upgrading/).

- Wrong passwords from one address, and two-factor codes per day, are counted before they are checked, also when sent together. Changing a password ends any reset link first; an impersonation counts as having shown a code only when its starter did.
- `go run …/admin/cmd/install --sqlite` moves a new app to a SQLite file, and the installer says when PostgreSQL does not answer. The docs install in two steps, which careful AI agents accept.
- The new-record form is at `/create`, as in Laravel. Focus rings, dialogs and menus work for keyboard and screen readers.
- Export writes a time at midnight UTC as a time; phone photos get upright thumbnails. `column.Money(...).Whole()`, `admin.CreateDashboard`.
- The demos: real work for the full demo's plugins, car drawings by body style, clearer wording.

## admin/v0.1.0-alpha.28
2026-12-20

What a first look at the demos found, fixed, and a quick start. Nothing to do when you upgrade.

- A [Quick start](/docs/quick-start/): a complete CRUD on one page, every file whole, to copy or to give to your AI agent.
- Record pickers work from the keyboard. A `Searchable()` BelongsTo column finds a record by its related record's name: a reservation by its guest.
- Actions can have an [icon](/docs/actions/). The search tells records of one name apart. Lists work on a phone, with a search button in the top bar.
- A list's total always agrees with its rows, and a record made a moment ago reads "now".
- On your own machine, a sign-in refused while `ADMIN_EMAILS` is empty says why.

## admin/v0.1.0-alpha.27
2026-12-19

The history says which changes are yours. Nothing to do when you upgrade, unless a page form has a Media field.

- The [history](/docs/detail-and-relations/#history) writes "(you)" after your own changes.
- A Media field on a [page form](/docs/pages-and-settings/) stops the app at startup, as the docs said; it never saved its files. [Upgrading](/docs/upgrading/) has the line.
- Dashboards send their date range to the database as query arguments.

## admin/v0.1.0-alpha.26
2026-12-18

The docs come with the panel, and a page form can pick a record. Nothing to do when you upgrade.

- The panel's module carries its docs in `docs/`, one Markdown file a page, for the installed version, so you and your AI agent can read them offline. The [agent skill](/docs/ai-agents/) sends agents there first.
- A [page form](/docs/pages-and-settings/) can pick a record with `field.BelongsTo`: "add stock to a product". The picker offers what the user may see.

## admin/v0.1.0-alpha.25
2026-12-18

A small release. Nothing to do when you upgrade.

- An action can be offered [only where it applies](/docs/actions/#only-where-it-applies): "Check in" for a stay still to come, "Publish" for a draft. The server refuses it elsewhere too.
- Fixed: on a phone, a dashboard widget wider than the screen pushed the page past its edge. It scrolls inside its card.
- The hourly clean-up of unused uploads runs at seventeen past the hour, apart from an app's own hourly tasks.

## admin/v0.1.0-alpha.24
2026-12-18

Fixes for phones and long forms, and new ways for actions and charts. Nothing to do when you upgrade.

- Fixed: an [action's](/docs/actions/) form taller than the window could not be scrolled, so its button was out of reach.
- Fixed: on a phone there was no way to change the [tenant](/docs/tenancy/), and a row's menu was off the screen. Both are in reach now.
- A [chart](/docs/dashboard/#several-series) can compare several series: this year and last, or one shop beside another.
- An action's form can [start from the record](/docs/actions/#starting-from-the-record) it runs on, and [a link](/docs/actions/#a-link-that-opens-the-form) can open one filled in.
- A handler can refuse one field of its form, with the words under that field.
- The menu's [icons](/docs/resources/#icons) are listed, with ten new ones, and `admin:doctor` warns of a name that is not there.

## admin/v0.1.0-alpha.23
2026-12-17

A small release. Nothing to do when you upgrade.

- A [dashboard](/docs/user-dashboards/) number whose comparison with the days before fails says why in the log. It lost its percentage without a word.
- The interface is built with newer tools and icons. It looks and works as before.

## plugins/backup/v0.1.0-alpha.5
2026-12-17

- Fixed: each backup the disk refused, such as on a full disk, left a little work hanging in memory until the app restarted.

## admin/v0.1.0-alpha.22
2026-12-17 security action

A security release. Please update, first of all if a resource's `Query` holds an OR.

- **An OR in `Query` could make the panel take another record.** Opening, saving or deleting one record could reach a different one, and under Tenancy a list could show another tenant's rows. What `Query` adds is now kept [on its own](/docs/resources/#query-which-rows-a-user-sees). A `Query` without an OR was not affected.
- **What `VisibleTo` hides stays hidden** as a label in other resources, as a name in the activity log, and in a list's order.
- **Demo accounts** can no longer be changed by a visitor through the app's own users page.
- Uploads sent at the same moment share the daily quota, and the hourly clean-up works until none is left.
- The activity log holds changes to settings, profiles and two-factor sign-in, and goes back in time without page numbers.
- Fixed: an edit form opened while someone else saved the record could undo their change without asking.
- Fixed: amounts in Excel exports show their currency's own number of decimals.
- **Check your forms** if a `VisibleWhen` field looks at another one: it is now hidden along with it. [Upgrading](/docs/upgrading/#things-only-you-can-check).

## plugins/impersonate/v0.1.0-alpha.4
2026-12-17

- **The activity log names who is really behind a change** made while signed in as another user: `Ada Admin → Cem Customer`. [How it works](/docs/impersonation/#how-it-works).

## admin/v0.1.0-alpha.21
2026-12-16

- **A form keeps what you typed when your session has ended.** Save went to the sign-in page, and the form could be lost. It now stays, and shows why it was not saved.
- The settings and profile pages ask before unsaved changes are left.
- Fixed: a row's "⋯" menu could close as it opened.
- A dashboard whose numbers did not load says so, with a button to try again.

## admin/v0.1.0-alpha.20
2026-12-16 security action

The panel runs on Laravel for Go v0.4.0.

- **Updating moves your app to Laravel for Go v0.4.0.** Your own code may need a few renames, such as `WhereHas` to `HasWhere`: read its [upgrade guide](https://github.com/laravel/go-framework/blob/v0.4.0/docs/upgrade.md#v0-4-0) first.
- v0.4.0 closes several ways a crafted request could use up the server's memory.
- Nothing else changed in the panel. To stay on v0.3.0 for now, stay on alpha.19.

## plugins/impersonate/v0.1.0-alpha.3
2026-12-16

- **A listener can tell an impersonation from a real sign-in**, so an app that mails "new sign-in" does not mail a customer when an admin signs in as them. [How](/docs/impersonation/#sign-in-listeners).

## admin/v0.1.0-alpha.19
2026-12-16 action

Large tables are much faster, most of all on PostgreSQL.

- **PostgreSQL: add an index that starts with the sort column.** Our earlier advice did not suit PostgreSQL, which sorted the whole table for every page. On a million rows, page 1 went from 338 ms to 10 ms with its count cached. [Which index to add](/docs/performance/#postgresql).
- A search that finds little no longer reads the whole table in the list's order.
- A list's totals are computed in one query.
- Fixed on PostgreSQL 18: deleting a record still in use says so, where it was a server error.

## admin/v0.1.0-alpha.18
2026-12-16 security

- **The limits on passwords and two-factor codes hold for tries sent at the same moment.** They held for one try after another, but not for many sent together.
- One address gets at most 60 sign-in tries a minute.
- Fixed: a very long import cell in a relation column was a server error on SQLite.

## plugins/backup/v0.1.0-alpha.4
2026-12-16 action

- **The restore steps we gave were wrong: replace them if you keep a copy.** The backups themselves are fine. On SQLite, delete the old `-wal` and `-shm` files too; on PostgreSQL, add `--if-exists`. [The right steps](/docs/backups/).

## admin/v0.1.0-alpha.17
2026-12-16 action

Limits and safer saves, from an outside review of the code.

- Making thumbnails takes far less memory, and photos up to about 50 megapixels now get them.
- Searches and filtered lists are limited to 120 a minute for each user and address.
- Fixed: a profile save is all or nothing, and an import tells every error.
- **Before upgrading:** `Config.Settings` refuses a Media, password or shared tags field when the app starts. None of them could be used from a setting.

## plugins/impersonate/v0.1.0-alpha.2
2026-12-16 security

- **A new password ends the impersonations that user had started.** A stolen session could outlive a password reset that way.
- New: `While` ends an impersonation when the person who started it loses the right to it.

## plugins/backup/v0.1.0-alpha.3
2026-12-16 security

- **The PostgreSQL password stays off the command line,** where every user of the server could read it while a backup ran.

## admin/v0.1.0-alpha.16
2026-12-15

Better starting code.

- The generator turns a typed status into a badge, a Select and a filter, shows an integer price as money, and fills a slug from the name.
- Deleting a record still in use says that other records use it.
- The roles page names every right in words.
- Fixed: a long menu squeezed its first links.

## admin/v0.1.0-alpha.15
2026-12-15

- **Fixed: the search box lost text while a search was starting.** "french press" could become "frenchpress" and find nothing.
- Edge shows one eye, not two, in the password field.

## admin/v0.1.0-alpha.14
2026-12-15 action

- **Fixed: a search in a translated field** matched the stored JSON. It now matches the text of each language. Thanks to [@OpenDeernet](https://github.com/OpenDeernet), whose first contribution this is.
- New: [a plugin starter](https://github.com/tungstengo/tungsten/tree/main/examples/plugin-starter) to copy and rename.
- `admin:doctor` checks `Unique` rules and pivot tables.
- **Before upgrading:** a typo in `DefaultSort`, `Search`, a slug's source or a count widget now stops the app at startup, with the name to fix.

## plugins/queue/v0.1.0-alpha.3
2026-12-15 security

- **With roles on, the Queue page is the super role's again,** as its docs say. It had let every role in.

## plugins/health/v0.1.0-alpha.3
2026-12-15 security

- **With roles on, the System health page is the super role's again,** as its docs say. It had let every role in.

## plugins/backup/v0.1.0-alpha.2
2026-12-14

- On a public demo, the shared accounts see the backups listed but cannot download them.

## admin/v0.1.0-alpha.13
2026-12-14 action

- On a public demo, visitors cannot change the shared accounts.
- [A second live demo](https://full.tungstengo.com/admin) with roles, dashboards and all five official plugins.
- **Before upgrading:** a column or field the model lacks now stops the app at startup, with the name to fix. It used to show empty, or fail on save.

## admin/v0.1.0-alpha.12
2026-12-14

- **A save no longer costs every user a full count.** With 100 people working on a table of a million rows, the panel went from 46 to 382 operations a second.
- New: `admin:doctor` checks the panel against your database after a deploy.
- The menu no longer loads the dashboard's queries.
- Fixed: changing your password signed you out of the browser you changed it in.

## admin/v0.1.0-alpha.11
2026-12-13 action

Made for building the panel with an AI agent.

- The agent skill covers every field, column and setting, and a test keeps it true. [Building with AI agents](/docs/ai-agents/).
- [llms.txt](https://tungstengo.com/llms.txt) lists every docs page for agents.
- **Before upgrading:** a relation to a resource that is not registered, or a filter on a missing column, now stops the app at startup.

## admin/v0.1.0-alpha.10
2026-12-13

- An admin who signed in as a user the panel refuses has a way back to their own account.
- The installer picks a menu icon for each resource.

## plugins/health/v0.1.0-alpha.2
2026-12-13

- New: `Skip` leaves out checks an app has no use for.

## admin/v0.1.0-alpha.9
2026-12-13

- Fixed: models with embedded structs, such as a money type, map to the right columns.
- Every night the tests run against the newest Laravel for Go and Go.

## admin/v0.1.0-alpha.8
2026-12-13

- New: `widget.Count` and `widget.CountPerDay` count what the user's own list shows.
- A stranger filling an account's count of wrong passwords no longer locks out its owner's browser.
- Faint text meets WCAG AA contrast in every built-in theme.
- `Config.ImageSources` limits where images may load from.

## plugins/impersonate/v0.1.0-alpha.1
2026-12-12

- **The first release of [impersonation](/docs/impersonation/):** "Sign in as" a user, with a banner to come back.

## plugins/backup/v0.1.0-alpha.1
2026-12-12

- **The first release of [backups](/docs/backups/):** the database every day and on demand, the last seven kept, listed to download.

## plugins/logs/v0.1.0-alpha.1
2026-12-12

- **The first release of the [log viewer](/docs/log-viewer/):** the app's warnings and errors, searchable, kept for 14 days.

## plugins/health/v0.1.0-alpha.1
2026-12-12

- **The first release of [system health](/docs/system-health/):** the database, cache, disk, queue, scheduler and settings on one page.

## plugins/queue/v0.1.0-alpha.2
2026-12-12

- Needs the panel's alpha.7. Nothing else changed.

## admin/v0.1.0-alpha.7
2026-12-12

- An action or a page's form can send the browser on with `action.Redirect`.
- A plugin can put a banner above every page.
- Fixed: a Media field without a disk failed on upload. It uses the `public` disk.

## plugins/queue/v0.1.0-alpha.1
2026-12-12

- **The first official plugin, the [queue monitor](/docs/queue-monitor/):** waiting and failed jobs with Retry, and each scheduled task's runs.

## admin/v0.1.0-alpha.6
2026-12-12

- A plugin can add event listeners, scheduled tasks, commands and jobs to the app.

## admin/v0.1.0-alpha.5
2026-12-12 security action

- **Uploads no save used are deleted after a day,** and a user may upload 500 MB a day.
- Exports, imports and dashboards have rate limits.
- **When upgrading:** run `migrate`, and run Laravel's scheduler so the clean-up happens.

## admin/v0.1.0-alpha.4
2026-12-12 security

- **The panel checks the CSRF token on every write itself,** whatever the app's own middleware does.
- Wrong passwords are limited for each address and each account too.
- A click on a picture on a record's page opens it large.

## admin/v0.1.0-alpha.3
2026-12-11 security action

Fixes from a second security review.

- Lists and the dashboard clean rich text, and a notification's link must be safe to open.
- **Before upgrading:** the profile page refuses ids, timestamps and file fields, and an action's form refuses uploads. An app that had one does not start until it is removed.

## admin/v0.1.0-alpha.2
2026-12-11 security action

Fixes from a first security review.

- A File field takes only the record's own files and what its user uploaded for it.
- **When upgrading, if you use roles and widgets:** add `VisibleTo` to each widget, or only the super role sees it.

## admin/v0.1.0-alpha.1
2026-12-11

**The first public alpha.** Lists, forms, filters, actions, relations, roles, two-factor sign-in, tenancy, dashboards, a media library, translations, themes, import and export, and an activity log, on SQLite, PostgreSQL and MySQL.
