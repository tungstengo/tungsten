# Changelog

Tungsten follows [semantic versioning](https://semver.org). Until 1.0 a minor release (0.x) may change the public API; every such change is listed here under **Changed** with what to write instead. Database migrations are forward-only and never renamed, so upgrading never loses data: run `migrate` after updating.

Newest first, one part for each release: `admin/v…` is the panel, `plugins/<name>/v…` an official plugin. [tungstengo.com/changelog](https://tungstengo.com/changelog/) has the short version, and [Upgrading](https://tungstengo.com/docs/upgrading/) gathers what an app has to do to move to a newer release.

## Unreleased

**Changed**

- The activity log names the record that a form chose in a `BelongsTo`, as it does for an action and a `BelongsToMany`: a record's history read "Category: 1 → 2" and now reads "Category: Food → Books". A reader who may not see the related record gets its number, `#2`. `/api/activity` gives that text where it gave the bare id; listeners of `RecordChanged` still get the id. Entries logged before keep their numbers

**Fixed**

- The page for a new password says that its link no longer works on the Laravel for Go after v0.7.0 too. That version refuses such a link with an error of its own, and the page showed the form, which failed only once a password was typed
- Docs: what a release candidate promises, `AddLabel` for a Repeater's button, and `admin.PassedTwoFactor`

## admin/v0.1.0-alpha.60 (2027-01-02)

Each rule of a form is now tested in every form of the panel, which found most of these. No public name changed.

**Changed**

- The app stops at startup for two things that a form showed and did not save: a `Translatable` field in a `Repeater`, whose text was lost or came back as the JSON it is stored in, and `OnlyOnEdit` on a field of an action's or a page's form, the settings or a `Repeater`, or `OnlyOnCreate` in the profile. [Upgrading](https://tungstengo.com/docs/upgrading/) says what to write instead

**Fixed**

- On a page of your own, the list of a Select or BelongsTo in a form opens past the bottom of the form's card. The card cut it off, so a form with one field showed a choice or two. Thanks to @andrew-southwell ([#18](https://github.com/tungstengo/tungsten/pull/18))
- A `BelongsTo` among the settings or in the profile offers its records. Its list could not be loaded, so nothing could be picked
- An action's form that is refused or fails as a whole stays open, says why at its top, and keeps what was typed. It closed, and all of it was gone
- A page's form, the settings and the profile go to the first field that was refused, as a record's form does, and a page's form that fails as a whole scrolls to where it says so. In a long form nothing seemed to have happened
- The form of an action and of a page, and the window for a related record, have the switch for the language of their `Translatable` fields. Only the language the panel was in could be written

## admin/v0.1.0-alpha.59 (2027-01-01)

A review of the whole panel found these. No public name changed.

**Changed**

- `RecordChanged`: a listener that panics no longer fails the write, which was saved by then, as one that returns an error never did. The panel logs it. [Events](https://tungstengo.com/docs/events/#listening) now says that the first listener to fail keeps those after it from hearing of the change, and what to do about it

**Fixed**

- What is typed while a record is being saved stays in the form, which stays open and says that it is not saved yet. The form closed with "Saved." and it was gone. The pencil on a record's page does the same
- The pencil on a record's page shows an error and **Try again** when the record cannot be read. It opened empty, and a save wrote that over the value without asking whether someone else had changed it
- A banner that panics is left out and logged. It took the whole panel down with it
- The Roles page, a page's form and an action's form ask before they are left with something unsaved
- An import's error names the line that a spreadsheet shows. Empty lines, and cells of several lines, put it out
- The window for a related record closes when the record cannot be loaded, and from a later step of its form
- A list's switches, editable cells and row menus wait while the next page, search or sort is on its way, as its ticks do
- The first save of the settings no longer puts a default over what someone else saved at the same moment
- On MySQL, of two saves of the roles at the same moment one could be answered with a server error. It is told that the roles have changed
- Docs: `admin.Rows` and `admin.Totals` take days and months in the time zone that the request names, and in the app's only without one

## plugins/backup/v0.1.0-alpha.12 (2027-01-01)

- The steps to restore a SQLite backup, on the Backups page and in the docs, had you delete the database before you knew that the backup opens. They now have you unzip and check it first, and keep the old files until the app runs: [Restoring](https://tungstengo.com/docs/backups/#restoring). Nothing else changed

## admin/v0.1.0-alpha.58 (2027-01-01)

Another search for faults, through the settings, the roles, imports and events, found these. No public name changed.

**Changed**

- `RecordChanged` gives a value as the model holds it. A `BelongsTo` was a text after a create, a number before an update and a text after it, and a name from an action's form; now it is the id everywhere: [Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check) says what to look at in a listener
- The app stops at startup for a `Translatable` field of the settings, the profile or an action's or a page's form without `Config.ContentLocales`, which was stored empty, and for a Profile field that is no column of the user's model, with which no profile could be saved

**Fixed**

- A `Translatable` field on the settings page and in the profile opens with its text and a switch for the language. It opened with the stored JSON, and a save put that into the text
- A Roles page that was left open no longer gives back a right someone took away meanwhile: its save is refused, and it shows the roles as they are
- A list can be read in a low window, such as a phone on its side or a page at 200%. The lines above it left it no height
- An import has ten minutes. One of more than 30 seconds answered with an error, also when its records were saved by then, and the activity log and the listeners missed part of those

## admin/v0.1.0-alpha.57 (2027-01-01)

A search through the browser side of the panel, the installer and the resource generator found these. No public name changed.

**Fixed**

- Rows cannot be ticked while the next page, search or sort of a list is on its way. An action run on them, Delete included, met records of a page that was gone
- An amount typed into a list as "1.000" is shown as it was saved. The cell showed one cent, and the next click on it and away saved that cent: [Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check) says where to look
- Changing the tenant, signing out and the way back from "signed in as" ask about an unsaved form first. A form that stayed open was saved into the other tenant
- Enter in a BelongsToMany picker and in the search (Ctrl K) waits for the answer to what you typed. It took the first of the list before
- Lists: a filter's impossible date, such as the year 20266, no longer leaves a blank page, a refused switch or cell puts back its own value only, and the column a list is sorted by from the start turns round on every click
- Records and forms: no pencil on a field whose `VisibleWhen` does not hold, a stored `CheckboxList` option that is no longer offered can be unticked, a first column of several pictures shows them all, a negative amount can be edited in an Arabic panel, and a `Slug` keeps letters such as ß, æ and ø, as ss, ae and o
- Signing in, turning on two-factor sign-in and the search say what went wrong when the server is not reached or refuses
- The installer and `admin:resource` write code that compiles for more models, and read the columns of a struct that the model embeds. `--sqlite` leaves an app alone that has a database already, and `admin:make-user` adds an address before a note in `ADMIN_EMAILS`, not into it: [an installed app keeps its copy of the command](https://tungstengo.com/docs/upgrading/#a-note-after-admin-emails)

## admin/v0.1.0-alpha.56 (2026-12-31)

A last search for faults before 0.1, on SQLite, PostgreSQL and MySQL, found these. No public name changed.

**Fixed**

- On MySQL, records whose `id` is a text, such as a UUID, are in their list again, in a search and in an export: the list counted them and showed none. Their BelongsToMany links are shown too. The form left them empty, and a link picked again was added a second time. Such doubles stay in your pivot table: [Upgrading](https://tungstengo.com/docs/upgrading/#links-added-twice-on-mysql) says how to find them and take them out
- On PostgreSQL, a dashboard's chart by a column's values shows the largest groups. Those without a sum stood first, and twelve of them left no place for the others
- A Number in an action's form or a Repeater takes 12.5 when a whole-number column of the model has the same name. It was refused as no whole number, though it is not written to that column
- A Profile with a Select or a Radio over a yes-or-no column saves. It was a server error
- Charts by day have every day once and end today where the clocks go forward at midnight, as in Egypt, Lebanon, Chile and Cuba. For days after the change, today was missing or a day stood twice
- A user can switch to a tenant whose id is a number from 1,000,000 on. They were told that they do not belong to it
- A search result whose first text is empty shows the next one, or the record's number, instead of an empty line

## plugins/queue/v0.1.0-alpha.8 (2026-12-31)

**Fixed**

- On PostgreSQL, a scheduled task that failed with an error that is not plain text, one with a zero byte or bytes that are not UTF-8, is on the page. The run was not recorded
- Needs the panel from `v0.1.0-alpha.45` on, and Laravel for Go v0.7.0.

## plugins/calendar/v0.1.0-alpha.11 (2026-12-31)

**Fixed**

- A record whose title is empty is on the calendar as "Visits #12", as one without a title column is. It was a bar without a word
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## admin/v0.1.0-alpha.55 (2026-12-31)

A small release on the way to 0.1: three faults that a last reading of the code found, and what a first reader of the docs would have tripped over.

**Fixed**

- A user cannot make a change of their own look like somebody else's in the activity log. The log writes "Bo → Ada" for what Bo did signed in as Ada, and took a user who had given themselves such a name for that. An arrow in a user's own name is now logged as `-`; entries that are there stay as they are
- One unused upload that cannot be deleted, such as one on a disk the app no longer has, does not keep the hourly clean-up from the ones after it. The run still fails, and says how many it left and why the first
- A signed-out program that asks for JSON first but takes other answers too, as axios does, is told in JSON to sign in, also on a page's address. It got the sign-in page
- [Upgrading](https://tungstengo.com/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-6-0) says that an app coming from alpha.46 or before signs everyone out once

## plugins/impersonate/v0.1.0-alpha.9 (2026-12-31)

- The way back to your own account answers a program that asks for JSON first but takes other answers too, as axios does, in JSON. It got a redirect
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## plugins/queue/v0.1.0-alpha.7 (2026-12-31)

**Changed**

- `queuepanel.FailedJob`, `FailedJobs`, `TaskRun`, `TaskRuns` and `Keep`, which only the plugin itself used, are no longer public. Setting it up is unchanged. Code of yours that read the plugin's tables with one of them needs a struct of its own
- Needs the panel from `v0.1.0-alpha.45` on, and Laravel for Go v0.7.0.

## plugins/logs/v0.1.0-alpha.6 (2026-12-31)

**Changed**

- `logs.Entry` and `Entries`, which only the plugin itself used, are no longer public. Setting it up is unchanged, `logs.New().Keep(...)` included. Code of yours that read the plugin's table with one of them needs a struct of its own
- Needs the panel from `v0.1.0-alpha.45` on, and Laravel for Go v0.7.0.

## plugins/mcp/v0.1.0-alpha.7 (2026-12-31)

**Changed**

- `mcp.Key`, which only the plugin itself used, is no longer public. Setting it up is unchanged. Code of yours that read the plugin's table with it needs a struct of its own
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## admin/v0.1.0-alpha.54 (2026-12-30)

This release closes what a search of the whole panel for faults and weaknesses found: records that could not be saved, imports that left rows out, and values that reached someone who may not see them.

**Added**

- `admin.Translations(value, "en")` gives the languages a Translatable value has a text in, with their texts, so an app's own code can tell that a translation is missing. `admin.Translation` falls back to another language and does not say so

**Fixed**

- The activity log keeps the values that only a form shows from those who may not edit the record when it is in the trash too: there it asked the resource as a whole, not the record, so a `Can` that decides by the record did not hold
- The suggestions of a shared pool of tags are for who sees the tags. Where only the form shows them, someone who may view the records but not use the form could ask for their names by hand
- A record that holds a whole number longer than a browser keeps (past 9,007,199,254,740,991, such as another system's id) is saved from its form again, with the number as it was. Since alpha.50 no change to such a record could be saved
- A new record is saved without a picture. A Media field left empty in the form was refused with "This file path is not allowed"
- A text that starts with a quote and then a sign, such as `'-5` or `'@ada`, is read back from an exported CSV as it was. Since alpha.50 an import took somebody's own quote for the mark an export puts before a formula, and the text was saved without it
- The pencil of a Media field on a record's page waits for its upload: Save was open meanwhile, and the picture was left out without a word
- When a second file is picked while the first is still being uploaded, the second one counts, whichever arrives first
- What is typed in the settings while a save is on its way stays, and still has to be saved. A changed password, and the current one, leave their boxes on the profile page
- The System health page shows the whole reason of a failed check, and a stat on the dashboard its whole small text; both ended in three dots
- A HEIC or a TIFF in a Media field is listed as a file. It stood in the form as a broken picture, and since alpha.53 on the record's page too
- What an app refuses with `action.Invalid` on a `Hidden` field is told to the user, as a message about the whole form. An action's form stayed open without a word since alpha.52; a record's form, and a `Hidden` field in a Repeater, never said why
- The generator leaves out every column that the model keeps out of its JSON (`json:"-"`), as the docs say, but the password a user signs in with (`password`, `password_hash` or `hashed_password`), which only the form asks for. Alpha.50 left out the others, but none with "password" in its name, such as `old_password_hash` or `password_changed_at`: it still came into the form, and a date into the list. If you generated a resource with alpha.53 or before, look for such a line ([Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check))
- Rows chosen in a list are let go when the number of rows per page changes, as they are on another page. They stayed chosen out of sight, so a Delete from the bar took records that were no longer on the screen
- A list whose last page was emptied, by deleting what was on it or by an old link, shows the last page it still has. It said that there was nothing, with no way back but the address
- An exported CSV is read back where a list's cell holds a name with a comma. A BelongsToMany record or a CheckboxList option called "Tea, coffee" came back as two names that nothing is called, and the file was refused. An export now writes such a name in quotes, in CSV and Excel, and an import takes names in quotes
- An import knows a column by its heading in the list too, where that is not what the form calls the field. Such a column of an exported file was ignored, and where the field is required every row was refused
- An import that names its BelongsTo records by id reads the whole file. Each id counted as a name that matches no record: after a thousand rows the rest was left out, and the import said that it had succeeded. If you imported a file of more than 1,000 rows by id, compare the number of records with the file
- A record is saved from its form again when it holds what nobody could choose for it now: a related record that is in the trash or hidden from the user, or an option that is no longer offered. A field the user did not change stays as it is; it was refused, and no other change to the record could be saved. An API client that does not send `_changed` is held to every field it sends, as before
- An impersonation goes on after the user's own two-factor code is entered. The code ended it without a word: the log named the user alone, the banner and the way back were gone, and a new password of whoever started it no longer closed it
- A picture that is millions of pixels wide and a few high keeps to the memory that pictures may take. A file of a few KB took about 1 GB; it is now stored without its small copies, as other pictures too large to decode are
- Rich text of a megabyte or more with many links in it is checked in a moment. An import with such a cell kept the server busy for up to a quarter of a minute
- A file of a `Private()` or a `Media` field goes in one record, also when two are saved with it at the same moment. Both had it: who could no longer see the one still opened the file from the other, and deleting one took the file from both
- The profile page opens for a user of several tenants whichever one they work in, where the users have the tenant's column. It was "Not Found" in every tenant but the one of the user's own row
- With `IdleTimeout` on, a remember-me cookie from your app's own sign-in does not open the panel with a two-factor code either. Who went to the sign-in page rather than to the panel was asked for the code alone, however long they had been away
- Signing out while signed in as someone else ends that browser's session only. The user was signed out of their own devices too, where a remember-me cookie kept them signed in
- The page that asks for a two-factor code has the banner with **Back to my account**. An admin who signed in as a user with two-factor on, and has no code of theirs, had no way back there but to sign out
- Taking the email off one's own profile asks for the current password, as changing it does. Only a profile whose email field is not `Required` is concerned; the one the panel makes by itself requires it
- Two-factor sign-in that is turned on twice at the same moment, as by a double click, shows recovery codes once. Each answer showed its own, and those of all but one never worked
- A CheckboxList stores the option that was ticked where another option is called what this one's value is, such as floors with the values 1, 2, 3 and the names 2, 3, 4. It stored the other one
- A record is deleted, put in the trash, restored or deleted for good as the one that `Can` was asked about. A draft that someone published in that moment was deleted although `Can` keeps what is published
- A number on a user's dashboard that was below zero before shows its change the right way round. From -1,000 to +40 stood there as a fall
- A time in the hour that comes twice, when the clock is set back in autumn, is the same time after an export and an import. One of the two came back an hour off
- The check of a plugin that is no longer registered does not run when the app is started again in the same process, as in tests

## plugins/backup/v0.1.0-alpha.11 (2026-12-30)

- The backups plugin signs in with the password the app itself uses. Where `cfg.Database.Password` gives each connection its own, such as a short-lived token, every backup failed: the plugin knew only the one in the address. With MySQL's client, a server that takes such a token as it is needs `enable-cleartext-plugin` and `ssl-mode` in an option file: see [How a backup is made](https://tungstengo.com/docs/backups/#how-a-backup-is-made)
- A `PGPASSWORD` of something else on the server no longer gets in a backup's way. Since alpha.6 `pg_dump` tried it instead of the app's password, and the backup failed
- A backup never asks for a password in the terminal: one that `pg_dump` could not sign in for waited there without end
- Two more ways a database password could still reach the dump tool are closed: in an address among others, or written another way, in the environment, and as an `sslpassword` on the command line. An `sslpassword` beside a PostgreSQL service of your own is now refused: it belongs in the service's file
- The backups plugin deletes, counts and lists only its own files. Another `.gz` file in `backups/` was deleted as if it were an old backup, or took the place of one, and the backup just made was deleted. If you keep other files there, look whether they are still there
- A MySQL backup takes the database the app uses where the address says `localhost`. On Linux and macOS `mysqldump` went through a Unix socket then and ignored the port: with a second MySQL server on the machine, the backup could be that one's. If yours runs so, look into a backup
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## plugins/logs/v0.1.0-alpha.5 (2026-12-30)

- The log viewer keeps a struct that is logged as a field as its JSON, so without what it leaves out there, such as the password hash of a model (`json:"-"`). The table held every field of it, also where the app's own JSON log did not. Records that are there already stay as they are until they are deleted, after 14 days unless `Keep` says otherwise: if your app logs its users or other models, look through them
- A log record with a value that JSON has no word for, such as an infinite number, keeps its other fields. It was kept without any
- The log viewer keeps a record of a level above or between the four, such as `slog.LevelError + 4`, under the one it counts as. Neither the Errors tab nor the filter found it
- Needs the panel from `v0.1.0-alpha.45` on, and Laravel for Go v0.7.0.

## plugins/calendar/v0.1.0-alpha.10 (2026-12-30)

- The calendar shows an appointment that falls at midnight UTC, such as 16:00 in Los Angeles, at its time and on its day. It stood there as a whole day, on the wrong one west of Greenwich
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## plugins/queue/v0.1.0-alpha.6 (2026-12-30)

- **Scheduled tasks, last run** on the Queue page shows the run. With `OnOneRunner` and several servers, the server that passed the task over hid that it had failed on the other
- Needs the panel from `v0.1.0-alpha.45` on, and Laravel for Go v0.7.0.

## plugins/mcp/v0.1.0-alpha.6 (2026-12-30)

- An AI assistant that asks for a record by a number past 9,007,199,254,740,991, such as another system's id, gets that one. The number was rounded, and could be another record's
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## admin/v0.1.0-alpha.53 (2026-12-29)

Before 0.1 every page of the docs was read against the code. Where the code did not do what a page says, it does now; where the page was wrong, or left out what a reader has to know, the page is put right.

**Fixed**

- A column hidden with `VisibleTo` in the list is hidden on the record page too when the resource has a `Detail()` that names it without one, and the other way round, as the docs say. If a resource of yours names such a column in both, check who could see it ([Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check))
- `*` in a role's `Grant` is every resource of the app, not the lists of plugins: a role with `*:view` could read the app's log and its failed jobs, which the docs call closed until you tick them. A plugin's list is granted by its name, `logs:view`, or on the Roles page. A matrix that is there already stays as it is: look at it on the Roles page ([Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check))
- An AVIF picture in the media library has an address in `Thumb` and `Preview`: the upload took it as a picture, and the library as an unknown file. One saved before is known after it is uploaded again
- `admin.AboutResource` names only the fields a user fills in on a new record's form. The headings, tabs and steps came as empty names, and read-only fields and those of the edit form were there too
- A user who may no longer see what a widget of their dashboard counts still changes the others, and moves it. As long as it was there, every other change to the dashboard's widgets was refused
- A dashboard that could not be made or deleted, and a saved view that could not be deleted, say why. The page stayed as it was, without a word; so did "New dashboard" for a user who has the 50 they may have

**Docs**

- Every page was read against the code, and what was wrong or left out is put right. If you use one of these, look at its page again:
  - [Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check): a SQLite file that the installer left out of `.gitignore`, and secret fields in resources generated with alpha.49 or before
  - [Resources](https://tungstengo.com/docs/resources/): a foreign key made with `CascadeOnDelete()` deletes the records that point to the deleted one along with it
  - [Sign-in and access](https://tungstengo.com/docs/access/): the password reset email needs a running `queue:work`
  - [Parity](https://tungstengo.com/docs/parity/): `migrate:fresh` empties the database it is pointed at, so run it against test copies only

## plugins/backup/v0.1.0-alpha.10 (2026-12-29)

- `pg_dump` and `mysqldump` get the app's environment without what holds the database's password, such as `DATABASE_URL`. The password went to them in a file, as the docs say, and once more in that variable
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## admin/v0.1.0-alpha.52 (2026-12-29)

This release closes faults in the panel's forms, lists and dashboards: a choice that was lost, a button that was missing, a message that was wrong.

**Fixed**

- A `Repeater` works in the settings, the profile, an action's form and a page's form, as the docs say: it was drawn there as a line of text. A `Hidden` field in an action's form no longer shows: its value goes along with the others. Every form draws its fields with the same code now. A `Repeater` there without a `Schema`, or with a field that cannot go in one, stops the app at startup, as in a resource's form
- A form saves again after its `Repeater` was refused as a whole, such as for too few items. The refusal stayed on the list after it was put right, and Save did nothing
- A user who may not open a list's trash saves views of it and sees them. Neither the button nor the saved views showed for them
- A tab, a sort or a filter chosen right after typing in a list's search box stays. The search took it away again a moment later
- A user's dashboard keeps every change made to it in quick succession. Removing two widgets one right after the other brought the first one back, since each save held the widgets as the server had last told them. A change shows at once now
- A widget of a user's dashboard that fails says that it could not be loaded, and the log says why. It told the user that they may not see its records, and the log had nothing. A panic in the app's own `Query` fails that widget alone, not the whole dashboard

## admin/v0.1.0-alpha.51 (2026-12-29)

This release keeps what the user has done: what they typed into a form, the file they picked for it, and the change they made a moment ago.

**Fixed**

- What is typed into a form stays when the panel reads the record again: after the connection was gone for a moment, or when the form opened with what was read before and the newer answer came late. If someone else had saved the record by then, the form began again with their version, and what the user had typed was gone without a word. Now the form tells of the other version on saving, as it did before, and asks which to keep. The settings and profile pages and the pencil on a record's page do the same; the pencil could also write over someone else's change without telling
- A form waits for its files. Save was open while a file was still going up, and Enter saved too: the record was saved without the file, with no word of it. The button now says "Uploading…" and saves once the files are in, and leaving the form meanwhile asks first
- What is on the screen after a change is what is stored, wherever the change was made. A phone number changed in the list was not in the form opened next, and saving that form told the user that someone else had saved the record; a record deleted in its form was missing from the activity for some seconds; a form on an app's own page left the lists as they were. Every write now has the same places read again, and all at once, where a save asked for them one after another
- A chart or a total by day, week, month or year no longer runs until the request gives up, in an app built with a Go before 1.27.5. In a time zone with summer time that Go ends a leap year a day early, and the panel went round 31 December for ever when the day was in what it counted. [Installation](https://tungstengo.com/docs/installation/) now says to build with 1.27.5 or later, as [Production](https://tungstengo.com/docs/production/#build) did
- The panel no longer reads everything on the screen again when the connection comes back, as it does not when the user comes back to its window
- A unique index over two fields of a form, such as one booking per member and class, refuses the two together: "A record with these values already exists.", above the form and beside the line of an import. One of the two was said to be taken, not the same one on every database
- On PostgreSQL and MySQL a value refused by the index on `first_name` is told on that field, not on a field called `name` that comes before it in the form
- On a developer's machine, the hint after a refused sign-in with `ADMIN_EMAILS` empty says that it speaks of the installer's rule. It told an app that lets people in by their role to add an email that its rule does not read

**Documentation**

- [Roles](https://tungstengo.com/docs/roles/#the-first-admin): how the first admin gets the role, and how nobody locks themselves out. [Testing](https://tungstengo.com/docs/testing/): the addresses that restore and delete for good. [Tables](https://tungstengo.com/docs/tables/#editing-in-the-row): which columns can be edited in the row. [Forms](https://tungstengo.com/docs/forms/#a-rule-of-your-own): an example of `Can` that ends in a refusal, and what such a rule means for records that break it already

## admin/v0.1.0-alpha.50 (2026-12-28)

Before 0.1 the whole panel was read and tried once more, looking for places where the form, the server, a file and a dashboard take the same value for different ones, and for values shown to someone the form would not show them to. This release fixes what that turned up.

**If a `field.Money` of your app is in one of these currencies, check its amounts before you update:** AFN, ALL, COP, HUF, IDR, IQD, IRR, KPW, LAK, LBP, MGA, MMK, PKR, SLL, SOS, SYP, YER, and RSD in some browsers. The first fix below says why, and [Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check) how. Euro, dollar, pound, lira and most others are not affected.

**Fixed**

- An amount is worth the same in the form and everywhere else, in every currency. For the ones above, the browser took a different number of decimals than the server: 125000 forint typed in the form were shown right in the list, exported as 1250.00 and missed by the filter; typed as `125,000`, or read from an imported file, they were stored right and shown as a hundred times as much. Both now go by the same list, in which these have two decimals and the dinar of Iraq three; a whole amount in one of them still shows without any, "HUF 125,000"
- `25,000` typed as an amount in dinar, a currency with three decimals, is read as the user's language writes it, as in a `field.Number`: twenty-five thousand in an English or Arabic panel, where it was saved as 25
- A number or chart over a column of days, a `date.Date` or a `DATE` column, counts each day as itself. "Today" on a user's dashboard took in tomorrow's records on SQLite, and east of Greenwich yesterday's on PostgreSQL; west of it the bars of a dashboard, `widget.CountPerDay` and `widget.TableCountPerDay` stood a day early. Columns of times, such as `created_at`, were counted right, and so was the list's filter
- Shared tags that differ only in a sign are tags of their own: C, C++ and C#, .NET and NET. The panel kept the first of them and saved the others as it, without a word; a tag of signs alone, such as an emoji, was dropped. Tags in use stay as they are, and a record whose tag became another one needs it typed again
- `VisibleWhen("kind_id", "")`, shown while the other field is empty, and a condition on one box of a `CheckboxList` work. The form showed the field, and the server saved the record without what was typed there, or without asking for it when it was `Required`. A condition on a list holds when any of its values is one of those named
- A `VisibleWhen` field opens by the value the record will have. A request made by hand could send the other field's value without naming it as changed: that opened the field, and only the field was saved
- The activity log shows the values of a field that is in the form alone, in no column, to those who may update the record, as the form does. Everyone who may view the record could read them
- An exported CSV is read back as it was. An import takes off the mark an export puts before `+90 555 123 45 67` and `-Ada`, which keeps a spreadsheet from running them as formulas; it was saved with the text. `KeyValue` pairs that hold a `;` or a `:` of their own, such as opening hours with a break, are written as they are stored, where they came back as other pairs, and a time keeps its seconds
- A value a unique index refuses is told wherever it is written: in an import with its line, in the profile, an action and a page's form on its field, and when a record is brought back from the trash. Each was a server error, and only a record's own form said it; a page's form now also says that a value is too large for its column
- A number of a million or more is written out, 1250000 and not 1.25e+06, in `in.Values.String` of an action, in an export and in what an AI assistant reads, and a `Repeater`'s days and times are written there as a cell of their own is
- A field with fewer entries than its `MinItems` says how many it takes, in every language, where it said "This value is not valid."; `MaxItems` no longer speaks of rows for tags, ticked boxes and files
- A `filter.NumberRange` takes any number: 2.5 in a column of whole numbers, or more than the column holds, was a server error on PostgreSQL
- A whole number of more than 16 digits, such as another system's id, is refused with the most the field takes. It was saved with other last digits than were typed; keep such an id in a text column
- A `Radio`, a `Select` and a `filter.Select` over a `bool` take `true` and `false` for options, where a save was a server error and the filter found nothing on SQLite, and a `filter.BelongsTo` finds a record by an id that is a text or a UUID
- `Unique` on a `date.Date` holds on SQLite, where the same day could be saved twice
- A `Private` file goes in one record: the user who uploaded it could save it in a second one, and go on opening it once they could no longer see the first
- The installer and `admin:resource` keep a field the model marks `json:"-"` out of the list, the filters and the form, with the line for the form in a comment: a payment key or a bank account no longer lands in a table by a guess. Read the resources you generated before for one
- A related record with a name in several languages is found by any of them in an imported file, where every cell was refused, and a `filter.Text` and the search in a `BelongsTo` column read its languages, as the search box does, not the JSON around them: `en` found every record
- A field in no column that `VisibleTo` hides is also kept out of another resource's tag suggestions and of the lists of related records, as a hidden column is

**Documentation**

- [Roles and tenants](https://tungstengo.com/docs/tenancy/#roles-and-tenants): the super role is the whole panel's, not one tenant's, so do not give it to a team's owner
- What `admin.Setting` returns for each kind of field, how a file's cells are read when a name repeats or a cell is blank, how to delete old activity and notifications, which sign-ins of your own app skip Laravel's two-factor code, and that your app's own pages need `npm run build` once while the panel does not; the installer says the last one too

**Changed**

- `Tab.Spec()`, `TabSpec`, `Relation.Spec()` and `RelationSpec` are gone from the public API, as the other builders' were before: they were the panel's own reading of a tab and a relation. Building one is unchanged

## plugins/calendar/v0.1.0-alpha.9 (2026-12-28)

- A title is written as the list shows its column: 1250.00 and not 125000 for an amount, a badge's label, a day without its midnight
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## plugins/backup/v0.1.0-alpha.9 (2026-12-28)

- The copies made with the button are counted apart from the daily ones: pressing it seven times deleted every daily backup. A copy that broke off with a panic no longer leaves the button refusing new ones until the app restarts
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## admin/v0.1.0-alpha.49 (2026-12-27)

An invoicing app was built on the last release, with customers, VAT, discounts and payments, every amount in an exact number. The sums were right to the last cent; typing and showing the numbers was not.

**If your users type large numbers into a `field.Number`, look for ones a thousand times too small.** The first fix below says why, and [Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check) where to look. `field.Money` was affected only in a currency with three decimals, such as the dinar.

**Fixed**

- A number is read as the user's language writes it. `25.000` typed in a Turkish panel, twenty-five thousand there, was saved as 25 without a word, and `25,000` in an English one as well: in a form, in the list and on the record page. Now each is 25000, and leaving the input shows what was understood. Money fields read it right before too. In an imported file, a column of whole numbers reads `25.000` as twenty-five thousand
- A number range filter takes `1.000.000,50`. It showed the filter as set and listed every record. What is no number at all is now said so under the input
- A value larger than its column holds is refused at its field, with the most it takes: "Must be 9,999,999,999.99 or less." It was a server error that named neither, for a number and for a text, on PostgreSQL and MySQL. An import says it with the line, for every such line of the file. Where the app itself worked the value out, in a model's hook or an action, a sentence says so
- An exact number is shown with every digit it has: 0.0725 read 0.073 and 9999999999.9999 read 10,000,000,000. The total under a list is written to its last cent, where it stopped at tenths (66,704,813.1 for 66,704,813.06), and a dashboard's figures to the cent
- The notice of an edit, a switch or an action that failed had a green check mark; it now has a warning sign

## admin/v0.1.0-alpha.48 (2026-12-27)

For Laravel for Go v0.7.0, which came out on 27 December. Trying it showed a fault of the panel's own as well: an amount in Laravel's exact number, `numeric.Decimal`, could be shown but not saved.

**This moves your app to Laravel for Go v0.7.0.** The panel asks nothing of you for it; [Upgrading](https://tungstengo.com/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-7-0) names four things in your own code to look at.

**Fixed**

- A model field of Laravel's exact number, `numeric.Decimal`, can be written in the panel. A form with one answered with a server error on every save, and so did an edit in the list and an import; only showing it worked. `field.Number` now saves every digit that was typed, `column.Number` writes it in the user's language (`1.250,5` in Turkish, where it showed `1250.5`), the activity log knows that 12.5 is 12.50, the MCP plugin can compare such a column, and `admin:resource` writes a column and a field for one, where it left a comment
- Back from a record puts the keyboard focus on the row it was opened from, where it went to the list's title and the user had to pass the search and the filters again. If the row is gone, deleted or no longer on the filtered list, the title takes it as before

**Changed**

- The panel needs Laravel for Go v0.7.0. The official plugins you have work with it as they are.

## plugins/mcp/v0.1.0-alpha.5 (2026-12-27)

- It answers `401` for the key of a user the app's own finder keeps out, also when the finder says so with an error, as Laravel for Go v0.7.0 writes one: it was a `404`, or a `500` in the log. The key was refused either way
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.7.0.

## admin/v0.1.0-alpha.47 (2026-12-27)

For Laravel for Go v0.6.0, which came out on 26 December. A real wholesaler's back office was also built on the last release, with prices some staff may not see, stock in kilos and invoices; this release fixes what that turned up.

**This moves your app to Laravel for Go v0.6.0.** `m.Proxies` is now `m.TrustedProxies`, and a few models read another table by default: [Upgrading](https://tungstengo.com/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-6-0).

**If a dashboard widget of yours hides itself by failing**, return `auth.Deny(...)` there, or give it a `VisibleTo` ([Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check)).

**Security**

- Laravel for Go v0.6.0 brings a two-factor sign-in of its own. In an app that offers it and has `Config.TwoFactor` as well, a user who had turned on Laravel's alone was let into the panel, and so into the app, with the password only. The panel now asks for Laravel's code. Apps on v0.5.0 are not affected, as it has no such sign-in.

**Fixed**

- Laravel for Go now counts sign-ins as well, five a minute, your app's own form and the panel's together. Over that, the panel says how long to wait; it said that the email or password was wrong.
- The installer and `admin:resource` name a resource after the model's table where the plural is irregular: `people` for `Person`, `children` for `Child`. They wrote `persons`, and the rule that an email is unique then asked a table that does not exist. A resource written before keeps its name; if its `Unique` names a table you do not have, correct it there.
- "Sign in as" and "Back to my account", pressed while a page is still loading, no longer end on the sign-in page. An answer that was still on its way wrote the old session's cookie back. The panel now drops such requests and asks them again; a `GET` a component of yours sends with `Admin.request` may reach your app twice then.
- The number on a list's tab and under the list is written as the one over it: `9,040`, or `9.040` in Turkish. They said `9040`.
- Picking more pictures than a `Media` field or a `File` field with `Multiple` has room for says so until the next pick. The words went away as soon as the ones that fit were uploaded, so the rest seemed lost without a reason.

**Changed**

- The panel and the official plugins need Laravel for Go v0.6.0. An app that names its load balancer writes `m.TrustedProxies` where it had `m.Proxies`, and a few models read another table by default: [Upgrading](https://tungstengo.com/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-6-0).
- A user who turned on Laravel's two-factor sign-in can use the panel without `Config.TwoFactor`: its sign-in asks for the code. They could not get in.
- A dashboard widget whose function fails says "This part could not be loaded." in its place, on a page's `page.Widgets` too. It was left out, so a number could go missing without anyone noticing; the reason was, and is, in the log. A widget that hides itself by failing should return `auth.Deny(...)`, which leaves it out as before, or have a `VisibleTo`.
- `laravel admin:lang` no longer lists a label that a plugin brings a translation of. The official plugins bring theirs, in their releases of the same day.
- The docs have a page on [testing your panel](https://tungstengo.com/docs/testing/): the addresses, the answers, and asking both ways, what a user must not see and what they must. Other pages now say what a record's heading is, how a Number takes decimals, and how to build a whole screen of your own.

## plugins/backup/v0.1.0-alpha.8 (2026-12-27)

- In a panel without roles nobody may make or download a backup until the app says who with `backup.New().Can(...)`. Everyone the panel let in could, and a backup is the whole database, password hashes included. The page says what is missing, and the daily backup goes on. To keep it as it was, write `backup.New().Can(admin.Super)`. With roles on, or with a `Can`, nothing changes.
- Its labels, and what it reports, are in the panel's seven languages. They were English unless your app translated the labels, and the reports in any case. A line in your app's `lang` files still wins.
- The page names the disk over the list and says how many backups are kept beside their count, rather than in the line under its title.
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.6.0.

## plugins/impersonate/v0.1.0-alpha.8 (2026-12-27)

- In a panel without roles nobody may sign in as another user until the app says who with `Allow`. To keep it as it was, write `.Allow(func(r *web.Request, _ *models.User) error { return admin.Super(r) })`. With roles on, or with an `Allow`, nothing changes.
- Its labels, and what it reports, are in the panel's seven languages. They were English unless your app translated the labels, and the reports in any case. A line in your app's `lang` files still wins.
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.6.0.

## plugins/health/v0.1.0-alpha.5 (2026-12-27)

- Its labels, and what it reports, are in the panel's seven languages. They were English unless your app translated the labels, and the reports in any case. A line in your app's `lang` files still wins.
- A check's `Detail`, from `health.Run` too, is in the language of the context it is given: the user's in the panel, `APP_LOCALE` in a command or an endpoint of your own. The column "Found" is now "Result".
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.6.0.

## plugins/queue/v0.1.0-alpha.5 (2026-12-27)

- Its labels, and what it reports, are in the panel's seven languages. They were English unless your app translated the labels, and the reports in any case. A line in your app's `lang` files still wins.
- Retrying a failed job that is gone says so to the user, instead of failing.
- Needs the panel from `v0.1.0-alpha.45` on, and Laravel for Go v0.6.0.

## plugins/logs/v0.1.0-alpha.4 (2026-12-27)

- Its labels, and what it reports, are in the panel's seven languages. They were English unless your app translated the labels, and the reports in any case. A line in your app's `lang` files still wins.
- Needs the panel from `v0.1.0-alpha.45` on, and Laravel for Go v0.6.0.

## plugins/calendar/v0.1.0-alpha.8 (2026-12-27)

- Its labels, and what it reports, are in the panel's seven languages. They were English unless your app translated the labels, and the reports in any case. A line in your app's `lang` files still wins.
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.6.0.

## plugins/mcp/v0.1.0-alpha.4 (2026-12-27)

- Its labels, and what it reports, are in the panel's seven languages. They were English unless your app translated the labels, and the reports in any case. A line in your app's `lang` files still wins.
- Needs the panel from `v0.1.0-alpha.44` on, and Laravel for Go v0.6.0.

## plugins/calendar/v0.1.0-alpha.7 (2026-12-25)

- A record whose `Until` column is still empty, such as a repair that is not done, is on the day it starts. It was left out without a word.
- Needs the panel from `v0.1.0-alpha.44` on.

## admin/v0.1.0-alpha.46 (2026-12-25)

Three apps were set up from nothing by the pages of the docs, one of them by an AI agent that had only the text of the page. This release fixes what they ran into.

**If your app keeps what it deletes** (a `DeletedAt` field on the model), run `go run . admin:doctor` after the upgrade: a resource the generator wrote for it before has no trash, so Delete in the panel removes the record for good ([Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check)).

**Fixed**

- The installer and `admin:resource` give a model with a `DeletedAt *time.Time` a trash (`SoftDeletes`). It was left out without a word, so Delete in the panel removed the row for good, and the rows the app had deleted stood in the list. A resource written before keeps what it says: add `SoftDeletes: true` to its `Meta` if the app keeps what it deletes. `admin:doctor` warns of each one without it.
- They know a `date.Date`, Laravel for Go's calendar day: the field gets a date column, a date picker and a filter. It was left out with a comment.
- A `DateRange` filter over a `date.Date` column takes the days it was given on SQLite. It lost its first day and took in the day after its last. PostgreSQL and MySQL were right.
- A relation shown by a time column (`Display("starts_at")`) reads `2026-12-27 09:30 UTC`, and by a day column `2026-12-27`: it was Go's own long form.
- The files the installer writes no longer ask you to list a resource it has listed, name the dollar as a guess, and say what to do with a plain-text `status`.
- The text for an AI agent runs `admin:doctor` too, and the agent skill says how a test writes a range filter and the trash.

**Changed**

- The dashboard's ready-made counts (`widget.Count`, `CountPerDay`, `TableCount`, `TableCountPerDay`) are counted by the database. The app read the date of every row of the last weeks into its memory for them: on a table of 500,000 companies the dashboard now takes 40 MB on top of the running app where it took 90 MB. The numbers are the same.
- Docs: [Performance](https://tungstengo.com/docs/performance/) has the times of a table of a million rows on SQLite, PostgreSQL and MySQL, and says which index the `Sum` and `Avg` of a long list need. On MySQL it takes them from 1.3 s to 0.16 s.
- `golang.org/x/net` is v0.65.0 and `golang.org/x/text` v0.45.0.

## plugins/queue/v0.1.0-alpha.4 (2026-12-25)

- Failed jobs can be deleted, one or many at once, as the docs said. The panel offers Delete on a resource without a form since `v0.1.0-alpha.45`.
- The schedule page shows the last run of every task. A daily one fell off it when others had run often since.
- Needs the panel from `v0.1.0-alpha.45` on.

## plugins/logs/v0.1.0-alpha.3 (2026-12-25)

- Records can be deleted, one or many at once, as the docs said. The panel offers Delete on a resource without a form since `v0.1.0-alpha.45`.
- A record holds what the framework adds to it: the request's id, the command, job or task it came from, and your log context.
- A write that fails is reported to the app's own log once, until one goes well. It was reported every two seconds.
- Needs the panel from `v0.1.0-alpha.45` on.

## plugins/backup/v0.1.0-alpha.7 (2026-12-25)

- **Back up now** goes on beside the page. It was cut off after 30 seconds, so a large database got no backup from the button. The page lists the copy when it is done, and says so when it failed. Scheduled backups were not cut off.
- Needs the panel from `v0.1.0-alpha.44` on.

## plugins/calendar/v0.1.0-alpha.6 (2026-12-25)

- An event near midnight is on its day for a user in another time zone than the server's. It was missing or on the wrong day.
- The page no longer says that there is more when there is not.
- Needs the panel from `v0.1.0-alpha.44` on.

## plugins/health/v0.1.0-alpha.4 (2026-12-25)

- `health.Run` takes a context, `Run(ctx)`, where it took a `*web.Request`: a command or a scheduled task can call it too. An endpoint passes its request, as before, and needs no change.
- A quick query is "under a millisecond", not "0s".
- Needs the panel from `v0.1.0-alpha.44` on.

## plugins/impersonate/v0.1.0-alpha.7 (2026-12-25)

- Works with a panel at the root of its site on `v0.1.0-alpha.45`, where `Registry.Path()` is empty and no longer `/`. Update both together if yours is there; nothing changes for a panel at `/admin`.
- Needs the panel from `v0.1.0-alpha.44` on.

## admin/v0.1.0-alpha.45 (2026-12-25)

Before 0.1, every promise in the docs was tried against the panel, 958 of them. Where one did not hold, the panel now does what the page says, or the page says what the panel does. Some mistakes that used to pass in silence now [stop the app at startup](https://tungstengo.com/docs/upgrading/#mistakes-that-now-stop-the-app), and amount filters [may need a look](https://tungstengo.com/docs/upgrading/#things-only-you-can-check).

**Security**

- A resource whose filter was written under another name, such as `Scope` instead of `Query`, showed every user every record, and one with `Allows` instead of `Can` allowed everything, without a word. The app now stops at startup when a resource has a method that looks like `Query`, `Can` (a `CanEdit` too), `Form`, `Filters`, `Actions`, `Tabs` or `Relations` under another name and none under the right one. A helper of your own that looks like one starts with a small letter, or stands outside the resource.
- On a public demo, a visitor could make an account of their own and sign in with it, past everything a demo account may not do: change a password, download a backup, make an AI key. An account that a demo visitor makes or changes counts as a demo account now, until the app restarts.
- Rich text that something other than the panel had written, with a script in it, reached the profile, the settings and the tables of your own pages as it was stored, where only the panel's Content-Security-Policy stopped the script. It is cleaned there too now, as in lists, record pages and forms.
- The installer's `--sqlite` left the database file out of `.gitignore`, so a first `git add .` could take the accounts and data along. It adds the line now. If you installed that way before, check that `.gitignore` has `/storage/*.sqlite*`.

**Added**

- `admin.RecordChanged` tells of a new password through a reset link too, as the action `password_reset` of `@account`.
- `Deletable` in a resource's `Meta` offers Delete on one without a `Form`, such as a log or the messages a site's visitors send. `Can` and roles are asked as for any delete.

**Changed**

- `filter.NumberRange` over a `Money` column takes amounts, `12.50`, and shows the currency. It took the cents behind them, which nobody types. Saved views and links with such a filter need a look ([Upgrading](https://tungstengo.com/docs/upgrading/#things-only-you-can-check)).
- `MinItems` and `MaxItems` hold for Tags, CheckboxList, KeyValue and BelongsToMany, as the docs said; one or both did nothing outside a Repeater. `MaxItems` may also be more than 500 for Tags and CheckboxList.
- A tab's `WhereNot`, and `!=` in a plugin's `Rows`, keep the rows whose column is empty: "not archived" left out a record that nobody had given a state.
- `Unique` on a `Translatable` field stops the app at startup: it compared all languages together, so it never found two alike. So does a logo or favicon at a plain `http://` address, which no page ever loaded.
- `Path()` in a plugin is empty for a panel at the root of its site, where it was `/`, so `r.Path()+"/r/orders"` is right there too.
- When the cache that keeps the rate limits does not answer, pages and lists open without them and the log says so. The whole panel answered with an error. Sign-ins, exports and imports still wait for it.
- The panel needs Chrome or Edge 123, Safari 17.5 or Firefox 128, all from the middle of 2024: its colours reach the browser as `light-dark()`.
- A long name in a list ends in an ellipsis. It pushed the other columns out of the window.

**Fixed**

- The name in a `BelongsTo` column links to its record, for users who may view that resource, in lists and on record pages. The docs said so, but it was plain text.
- `.Help` on a column showed nowhere. A mark beside the header, on the record's page too, opens it. `.Placeholder` works on Select, BelongsTo, BelongsToMany and Color as well.
- A theme's `--shadow-card`, `--shadow-lift` and `--shadow-pop` changed nothing, so Slate had shadows in place of its hairlines, and the dark mode those of the light one. `color-scheme: dark` on a hook turned only the tokens the theme had set itself: the docs' own dark menu could not be read. A text colour set on `.adm-card` or `.adm-table` is taken too, and Contrast's thick focus ring is on inputs as well.
- A phone number or a time range in a form reads left to right in Arabic.
- A `Destructive` action shows its own `.Icon`, not always the bin.
- A click with Ctrl or Cmd on a record's name in a list opened it in a new tab and in this one. This one stays now.
- A component of your own that fails is named in the browser console once, not once for each row, and one whose name nothing is registered under is named too.
- `admin.TagsOf` outside the panel, on a public page or in a job, found no tags under tenancy.
- A tag typed in full was not suggested when 50 busier ones contained it. It comes first now.
- Hiding a form field from a user also took what belongs to the column of that name, which the list still shows them: its filter, its search, the default sort by it, its changes in the activity log, and the record's name in pickers and labels, where it stood as `#1`.
- The export's file says that it is UTF-8. `Config.Locale` takes `pt_BR` and `de-AT` as the browser's languages were taken. A sort that the list does not know leaves it in its `DefaultSort`.
- A media item without a small copy, as a picture that is small already has none, gives the original's address as its `Preview` and `Thumb`.
- `r.Record` in a plugin answered with an error of its own for a record the resource's `Can` refuses. It is `admin.ErrNoRecord` now, as for one that is not there.
- A burst of new dashboards at the same moment could pass the limit of 50.
- After the clocks had gone forward, a chart per day counted each day's records on the day before. The line under a ready-made count no longer says "last 30 days" where it is not so.
- Sign-in at a panel without `CanAccess` spoke of `ADMIN_EMAILS`, which such an app does not have. It says that the panel is locked and what to set.
- The installer, run again, wrote a resource a second time that you had moved to another file, and the app did not compile.
- Saving a form wrote back every field it showed, so a value your app had changed while the form was open, such as a balance, went back to the old one when the app's write left `updated_at` alone or the model has none. A save now writes only the fields the user changed; the rules still look at the whole form. The settings and profile pages do the same, and the activity log names only the settings that changed.
- When someone else had only added a photo, changed tags or changed links since a form was opened, saving it gave no warning, and could take the new photo off the disk. Such a change now moves the record's `updated_at` on, so the second person is told as for any other field.
- A change of only a record's photos or shared tags was in neither the activity log nor `RecordChanged`, and one of only its links reached listeners just when the log was on. All three are told now, for new and imported records too.
- `column.Money` on a decimal model field showed 12.50 as 0.13. The app now stops at startup and says so, as it does for `field.Money`: keep the amount in minor units in an integer field, or show a decimal one with `column.Number`.
- `.Sortable()` and `.Searchable()` on a column of links, media or shared tags failed when used: a click on the header, or any search of that list. The app now stops at startup and says to use a filter.
- More names are checked before anyone meets them. At startup: the column of a `HasMany`, the pool of a `filter.Tags`, and in the forms of actions, pages, the settings and the profile what was checked in a resource's form only (`VisibleWhen`, `Display`, a Slug's source). By `admin:doctor`: the table and column of `TableCount` and `TableCountPerDay`, and `Unique` in every form.
- The installer and `admin:resource` made a picker of any `…_id`, so an app with a `parent_id` or `author_id` did not start. An id that no model is named after stays a number, with the line for a picker beside it.
- An action with `Confirm` and a `Form` never asked its question: the form's button ran it at once. The question now stands in the form, above that button; a `Destructive` action's form says that it cannot be undone.
- An action of your own `InTrash` showed its button and then answered that the record was not there. It runs now, on trashed records alone, with `Query`, `Can`, `When` and `FromRecord` as in the list. `InTrash` on a resource without `SoftDeletes` stops the app.
- No file over 16 MB could be uploaded, whatever `MaxKB` said, as Laravel for Go refuses a larger request. The panel's upload address now takes as much as its largest file field, 64 MB with `MaxKB(0)`, and gives a slow connection ten minutes rather than 30 seconds.
- The [plugin starter](https://tungstengo.com/docs/plugins/#writing-one) copied with `gonew` did not compile its tests, as it named an older panel than they need.
- Two `HasMany` lists of the same resource on one page, such as the invoices billed to a customer and those shipped to them, both showed the records of one. Each shows its own now.
- New on a record's page made a record that belonged to nobody when the form had no field for the parent, or one the user cannot change. It belongs to that record now.
- Editing a translated name in the list put `[object Object]` in the box. It holds the default language's text, which is the one a table edit changes, and says which language that is; emptying it leaves the other languages alone.

## admin/v0.1.0-alpha.44 (2026-12-24)

Two back offices, a clinic's and a language school's, were built with alpha.43 to find where the panel falls short. This release closes what they found first. Two changes may need a look at your app: [times in forms, and the trash](https://tungstengo.com/docs/upgrading/#things-only-you-can-check).

**Security**

- A value that has no column and whose field is hidden from the user was still told by a tab on it, through its name and count, and by an action's form that starts from the record. Neither tells it now.
- A record's page named the related lists of resources the user may not open in what the server sends. They are left out.

**Added**

- `Config.ActivityAccess` says who reads the activity log: nobody else sees the activity page or a record's history. `admin.ActivityAll` is for who answers for the whole panel: they also read the entries about records that were deleted for good ([Activity log](https://tungstengo.com/docs/pages-and-settings/#activity-log)).
- `.Private()` on a `File` or `Media` field: its files lie on a disk without public addresses, and the panel opens each only for users who may see the record, asked every time ([Private files](https://tungstengo.com/docs/media/#private-files)). Files of other fields open for whoever has their address, as before; the docs now say so.
- `action.Invalid("ends_at", "The end comes after the start.")` also works when a record is saved, from the resource's `Can` or a model's hook: the message shows under that field, in the list where a value is edited, and beside the line of an imported file. So does the framework's `web.InputError`, for a model that knows nothing of the panel.
- `.VisibleTo(isManager)` on an action, as on a column or a field: others have no button for it, and the server answers a request made by hand with a 404.
- A resource with `InMenu(r *web.Request) bool` stays out of the menu, the pages Ctrl+K offers and the dashboard for the users it answers false: the lines of an order, the rooms a teacher only picks. Pickers, related lists, columns, the search and its address work as before.
- `Config.HideLatestRecords` leaves the dashboard to your widgets, without each resource's latest records below them.
- `.WhenNot("closed_at", "")` on an action offers it on records whose column holds something, or none of the values you name: the opposite of `When`.

**Changed**

- Moving a record to the trash asks the model's `Deleting` hook, as deleting it does: one it refuses stays. The hook is only asked, what it writes to the database is rolled back; `admin.Trashing(ctx)` tells it so. To the trash and back also run the `Updating` hook and the `Updated` event.
- The trash opens only for users who may restore from it, delete for good or run an action in it. Others had a Trash tab they could do nothing in.

**Fixed**

- The activity log showed the entries about a record in the trash to nobody where the resource has a `Query` or a `Can`. They show to whoever may see the record, and those about a record deleted for good to the super role.
- A `DateTime` field took what was typed as UTC while the lists show times on the user's clock: an appointment typed as 10:20 in Istanbul was listed as 13:20, and one listed as 10:20 opened as 07:20. The form is on the user's clock now, in actions and pages too, a file's times are read as an export writes them, and a save that leaves the field alone keeps its seconds. See [Upgrading](https://tungstengo.com/docs/upgrading/) if your app worked around it.
- A day in the activity log was shown with a time, and west of Greenwich as the day before. A date in a repeater's rows is shown as people write it.
- A `Date` field fills a `date.Date`, the framework's type for a DATE column: every save of such a model ended in an error. The log compares it as a day, and the form asks for it even without `Required()` unless the model has a `*date.Date`, as a plain one cannot be empty.

## admin/v0.1.0-alpha.43 (2026-12-24)

**Fixed**

- A `Row` and a `Bulk` action of one name both run again: alpha.42 refused several records, so the queue plugin's Retry took failed jobs one at a time only. Several records go to the bulk action, a single one to the action listed first, and none to the header's.

## plugins/impersonate/v0.1.0-alpha.6 (2026-12-24)

- A security fix: an impersonation ends when the account that started it is moved to the trash of a users resource with `SoftDeletes`, as it did for one deleted for good. The session went on with the other user's rights. An app whose own `Users` type leaves out some accounts, suspended ones for example, says the same in `While` ([Impersonation](https://tungstengo.com/docs/impersonation/#who-may)).
- Works with the panel from `v0.1.0-alpha.7` on, as before.

## admin/v0.1.0-alpha.42 (2026-12-24)

The panel had a second security review before 0.1: three AI models read it as a user with few rights, a stranger at the sign-in page and someone who types hostile text. What they found is fixed here and in the four plugin releases below, each with a test. **Your app must do one thing itself**, the first item.

**Security**

- **Your app's `CanAccess`** (panel/panel.go). The rule the installer wrote compared emails with `strings.EqualFold`, which takes some letters outside ASCII for plain ones: where anyone may sign up, an address made for it could pass for an admin's. Write `slices.Contains(emails, u.Email)` instead ([Upgrading](https://tungstengo.com/docs/upgrading/#your-app-s-own-access-rule)). New apps get that rule, and the profile page, where a user may change their email to another listed one, compares the same way.
- A save writes only the columns the form changed, in a transaction that locks the record. It wrote the whole record back as it was read, so a right taken away or a password changed in the same moment could return.
- An action runs once on each record: one named several times in a request counts once, and an action on one record refuses several.
- `admin.Super` refuses everyone on a route outside the panel, where it let everyone in.
- A remember-me cookie does not open a panel with an idle timeout, also after another page of the app began the session with it.
- A new password ends a sign-in that waits for its two-factor code.
- A user in the trash of a users resource with `SoftDeletes` is out of the panel.
- What tells of a column hidden with `VisibleTo` is hidden with it: a record's name in the activity log and in a refused action, the value an action's form starts with, a tab's count, a list of related records, the suggestions of shared tags. The log leaves out an action's fields hidden from its reader, and names related records only to those who may see them.
- A panic in the app's own `Query`, `Can` or widget is one failed request where the panel asks several questions side by side. It stopped the server.
- Two pages with a widget of one label in one place no longer share its kept value.
- On SQLite, one record with bytes that are not text closed its list, the search and the dashboard to everyone: a visitor can type such bytes into a form of your app, SQLite keeps them, and the panel could not answer with them. It shows a sign (�) in their place, and gives plugins the same (`admin.Rows`, `Record`, `Totals`). PostgreSQL and MySQL refuse such bytes.
- Text and pictures made to keep the server or the page busy no longer can: rich text tangled so that cleaning it took gigabytes, a JPEG in thousands of passes, a Markdown text of brackets.
- An exported CSV cell is escaped behind a semicolon, a tab or a line break in it too, where a spreadsheet set to a decimal comma starts a new cell.
- Limits where there were none: the activity log (120 requests a minute), 50 dashboards a user, 500 values in a list field, 500 columns and 1,000 unknown names in an import, 20 languages read from a browser's header.

**Changed**

- `Updating` hooks of a model get only the values an edit changed, and an edit that changes nothing writes nothing.
- An id has one spelling: `7`, not `07` or `+7`.
- A setting that is `ReadOnly()` is not saved, whatever is sent.
- `admin:doctor` warns of a model that leaves out its table's tenant column.

## plugins/impersonate/v0.1.0-alpha.5 (2026-12-24)

- A security fix: whoever signs in over an impersonation, in a browser an admin left open, ends it. The way back to the admin's account stayed with them.
- Works with the panel from `v0.1.0-alpha.7` on, as before.

## plugins/mcp/v0.1.0-alpha.3 (2026-12-24)

- Security fixes: the 120 requests a minute are a user's, with all their keys together, where each key had its own; and a request holds one message. A batch, which ran any number of calls and counted as one, is refused.
- The name a user gives a key is shown in the activity log to them and to the super role, no longer to everyone who may read the log. That is the panel's doing, so the plugin needs it at `v0.1.0-alpha.42` or later. No new migrations; the keys your users made go on working.

## plugins/logs/v0.1.0-alpha.2 (2026-12-24)

- A security fix: a record with bytes that are not text, such as a visitor may send, is kept, with a sign in their place. PostgreSQL refused it, and everything written with it, so it could keep other records out of the log.
- Records are written a hundred at a time, and a record's fields are cut at 64 KB. No new migrations.

## plugins/calendar/v0.1.0-alpha.5 (2026-12-24)

- Fixed: a column hidden from the user leaves out only what it says: the title, the end or the colour. The whole calendar failed for them.
- Needs the panel at `v0.1.0-alpha.41` or later, and with it Laravel for Go v0.5.0 ([Upgrading](https://tungstengo.com/docs/upgrading/)).

## plugins/mcp/v0.1.0-alpha.2 (2026-12-23)

- Assistants can total records: the new `total_records` gives the sum, average, least and most of number and money columns, of all records that match or for each value of a column, such as each city or each month. The database works them out, where an assistant had to read every record and add it up ([docs](https://tungstengo.com/docs/mcp/#what-it-can-ask)).
- Needs the panel at `v0.1.0-alpha.41` or later. No new migrations; the keys your users made go on working.

## admin/v0.1.0-alpha.41 (2026-12-23)

- `admin.Totals` lets a plugin total records: figures over a resource's records, in groups when asked, as the signed-in user may see them ([docs](https://tungstengo.com/docs/plugins/#totals-and-groups)).
- Fixed: in a database that keeps true as 1, such as SQLite, a dashboard's chart grouped by a badge over true and false named its bars 1 and 0. They have the badge's labels.

## plugins/mcp/v0.1.0-alpha.1 (2026-12-23)

- A new official plugin, [AI assistants](https://tungstengo.com/docs/mcp/): an MCP server in the panel. An assistant such as Claude finds, counts and reads the records of the resources you name, as the user who connected it: roles, `Can`, `Query`, tenancy and hidden columns apply. It never writes.
- Each user makes their own keys on the panel's AI access page, with their password. A key is shown once and stored as a hash. It ends on the day its user picked, when it is revoked, and when their password changes.
- Each call is a line in the app's log, without what was looked for or found. Needs the panel at `v0.1.0-alpha.40` or later; run `migrate` after adding it.

## admin/v0.1.0-alpha.40 (2026-12-23)

- Plugins can answer programs, not only the browser: `Registry.ClientRoutes` adds endpoints with a sign-in the plugin writes, such as a key in a header. They read no session or cookie, and `CanAccess`, the tenant and the roles hold on each request as they do for a page. `admin.InTenant` says which tenant the program works in ([docs](https://tungstengo.com/docs/plugins/#endpoints-for-programs)).
- `admin.Rows` can search as the list does (`Search`), read on past the first records (`Page`), find empty values (a condition without a value), count what matches (`Total`), and give each value as people read it (`Text`: `12.50`, not 1250) with a description of its column (`Columns`). `admin.Record` reads one record's page the same way, and `admin.AboutResource` names the columns the user may see. A query the list could not answer is `admin.ErrBadQuery`.
- A condition of `admin.Rows` can carry its value as people write it: `admin.Where{Column: "total", Op: ">", Text: "12.50"}`, a day (`2026-12-24`, the whole of it), a badge's label. `>` is new beside `>=`.
- An action or a page form can show the user a value once, such as a key it just made: `action.Result{Reveal: key}` opens a dialog with a copy button and a `Note` below, and the panel keeps the value nowhere ([docs](https://tungstengo.com/docs/actions/#results)). `admin.Behind` tells a plugin who is at the keyboard when an admin is signed in as someone else, and `admin.IsSuper` whether the user has the super role.
- An action or a page form can ask for the user's own password before it runs: `field.CurrentPassword`. The panel checks it, five wrong ones a minute at most, and passes it to nobody ([docs](https://tungstengo.com/docs/actions/#asking-for-the-password-again)).
- Installing with an AI agent: the docs have [a text to give it](https://tungstengo.com/docs/installation/#let-your-ai-agent-do-it). The agent installs the panel, corrects the generator's guesses, asks what it cannot know and leaves your account to you.
- Fixed: the agent skill did not say that an empty password on edit is kept when the field is `Required()` too, so agents wrote two password fields where one does.
- Fixed: the activity log had no name for a record that an action of yours deleted, or moved out of what its user sees. The name is read before the action runs.
- Fixed: a row's menu with nothing but a destructive action had a line above it.
- Fixed: with two resources that name no `Slug`, the app stopped with "resource  is claimed by the app and the app". It now names the resource that has none.
- Fixed: `admin.Rows` gave a plugin a Translatable column as the JSON that holds every language, and rich text as it is stored. It gives the text in the panel's default content language, so a calendar shows a translated title, and rich text is cleaned as on the panel's pages.
- What the server says to a user is in their language too: a refused action or delete, a role or a dashboard that may not be changed, a save that is too large, the last line of a cut export, and the yes and no of a chart. Your app can word one its own way, with the English sentence as the key in its `lang` file ([docs](https://tungstengo.com/docs/languages/#good-to-know)).
- A failure the server gives no reason for is a sentence in the user's language, where it was "Server Error", "Not Found" or, behind some proxies, an empty message.
- Fixed: a save refused without naming a field, such as by a unique index on a column the form does not have, showed nothing at all. The form now shows the reason above its fields.
- With `APP_DEBUG=true` and a `lang` folder a page of the panel opened slowly, as Laravel looks through the folder again for every label: in our demo app 0.14 seconds, now 0.02. An edit still shows on the next load.

## admin/v0.1.0-alpha.39 (2026-12-23)

- **Changed:** the panel needs Laravel for Go v0.5.0, so updating it updates your app as well. If your app has mailables or notifications of its own, `Build` and `Messages` now take a `context.Context` first; the compiler names each place ([Upgrading](https://tungstengo.com/docs/upgrading/#your-app-moves-to-laravel-for-go-v0-5-0)). Nothing changes in the panel's own API.
- A new record is always added in a transaction. Laravel for Go v0.5.0 runs a write outside one again when the connection to the database drops, so a record could have been added twice.
- **Changed:** the panel opens in your app's own language (`APP_LOCALE`) when neither `ADMIN_LOCALE` nor `Config.Locale` names one; it was English. To keep English in an app that speaks another language the panel has, set `ADMIN_LOCALE=en`.
- Your own code in the panel runs in the language the user picked: `lang.Get(r, …)` in a widget, an action or a rule gives the text from your `lang` files, where the server did not know the pick before. A pick made earlier is kept.
- Your labels in the user's language: a line in your app's `lang/tr.json`, such as `"Price": "Fiyat"`, translates the label everywhere in the panel. Resources, columns, fields and their help, options, filters, tabs, actions, pages, widgets, themes and roles all follow, without a change in your code ([docs](https://tungstengo.com/docs/languages/)). Exports are written with them, and an import reads headers and options in English or in the user's language.
- `laravel admin:lang tr` adds every label of your panel to `lang/tr.json` with an empty translation for you to fill in. It can run again after each change: a translation you wrote stays.
- Fixed: an import refused a Select, Radio or CheckboxList cell that held an option's label where the value differs, as the panel's own export writes for a badge with a `Map`. It now takes the label or the value.
- A page form's `Confirm()` without a question of its own asks in the user's language; it was "Run this?" in all of them.
- Fixed: in the Ctrl+K search, the option picked with the arrow keys was lost when the records arrived: the pick went back to the top, or its place went to another option, and Enter opened that one.
- Fixed: a search did not pair the four letters i on every database: `istanbul` missed "İstanbul" on SQLite and some PostgreSQL databases, and `ışık` missed "IŞIK" on all. Now i finds İ and I, and ı finds I; ı and i stay two letters.
- A search ignores case beyond English on a PostgreSQL database created with the C locale too, so `admin:doctor` no longer warns of one.
- Fixed: an import did not read Turkish words written in capitals: `HAYIR` in a Toggle, or `KAPALI` for an option, a record or a column called "Kapalı".
- Options given as a map stand as a dictionary of the user's language has them: Ç after C, not after Z, and "apple" before "Banana".
- Fixed: in a browser set to Turkish, the Ctrl+K search did not find a page or an action by a capital I ("invoices" for "Invoices"), and in any other browser not by an İ ("iptal" for "İptal"). ı and i stay two letters.
- Fixed: the table of a Repeater's items on a record's page had its headers in the middle of the columns, away from the values below them.
- Fixed: a number on a dashboard said its period ("last 7 days") in English in every language.

## admin/v0.1.0-alpha.38 (2026-12-22)

- A security fix: on IPv6 the limits per address counted each address alone, while one connection has a whole `/64` network of them, so a new address for every try got around them: the sign-in, reset link, export, search and guest upload limits. They now count the network. The limit per account (30 tries an hour) held throughout, and IPv4 is as it was.
- Tested on Laravel for Go v0.5.0 as well, which `laravel new` now gives a new app. The panel still runs on v0.4.0 and moves no app to a newer one.

## admin/v0.1.0-alpha.37 (2026-12-22)

- **Changed,** and a security fix: a column hidden with `VisibleTo` hides the form's field of the same name as well. The docs promised it, but the field needed a `VisibleTo` of its own: without one, a user who may edit the record could read the value in the form and change it. `VisibleTo` on the field alone still leaves the column in place, for a value many may read and few may change; [the docs](https://tungstengo.com/docs/resources/#hiding-a-column-or-field-from-some-users) say which to use.
- Fixed: a date filter took its days in UTC, while the list shows its times in the browser's time zone: a record added at 01:30 in Istanbul was found under the day before. Its days are now the viewer's, in the list and its export; a column that holds dates without a time is as it was. Code that calls the list's API itself may send `tz` (`Europe/Istanbul`); without it the days are the server's.
- Keyboard and screen readers: each page names the browser tab and takes the focus when the user moves to it, where the tab always said the panel's name and the focus was lost; "Skip to content" goes past the menu; a list says how it is sorted and how many records a search found, and reads out the value of a cell that can be edited in place, not only "Edit City".
- The filters are picked from the keyboard as the form's lists are: the arrows move, Enter picks, and the focus goes back to the filter. An option is now one element, without a button inside it, which a browser test of your own may have clicked. The checkbox and the menu of a row say whose they are ("Row actions: Harbour Market"). On a page of your own, a table wider than the screen can be scrolled from the keyboard.
- Fixed: in dark mode, "Delete" in the bar that shows while rows are selected could hardly be read.
- With `Config.Color`, the pale tint of the accent is fainter in light mode, so that text in the accent can be read on it.
- Fixed: Back from an unsaved form, then staying on it, left the address of the page before in the address bar: a reload then lost the form. The address stays the form's.
- Fixed: a CSV with a Media column, such as the panel's own export, could not be imported; the column is now ignored, as a file's is. A file separated by semicolons is also read when its header has commas.
- A public demo (`Config.DemoAccounts`) says which version of the panel it runs, under its accounts on the sign-in page and in the user menu, linked to the changelog. Any other panel keeps its version to itself.
- The docs say that `Unique` needs a unique index beside it to hold against two saves in the same instant, and that the check for someone else's changes needs an `UpdatedAt` field.

## plugins/calendar/v0.1.0-alpha.4 (2026-12-22)

- The events, "+n more" and the button that adds a record are at least 24 pixels high, easier to hit on a phone.
- Needs the panel at `v0.1.0-alpha.36` or later: it sorts with `admin.RowsQuery.Sort`, as `Order` goes with 0.2.

## admin/v0.1.0-alpha.36 (2026-12-22)

- **Changed:** a user may hold several roles. `admin.Roles.Of` returns a `[]string`; for one role, write `[]string{user.Role}`. A user may do what any of their roles grants, and everything if one of them is `Super`: the matrix only grants, so roles never contradict each other. Names not in `List` grant nothing, as before.
- **Changed,** names made to say what they do before 0.1 freezes them ([Upgrading](https://tungstengo.com/docs/upgrading/#names-that-changed)): `Config.Locales` is `Config.ContentLocales`; `admin.DashboardWidget.Title` is `Label` (saved dashboards keep working); `column.BadgeTones` is a function, `column.BadgeTones()`; the constants `column.Sum` and `column.Avg` are gone (the methods stay); `admin.RowsQuery.Order` is `Sort`, as `Meta.DefaultSort`; `Order` still works, and goes with 0.2.
- **Changed:** `widget.CountStat` and `widget.PerDay` are now `widget.TableCount` and `widget.TableCountPerDay`: they read a whole table (of the current tenant), where `Count` and `CountPerDay` read what a resource's list shows.
- **Changed:** what the panel reads out of its builders to draw them leaves the public API, so it can change without breaking apps: `widget.Spec` and `Widget.Spec()`, `page.Spec`, `page.BlockSpec` and what `page.Page` and `page.Block` gave the panel (`Spec`, `Content`, `Guarded`, `Allowed`, `WidgetList`, `ColumnList`, `FieldList`, `Handler`, `Text`, `Rows`), `filter.Spec` and `Filter.Spec()`, `column.Spec`, `Column.Spec()`, `column.Pivot`, `column.Humanize` and `column.MinorDigits`, `field.Spec`, `field.Rules`, `field.Condition` and what `field.Field` gave the panel (`Spec`, `IsInput`, `Children`, `Pattern`, `WithoutUnique`, and the definition's `MinorDigits`), `action.Spec` and what `action.Action` gave the panel (`Spec`, `Conditions`, `Holds`, `Fields`, `Handler`) are gone. Building widgets, pages, filters, columns, fields and actions is unchanged, as are `action.Handler`, `Input`, `Result`, `Values` and `Invalid`, and `Widget.Data(r)` stays; `column.Option` (and `field.Option`, `filter.Option`, the `Options` of a definition) moved to an internal package and keeps its fields: code that builds options works as before.
- `Config.IdleTimeout` (`ADMIN_IDLE_MINUTES`) signs a user out after that long without using the panel: the page goes to the sign-in page, which says why and leads back. The requests the panel sends by itself, such as the bell's, do not keep anyone signed in, and a page being typed into tells the server that its user is at work. With it, "Keep me signed in" is hidden and a remember-me cookie does not open the panel. Panel and app share one session, so the browser is signed out of the app too ([#12](https://github.com/tungstengo/tungsten/issues/12)).
- A change to the role matrix dispatches `admin.RecordChanged` with the activity log off too, as every other write does, and names itself `admin.ResourceRoles` (`@roles`): as `roles` it could be taken for an app's own resource of that name. `admin.ResourceSettings` and `admin.ResourceAccount` name the other panel pages. **Changed:** a listener or a log reader that looked for `roles` should look for `@roles`; entries logged as `roles` before still show on the activity page.
- A KeyValue field with `Min` or `Max` stops the app at startup, saying to use `MaxItems`: `Max` capped nothing there, though the docs said it capped the pairs.
- [Custom components](https://tungstengo.com/docs/custom-components/#what-each-kind-receives) now say which keys of the `field`, `column` and `widget` objects they receive are kept from one release to the next; the rest is the panel's own and may change.
- In Arabic, a password field keeps the show-password button clear of the text.

## admin/v0.1.0-alpha.35 (2026-12-21)

- Search ignores case beyond English on SQLite too: `ärger` finds `Ärger`, as on PostgreSQL and MySQL. Terms in English letters keep the fast path they had. Thanks to @OpenDeernet ([#11](https://github.com/tungstengo/tungsten/pull/11)).
- `admin:doctor` warns of a PostgreSQL database created with the C or POSIX locale, where search matches letters beyond English only in the case they are typed.
- `admin.RecordChanged` says what changed: `Title` is the record's name, `Changes` an update's fields with their old and new values (`admin.Change`), `Values` what a create, an import or an action's form wrote; passwords stay masked. The settings page and a user's own account dispatch it with the activity log off too, as every other write does. A new docs page, [Events](https://tungstengo.com/docs/events/), has what each panel write dispatches, `admin.RecordChanged` and Laravel for Go's model events side by side. **Changed:** holding maps, `RecordChanged` can no longer be compared with `==` or used as a map key; compare its fields instead.

## plugins/calendar/v0.1.0-alpha.3 (2026-12-21)

- Dates follow the panel's language, and the calendar's own words come in every language the panel speaks (English, Arabic, German, Spanish, French, Brazilian Portuguese, Turkish); in Arabic it reads right to left.

## admin/v0.1.0-alpha.34 (2026-12-21)

- The panel speaks Arabic, German, Spanish, French and Brazilian Portuguese besides English and Turkish (`ADMIN_LOCALE=ar`, `de`, `es`, `fr`, `pt-BR`); `auto` takes the first of the browser's languages the panel speaks, another region included (`de-AT` gets German). The user menu's Language lists them all. The new languages are machine translations awaiting review by native speakers.
- In Arabic the panel reads right to left: the menu on the right, arrows and toggles mirrored, the row menu opening the other way. A value in a list or on a record page keeps its own direction, so a phone number or a time range reads left to right anywhere; email and password fields are typed left to right. An amount accepts the digits Arabic and Persian keyboards type.
- A line chart's last date label no longer runs into the one before it.

## plugins/calendar/v0.1.0-alpha.2 (2026-12-20)

- A resource the panel does not have, or a column its list does not have, stops the app at startup with the option to fix, instead of failing when the calendar is first opened.

## admin/v0.1.0-alpha.33 (2026-12-20)

- A plugin's `Registry.Check` runs once every plugin has registered and the panel knows all its resources, and its error stops the app with the plugin's name; `Registry.ListColumns(slug)` gives a resource's list columns inside it.

## plugins/calendar/v0.1.0-alpha.1 (2026-12-20)

- New plugin, `plugins/calendar`: the records of any resource with a date by month, by week or as a list, each a link to its record, coloured by a column's value; the hotel example's stays and the demo app's companies use it.

## admin/v0.1.0-alpha.32 (2026-12-20)

- `admin.Rows` reads a resource's records for a plugin that shows them another way (a calendar, a map, a report), as the signed-in user may see them in its list: roles, `Can`, `Query`, tenancy and hidden columns apply, and a column the user may not see cannot be read, filtered or sorted on. `admin.AboutResource` gives a resource's label, whether the user may create one and the fields of its form.
- `window.Admin` version 2 gives a plugin's script `path`, `request` (JSON with the CSRF token), `navigate` (a panel page without a reload) and `notify` (the panel's notice).
- A deleted record's page leads back to its list, also in a tab opened on its own, where going back in the browser led nowhere.
- Docs: "Your first resource" says to restart the app after adding one, the installation page how to use another port when 8000 is taken, and the README starts the demo app with `serve` as the other pages do.

## admin/v0.1.0-alpha.31 (2026-12-20)

- A profile's email that `ADMIN_EMAILS` lets in can only change to one the list also holds: saving another would have locked the user out of the panel. The current-password hint says it is needed for a new email too.
- An address the panel has nothing at, a page of its own the user's role does not have (Roles for a viewer), and a record that was deleted each say so, with the way back, instead of showing the dashboard, an empty page or "Could not load this page".
- A delete the resource refuses shows why inside its dialog, which used to stay open with the reason behind it.
- A bulk action that does not apply to some of the selected records names them and how many: "Publish" does not apply to 1 of the 2 selected records now: "Maple Beauty Salon".
- Text fields no longer cut what is typed at their limit in the browser, which counted an emoji as two characters and did so without a word; the server counts characters as the database does and names the limit.
- The installer with `--sqlite` moves `.env.example` to SQLite too, so a teammate who copies it gets the same database; run again on an installed app, it only says how to start it. `admin:make-user` run before `migrate` says to run it; `admin:doctor` counts in words that agree ("its resource matches its table").
- Docs: the homepage's steps create the first account and start the app; running the demo app copies `.env` and makes an app key everywhere; the Quick start says to restart the app after adding a resource; links to parity's pages from the panel's docs folder go to the site.

## plugins/backup/v0.1.0-alpha.6 (2026-12-20)

- The database's password reaches `pg_dump` and `mysqldump` in a temporary file only the app's user can read (`PGPASSFILE`, `--defaults-extra-file`) instead of `PGPASSWORD` and `MYSQL_PWD`: some systems show a process's environment to other users, and MySQL deprecates `MYSQL_PWD` as of 8.4.
- Names carry the time to the millisecond (`2026-12-13-030000.000.sqlite.gz`), and a backup whose name is taken gets a number after it, so two started in the same second no longer write over each other. Older names still sort and prune with the new ones.

## admin/v0.1.0-alpha.30 (2026-12-20)

- The installer writes `admin:make-user` into an app whose `models.User` has an email and a password: `go run . admin:make-user` creates a user and adds the email to `ADMIN_EMAILS`, asking for what its `--name`, `--email` and `--password` options leave out (an AI agent passes them). For an account that exists already it only adds the email.
- The installer takes `--migrate` to run `migrate` when it is done, says before downloading that the first time can take a minute, and ends with the panel's address from `APP_URL` and the steps left.

## admin/v0.1.0-alpha.29 (2026-12-20)

- A phone's photo, stored on its side with an EXIF orientation, gets upright thumbnails and previews, and its media item has its upright width and height.
- An export writes a time that falls at midnight UTC as a time in the viewer's zone ("2026-06-02 03:00" in Istanbul), where it took it for a date and wrote "2026-06-02". Which date columns hold dates without a time is now read from the database's column types, in CSV and in Excel.
- Keyboard and screen readers: a field's focus ring is clearly visible (it was a faint glow), and the upload box shows it too when reached by Tab. Dialogs are read out by their title and question, and a destructive confirmation opens on Cancel. The Ctrl+K search keeps focus in its input, names the option the arrows are on (`aria-activedescendant`), keeps Tab inside and puts focus back where it was on closing; a click on an option chooses it. The account and row menus move with the arrow keys, Home and End, and Escape returns to their button.
- The Ctrl+K search's "New …" entries open the form at `/create`; they still pointed at `/new`.
- The panel's JSON endpoints take exactly one JSON object: an empty body, `null` or a second value after the object is refused with 400 (a dashboard's save with 422), where an empty body or `null` was read as an empty form.
- An impersonation counts as having shown a two-factor code only when the session that started it showed one, as the impersonation docs say: an admin without two-factor who signs in as someone with it is asked for that person's code before the panel opens. `admin.PassedTwoFactor` passes on a code shown in the session and no longer marks one that never was; a new sign-in starts without one. (plugins/impersonate needs no change.)
- Changing your password on the profile page ends any reset link sent before it first, and leaves the password as it was when that fails, where it went on with only a line in the log.
- Wrong passwords from one address are held at 20 a minute also when sent together over many emails: each try now takes its place in that count before the password is checked and gives it back when the password is right. The 30 wrong two-factor codes a day are counted the same way.
- The form for a new record is at `/admin/r/{resource}/create`, as in Laravel and Filament, instead of `/new`. A bookmark of a `/new` address no longer opens the form.
- The installer takes `--sqlite`: a new Laravel for Go app expects PostgreSQL, and on a computer without one it moves the app to a SQLite file (the driver in `bootstrap/app.go` and `DATABASE_URL` in `.env`). Without it, the installer says when PostgreSQL does not answer. Two AI agents asked to install the panel on a fresh computer spent most of their effort on this.
- The docs install in two steps, `go get …/admin@latest` then `go run …/admin/cmd/install`: an AI agent that may not run code it has just downloaded stopped at the one-line `go run …@latest`. The installer then keeps the panel version the app chose. The docs, the README and the agent skill name the package by its path, since other projects are also called Tungsten.
- `admin.CreateDashboard` saves a user dashboard from Go, shared or not: a seeder's way to give a new app a dashboard to open. Its widgets are checked when someone opens it, against that person's rights, as the editor's are.
- The full demo has work for its plugins: every minute its scheduler queues a listing check, which warns about what a listing lacks, and two map lookups, which a stand-in maps service sometimes times out on, so the queue monitor, failed jobs and log viewer are no longer empty. Its admin shares a "Directory overview" dashboard.
- The car dealership demo draws each body style apart: a saloon's three boxes, a short hatchback, an estate's long roof, a taller SUV on bigger wheels, a coupe's sloping back, and the MX-5 as a convertible without a roof (a new body style).
- The hotel demo's wording: its sign-in accounts name the house ("Front desk of the Pilot Station"), money is "Room revenue", not nights sold, the reviews' average is "Review score", and open repairs say how many keep a room closed.
- Lists sort text ignoring case on SQLite too: "Camry" before "CX-5". PostgreSQL and MySQL already did, by their collation, and keep their indexes.
- `column.Money(name).Whole()` shows whole amounts, "€25,000" rather than "€25,000.00"; its totals too. The car dealership demo's prices use it.
- A list with nothing to choose between (no tab, trash or saved view) has no tab bar with a lone "Records" in it; "Save view" sits with the list's tools until a view is saved. An empty list offers its first record ("New car") under "No records yet."
- A form's "Check the highlighted fields" banner stays until the next save and says "All fixed: save when ready." once every field is fixed, so the form and its Save button no longer move up under the pointer as the last error goes.
- Bar charts of names (cities, categories) write every name, aslant when they do not fit across, where some were left out and the last two could overlap; counts step by whole numbers on the y-axis, never 0.5.
- The menu has no scrollbar of its own beside the page's; a thin one shows while the pointer is on it, when the menu is longer than the window.
- A new app's panel, with no resource yet, opens on a short welcome that links to the Quick start instead of a line of text.
- The hotel demo's room chart has a legend of what its colours mean, and a short stay's bar shows the guest's last name or initials rather than a name cut off mid-letter.
- System health says "1 CPU", and a quick database query took "under a millisecond", not "0s".

## admin/v0.1.0-alpha.28 (2026-12-20)

- `action.Icon("tag")` shows one of the panel's icons beside an action in the row menu; an action without one gets a plain mark, so the labels line up under Edit's. `admin:doctor` names an icon the panel does not carry.
- The search (Ctrl+K) shows a record's resource icon when it has no picture, and describes a record by its relation and its second text column ("Volkswagen · 2021"), so records of one name can be told apart.
- On a phone, a list's search box takes the whole width and the tools above the table wrap instead of running off the screen; a search button in the top bar opens what Ctrl+K opens.
- A record picker works from the keyboard: the arrow keys move through the matches, Enter picks one (waiting for the search typed just before it) and never submits the form, Escape closes, and each opening starts with an empty search.
- A `Searchable()` BelongsTo column matches the related record's shown name: a reservation is found by its guest's name. Only records of that resource the user may see count, and not by a name column hidden from them.
- A list's total agrees with the rows it shows. Counts are remembered for 15 seconds; a table written often, like the log viewer's, could read "1 record" over two rows.
- A record made a moment ago no longer reads "in 7 seconds" on a computer whose clock is a little behind the server's; the activity feed and notifications are never in the future.
- On a developer's machine (`APP_DEBUG=true`, not production), signing in while `ADMIN_EMAILS` is empty says why the panel is locked instead of only refusing.

- The panel's UI is linted in CI with oxlint: React's hook rules and the correctness rules (`npm run lint` in `admin/ui`). ESLint's TypeScript parser does not support TypeScript 7 yet; oxlint runs the same hook rules without it. It found no bugs; the few exceptions are marked on their lines with the reason.

- Docs: [Quick start](https://tungstengo.com/docs/quick-start/), a complete CRUD on one page (migration, model, resource, `Can`, factory and tests), every file whole, to copy or to give to an AI agent. Its code was run in a new app first; an AI agent given only the page built the same CRUD, tests included, and passed every check.

## admin/v0.1.0-alpha.27 (2026-12-19)

- Dashboards pass their date range to the database as arguments; no value is written into the SQL as text any more. The column names were already checked against what the user may see.
- A `field.Media` on a page form stops the app at startup, as the docs said; it was accepted and could not work, since its files belong to a record. The page form's doc comment no longer says `BelongsTo` is refused: an AI agent read that and gave a "restock a product" form an ID box instead of a picker.
- The history marks the reader's own changes: "Maud Keeper (you) created". Changes made while someone was signed in as them are not marked. A tester signed in to a demo read "Maud Keeper created" as a stranger's change.

## admin/v0.1.0-alpha.26 (2026-12-18)

- A page form can pick a record: `field.BelongsTo("product_id", "products")` on a `page.Form`, which stopped the app at startup. The picker offers the records the resource's list shows the user, only if they may view it ([docs](https://tungstengo.com/docs/pages-and-settings/)). The demo's Reports page publishes a company picked there. An AI agent asked for a "restock a product" page found the gap.
- The panel's module carries its docs: `docs/`, one Markdown file a page of tungstengo.com/docs, for the installed version. The agent skill tells agents to read them first. In a test, agents given only the skill read the panel's source code to find what the docs explain.

## admin/v0.1.0-alpha.25 (2026-12-18)

- `When("status", "confirmed")` offers an action only on records whose column holds one of the values: a row's menu and the record's page leave it out elsewhere, and the server refuses it there ([docs](https://tungstengo.com/docs/actions/#only-where-it-applies)). The demo's Publish and Unpublish use it.
- Fixed: on a phone, a dashboard widget wider than the screen, such as an app's own component, pushed the page past its edge. It scrolls inside its card.
- The hourly clean-up of unused uploads runs at seventeen past, apart from an app's own hourly tasks at the top of the hour. In a test, tasks of one minute share the test's transaction and could collide.

## admin/v0.1.0-alpha.24 (2026-12-18)

- `FromRecord()` opens an action's form on one record with that record's values: "Answer" can show the review it answers and the answer given before, "Move to category" starts on the current one ([docs](https://tungstengo.com/docs/actions/#starting-from-the-record)). A read-only field shows a value and is never taken back. A read-only field, in any form, no longer says "Optional".
- A chart can compare: `widget.Chart{Labels, Series: []widget.Series{{Name: "2026", Values: ...}, {Name: "2025", Values: ...}}}` draws a line for each, or columns side by side, up to six, with a legend and every value on hover ([docs](https://tungstengo.com/docs/dashboard/#several-series)). The colours keep apart for colour-blind readers, in light and dark.
- Fixed: an action's form taller than the window could not be scrolled, so its last fields and its button were out of reach. It scrolls now, its buttons stay in sight, and a refused form goes to its first error.
- On a phone, or wherever a table is wider than its page, a row's menu stays at the right edge. It was out of sight, and scrolling to it took the record's name away.
- Fixed: on a phone there was no way to change the tenant. The picker is below the menu there now. The phone's menu also leads to the activity log and the user dashboards, which it left out.
- `Tenancy.Label` names the picker: "Team", "Shop". Empty, it says "Workspace" as before.
- A link can open a header action's form with values in it: `/admin/r/reservations?action=book&action.arrival=2027-07-20`. It opens the form and never runs the action ([docs](https://tungstengo.com/docs/actions/#a-link-that-opens-the-form)).
- An action's handler can refuse one field of its form with `action.Invalid("arrival", "No room is free on these nights.")`: the form stays open with the words under that field. Until now a handler could only refuse the action as a whole.
- `in.Values.Time(name)` reads a Date or DateTime of an action's form. They always came as `time.Time`, which neither the docs nor the type said; the [docs](https://tungstengo.com/docs/actions/#asking-for-input) now list what each field gives, and an example there that did not compile is corrected.
- The docs promised any Lucide icon for the menu, while the panel carries a set of them and shows a circle for the rest. They list [the names](https://tungstengo.com/docs/resources/#icons) now, `admin:doctor` warns of one that is not there, and ten are new: bed, calendar-days, door, dumbbell, hammer, hotel, landmark, leaf, ship and stethoscope.
- The browser tab shows the first letter of `Brand` on `Color` when the app sets no `Favicon`.

## admin/v0.1.0-alpha.23 (2026-12-17)

- A dashboard's number whose comparison with the days before fails is logged. It lost its percentage without a word.
- The interface is built with Vite 8 and TypeScript 7, with the icons of lucide-react 1.x. Nothing for an app to do.

## plugins/backup/v0.1.0-alpha.5 (2026-12-17)

- Fixed: each backup the disk refused, such as on a full disk, left a goroutine running until the app restarted. The backup failed with its error, as it should.

## admin/v0.1.0-alpha.22 (2026-12-17)

- **Security, please update:** an OR in a resource's `Query`, such as `q.WhereEq("published", true).OrWhereEq("owner_id", id)`, reached past the panel's own conditions. Opening, saving or deleting one record could take another, deleting one of a `SoftDeletes` resource could move every record the OR let through to the trash, and under Tenancy a list could show other tenants' rows. What `Query` adds is kept in parentheses now. A `Query` without an OR was never affected. `Query` can no longer leave the tenant either, not even by starting a query of its own.
- **Security:** a column or field hidden with `VisibleTo` could still be read as a relation's label in another resource's list, picker or export (it shows `#12` now), as a record's name in the activity log, and from the order of a list whose `DefaultSort` it is. And an app that returns the same slice from `Form()` each time lost the hidden fields for everyone.
- **Security:** a visitor of a public demo could change the demo account's password through the app's own users resource. A demo account's row can no longer be changed or deleted by a demo visitor.
- **Security:** the note that spares a known browser the per-account sign-in limit is given after the two-factor code, not after the password alone. Emails with letters outside ASCII share one count, as MySQL takes many spellings for one address.
- **Security:** a password reset link asked for before the password was changed on the profile page no longer works.
- **Security:** files uploaded at the same moment could together pass the daily quota, and the hourly clean-up handled 500 unused uploads a run, fewer than one user may send in an hour. It now works until none is left.
- Fixed: a password sent to the profile's API as a JSON number was stored as an empty one. The panel's own form never does that.
- Fixed: a `VisibleWhen` field that looks at a field which is itself hidden is hidden and not written. The app does not start when fields wait for each other in a circle.
- Fixed: an action's redirect or a notification's link with a tab or line break in it could lead to another site; a `next` with `..` in it could leave the panel after signing in.
- Fixed: a CSV cell with a formula behind a line break or an invisible character is escaped too.
- The activity log holds changes to the settings, to users' own profiles and to two-factor sign-in, by name and without values. What someone changes while signed in as another user is logged under both names (with `plugins/impersonate/v0.1.0-alpha.4`). A plugin of your own can do the same: implement `admin.Standin`.
- The activity page goes from newer to older without page numbers: the total counted entries about records the reader may not open, and could leave a page empty.
- A viewer of a shared dashboard no longer gets the definition of a widget built on what they may not see.
- A user keeps at most 50 saved views of each resource.
- Error pages inside the panel carry a Content-Security-Policy.
- Fixed: an edit form opened at the moment someone else saved the record could show the old values under the new version, and saving it put them back without the "someone else saved this" question. Values and version come from one read now, and a version that cannot be read is an error, not an unchecked save.
- Fixed: an export reads its rows as it goes, and one that had left the user's `Query` or tenant since the export began was written with its new contents. Rows are read inside the user's scope, as their ids are.
- Fixed: in an Excel export, amounts in currencies with three decimals (KWD) were shown with two, and those without any (JPY) with two zeros. The numbers were right.
- A customer refused by the panel is signed out of this browser even when their remember token cannot be renewed, and the failure is logged.
- A file that cannot be deleted with its record is logged, with its disk and path. It stayed behind without a word.
- A save over 1 MB says that it is too large, not that it is no JSON; an upload or import answered by something other than the panel is an error, not a success, and says so when the session has expired.
- Fixed: a custom action's button was shown to users whose role may not run actions, and a header action's to those its `Can` refuses. The server refused them, as it still does; the buttons are no longer offered.

## plugins/impersonate/v0.1.0-alpha.4 (2026-12-17)

- What someone changes in the panel while signed in as another user is in the activity log under both names, such as `Ada Admin → Cem Customer`. It was logged as the other user's own doing. Needs `admin/v0.1.0-alpha.22` or later for it; with an older panel the plugin works as before.

## admin/v0.1.0-alpha.21 (2026-12-16)

- Fixed: saving a form after the session had ended went to the sign-in page, and what was typed could be lost. The form now stays, and shows why at once, also when Save is at the foot of a long one.
- The profile and settings pages ask before unsaved changes are left, as a record's form does.
- A dashboard whose numbers could not be loaded says so, with a button to try again. They were left out without a word.
- Fixed: a row's "⋯" menu could close as it opened when the table had just scrolled.
- A dashboard, a picture's copies or a count of recovery codes whose stored JSON does not parse is logged, with which one it was. It was read as empty without a word.

## admin/v0.1.0-alpha.20 (2026-12-16)

- Built and tested on Laravel for Go v0.4.0. Updating the panel or a plugin moves your app to it too: read its [upgrade guide](https://github.com/laravel/go-framework/blob/v0.4.0/docs/upgrade.md#v0-4-0) first, since it renames relationship methods your own code may use (`WhereHas` is now `HasWhere`). The panel's own API is unchanged. v0.4.0 also closes several ways a crafted request could use up the server's memory.

## plugins/impersonate/v0.1.0-alpha.3 (2026-12-16)

- The impersonation plugin: `impersonate.Switching(ctx)` tells a listener for `auth.LoggedIn` (new in Laravel for Go v0.4.0) that an impersonation is starting or ending, so it sends no "new sign-in" mail for it.

## admin/v0.1.0-alpha.19 (2026-12-16)

- Lists on a large PostgreSQL table are fast with the right indexes, and the advice was wrong for it: an index that starts with `deleted_at` suits SQLite and MySQL, but PostgreSQL sorts the whole table with it. **On PostgreSQL, add an index that starts with the sort column** (`table.Index("created_at", "id", "deleted_at")`); on a million rows page 1 went from 340 ms to 10 ms. The performance docs have it, and the `pg_trgm` index for searches.
- A search that finds little no longer walks the whole table in the list's order: on a million SQLite rows it took over 20 s, or failed at the 30-second limit, and takes under 3 s. A list's totals are computed in one query, not one each.
- Deleting a record that others use answers with a sentence on PostgreSQL 18 too, where it was still a 500: 18 has an error code of its own for it. CI now tests on PostgreSQL 17 and 18.

## admin/v0.1.0-alpha.18 (2026-12-16)

- Security: the limits on passwords and two-factor codes held for tries made one after another, but many sent at the same moment were all checked before the first was counted. A try is now counted before it is checked, at sign-in, for two-factor codes, where the panel asks for the password again, and on reset links. One address also gets at most 60 sign-in tries a minute, right ones included.
- The startup error for a role's wrong grant names every operation, `restore`, `force_delete`, `export` and `import` too.
- Fixed: an import cell of over 50,000 characters in a `BelongsTo` column was a 500 on SQLite. It is reported as matching no record.

## plugins/backup/v0.1.0-alpha.4 (2026-12-16)

- Backups plugin: the restore instructions were wrong in two ways. On SQLite the old `-wal` and `-shm` files must be deleted too, or what they hold is written over the restored backup without an error. On PostgreSQL `pg_restore` needs `--if-exists`, or it fails on an empty database. CI now backs up and restores each of the three databases with the commands given.

## admin/v0.1.0-alpha.17 (2026-12-16)

- Pictures take far less memory while their thumbnails are made: no full second copy, and 192 MB shared by all that are decoded at once (six large saves together took over 1 GB, now about 340 MB). Progressive JPEGs and interlaced PNGs are counted as what they take. Photos up to about 50 megapixels now get thumbnails. Fixed: a PNG whose header claims an impossible size passed the check and failed the save with a 500.
- Searches and filtered lists are rate-limited, 120 a minute per user and address over every list, picker and the global search, and a search is cut at 200 characters: on SQLite one over 50,000 was a 500.
- Fixed: a profile save whose password could not be stored kept the new name and email. It saves all or nothing.
- `Config.Settings` refuses a Media, password or shared tags field at startup: none could be used from a setting.
- Fixed: an import row whose only error was inside a Repeater (from a `Default` that breaks its own rules) was left out while the import answered 200. Every error of a row is reported.

## plugins/impersonate/v0.1.0-alpha.2 (2026-12-16)

- Security (impersonation plugin): a new password ends a user's other sessions, but not one they were spending as someone else, whose "Back to my account" then opened the panel again. It now ends with the password or the account, on any page. `While` also ends it when the one who started it loses the right to, and the way back checks CSRF itself. Impersonations under way when you upgrade end.

## plugins/backup/v0.1.0-alpha.3 (2026-12-16)

- Security (backups plugin): the PostgreSQL password was on `pg_dump`'s command line, which every user of the server can read. It goes in the environment, as MySQL's did.

## admin/v0.1.0-alpha.16 (2026-12-15)

- Fixed: in a menu longer than the window, the links at its top (Dashboard, Activity, Settings, Roles) were squeezed together. They keep their height and the menu scrolls.
- The roles page names every right: Restore, Delete forever, Export and Import were shown as `restore`, `force_delete`, `export` and `import`. A record without an image shows a picture icon in the list, not an empty box.
- `admin:resource` and the installer know more: a named string type with constants (`type ProductStatus string`) becomes a badge, a Select and a filter with its values; an integer `price`, `amount`, `cost` or `fee` is shown as money; a `slug` is filled from the name and is unique. A field of a type it cannot guess leaves a comment in its place, where it was left out in silence. The command names the file that lists the resources.
- Deleting a record that a foreign key protects answers that other records still use it, where it was a 500 with the SQL.
- Fixed: a record's page asked for its history, and got a 404, with the activity log off.

## admin/v0.1.0-alpha.15 (2026-12-15)

- Fixed: the list's search box lost what was typed while a search started: a space before a pause ("french press" became "frenchpress"), or a letter typed at that moment. Edge no longer shows a second eye in the sign-in page's password field.

## admin/v0.1.0-alpha.14 (2026-12-15)

- More names are checked at startup: `Meta.DefaultSort` and `Meta.Search` against the model (a typo there failed the list in SQL when someone opened or searched it), a `Slug`'s source and a `Repeater`'s `ItemLabel` against the form, and the column a `Count` or `CountPerDay` widget reads. `admin:doctor` also checks the tables and columns `Unique` rules and `BelongsToMany` pivots name. `widget.Spec` gains `Column`.
- Fixed: a search in a `Translatable` column matched the stored JSON, so a language code or a brace found every record. It now matches the text of each content language, in text and JSON columns; on PostgreSQL this needs version 16 or later. By [OpenDeernet](https://github.com/OpenDeernet) in [#10](https://github.com/tungstengo/tungsten/pull/10).
- A plugin starter (`examples/plugin-starter`): a small complete plugin, with its own table, a resource, a page, a dashboard widget, a setting, a banner and tests, to copy with `gonew` and rename.

## plugins/queue/v0.1.0-alpha.3 (2026-12-15)

- Security: with roles on, the queue monitor's page and the system health page let every role in, not only the super role as their docs say. Both now follow `admin.Super` first, and `Can` narrows it further.

## plugins/health/v0.1.0-alpha.3 (2026-12-15)

- Security: with roles on, the queue monitor's page and the system health page let every role in, not only the super role as their docs say. Both now follow `admin.Super` first, and `Can` narrows it further.

## plugins/backup/v0.1.0-alpha.2 (2026-12-14)

- On a public demo, the shared accounts see the backups listed but cannot download them.

## admin/v0.1.0-alpha.13 (2026-12-14)

- Public demos: a user signed in with one of `Config.DemoAccounts` may try everything but the account itself. The panel refuses their profile changes and two-factor setup and sends no reset link for a demo account's email; the backups plugin lists backups to them without download links. Plugins ask with `admin.IsDemoAccount(r)`. `demo-app` has a Dockerfile and an entrypoint that serves it from a freshly seeded database for an hour at a time.
- Fixed: a table column, detail column or form field naming a column the model lacks (a typo such as `"nmae"`) now stops the app at startup with the resource and the name, as the docs said; before, the column showed empty and the field failed on save. Layout markers, BelongsToMany, Media and shared Tags, which keep their data elsewhere, need no column.

## admin/v0.1.0-alpha.12 (2026-12-14)

- Large tables: the menu's record counts come from `/api/totals`, which counts and reads no rows. Every page used to load the dashboard for them, and its latest records sort each table by `created_at`, a full scan where that column has no index (about 230 ms a page on 1,000,000 rows in SQLite, against 31 ms for the count).
- Large tables: a save no longer makes every user's counts out of date. Only its author is given counts computed after it; others see it within the cache's 15 seconds, like a write from outside the panel, and requests that need the same count at once share one query. With many people saving on a table of a million rows, every save used to cost each of them a full COUNT.
- Fixed: changing one's password on the profile page signed that browser out too, as the new hash was written as a plain column. It now goes through Laravel for Go's `auth.UpdatePassword`: that browser stays signed in, every other session and remember-me cookie ends. The access docs say how long a session lasts.
- Large tables: the dashboard's latest records are found by an integer `id`, through the primary key index, instead of sorting the table by `created_at`, which is often not indexed; a key that need not grow, such as a UUID, still goes by `created_at`.
- `admin:doctor` checks the panel against the database it runs on: every migration of the panel and its plugins has run, and every resource's table exists and has a column for each field of its model. It names each problem with what to do, exits with status 1 when it finds one (for deploy scripts), and prints JSON with `--json`.

## admin/v0.1.0-alpha.11 (2026-12-13)

- Fixed: a `BelongsTo` field, column or filter, an action form's field, a setting or a `Relations()` entry naming a resource that is not registered now stops the app at startup with the resource and the slug, and so does a filter on a column the model lacks, as the docs said; before, each failed only when someone opened that screen.
- AI agents: the installer and `laravel admin:skills` list the panel's skill in the app's `AGENTS.md`, which tells agents which skills to load; the skill covers the official plugins, `widget.Count`, `action.Redirect`, every field, column and setting, and common errors, and a test holds it to the code. The site serves `/llms.txt`, and the docs have a page on building with AI agents.

## admin/v0.1.0-alpha.10 (2026-12-13)

- A signed-in user the panel refuses sees the plugins' banners above the refusal, so an admin impersonating someone who may not use the panel finds "Back to my account" at `/admin` instead of a bare 403.
- Dashboard lines lead with a column that says something (a log's message, not its level badge) and show when the record was created.
- The installer gives each generated resource a menu icon guessed from the model's name, and names with a letter such as "Ü" are labelled right.
- The hosted demo shows the system health and log viewer plugins, and keeps its cache in the database.

## plugins/health/v0.1.0-alpha.2 (2026-12-13)

- System health plugin: `health.New().Skip("queue", "scheduler")` leaves out checks an app has no use for, which would otherwise fail for good.

## admin/v0.1.0-alpha.9 (2026-12-13)

- Docs: a compatibility table (panel, Laravel for Go, Go, databases, and the panel release each official plugin needs) and a compatibility policy for plugin authors.
- Fixed: models with embedded structs (`db:",embed"`, or embedded anonymously) map to the columns Laravel for Go uses (`total_amount`), so their columns can be form fields, table columns and filters; contract tests hold the panel's model mapping to the framework's on each database.
- CI compares the public API of the panel and of each official plugin with its last release on every change, and fails on a breaking change the changelog does not name (`scripts/apidiff.sh`).
- A nightly CI job tests every module against the newest Laravel for Go and Go on SQLite, PostgreSQL and MySQL, and opens an issue when that fails (`scripts/compat.sh` to try a version locally).

## admin/v0.1.0-alpha.8 (2026-12-13)

- Fixed: a label made from a column name that starts with a letter such as "ü" (`ürün_adı`) showed a broken character; a value of a Go number type other than int, int64 or float64 (int32 from a driver, float32) could not be saved; options given as a map came in a different order on each load when two labels were equal.
- Internal: rate limits and the sign-in calls go through `admin/internal/lg`, so a change to those Laravel for Go APIs in the beta is fixed in one place; a create and an update share one save path (fields, media, tags, links and uploads in one transaction).
- `widget.Count(label, resource)` and `widget.CountPerDay(label, resource, column, days)` count the records of a resource that the user's list shows (its `Query`, tenant and `Can`, trashed ones left out) and show only to users who may view it; the demo and examples use them. `CountStat` and `PerDay` still read the whole table.
- Sign-in: a browser that signed in as an account before skips that account's hourly count of wrong passwords, which anyone could fill to keep the owner out; filling it is logged as a warning.
- `Config.ImageSources` (`ADMIN_IMAGE_SOURCES`) limits the images the panel loads to your own site and the origins you list, instead of any https address. `DemoAccounts` set with `APP_ENV=production` log a warning at start.
- Accessibility: the faint text colour meets WCAG AA contrast (4.5:1) in every built-in theme, light and dark; the keyboard shortcuts window keeps focus inside it and gives it back when it closes.
- Tests of their own for the field, column, filter, action, page and widget packages, for `TimeBucket` on each database, and for the UI's money and content-language code.

## plugins/impersonate/v0.1.0-alpha.1 (2026-12-12)

- The impersonation plugin (`plugins/impersonate`): a "Sign in as" row action for the app's users resource, a banner with "Back to my account" while it lasts, no nesting, oneself refused, each start and return logged at warning level; the super role's by default, narrowed with `Allow`.

## plugins/backup/v0.1.0-alpha.1 (2026-12-12)

- The backups plugin (`plugins/backup`): the database copied every day and on demand (SQLite with VACUUM INTO, PostgreSQL and MySQL with their dump tools), gzipped onto a disk, the last 7 kept, listed to download; the super role's by default.

## plugins/logs/v0.1.0-alpha.1 (2026-12-12)

- The log viewer plugin (`plugins/logs`): the app's warnings and errors from its server and workers, through Laravel for Go's log handler hook, buffered and written by a tick, searchable and filtered by level, kept 14 days.

## plugins/health/v0.1.0-alpha.1 (2026-12-12)

- The system health plugin (`plugins/health`): the database, cache, disk, queue, scheduler and production settings checked when the page opens, with memory, uptime and the running build.

## plugins/queue/v0.1.0-alpha.2 (2026-12-12)

- Needs the panel's alpha.7. Nothing else changed.

## admin/v0.1.0-alpha.7 (2026-12-12)

- A Media field without `.Disk(...)` failed on its first upload (`storage.Use("")` panics). It now uses the `public` disk, as a File field does, and every disk lookup goes through one helper that takes "" as the app's default disk.
- An app without an authentication guard on its web routes now gets an error naming what to add on its first visit to the sign-in page, not a recovered panic at the first password.
- `admin.Super`: the rule a page without `Can` follows (the super role with roles on, everyone the panel lets in without), for plugins' pages and endpoints.
- `action.Redirect` sends the browser to a path on this site after an action or a page form; `Registry.Banner` and `Registry.Path` for plugins; `admin.PassedTwoFactor` for code that signs a user in on another proof.

## plugins/queue/v0.1.0-alpha.1 (2026-12-12)

- The first official plugin, the queue monitor (`plugins/queue`): the default queue's counts, failed jobs with Retry, jobs per hour, the scheduler's heartbeat and each scheduled task's runs.

## admin/v0.1.0-alpha.6 (2026-12-12)

- Plugins reach the app's own Laravel for Go registrar with `Registry.App()`, for event listeners, scheduled tasks, commands and jobs.
- A bar chart with more columns than room for their labels shows every few, as a line chart does.

## admin/v0.1.0-alpha.5 (2026-12-12)

- Uploads no save used are deleted after 24 hours: the panel notes each upload in `admin_uploads` (run `migrate`), marks it when a save puts it in a record, and an hourly scheduled task (`admin:prune-uploads` by hand) deletes the rest, after looking for the path in every File field and the media table. Files uploaded before this are never touched. One user may upload 500 MB a day (`UploadQuotaMB`, `ADMIN_UPLOAD_QUOTA_MB`).
- Exports and imports (10 a minute each) and dashboards, widgets and pages (60 a minute) are rate-limited per user and address, so one source cannot keep the database busy; people sharing an account do not use up each other's.

## admin/v0.1.0-alpha.4 (2026-12-12)

- The panel checks the CSRF token on every write itself, so an app that takes `ValidateCSRFToken` out of its web group no longer takes it from the panel. Failed sign-ins are now limited per address (20 a minute) and per account (30 an hour) as well as per email and address (5 a minute).
- A write that breaks a unique index (a second user with the same email, say) answers as the form's error on that field instead of the database's message. The installer's Users resource checks that the email is unique and asks for a password of at least 8 characters on create, and its next steps, like the docs, say how to get a first user.
- On a record page, a click on a picture (a Media column or a gallery) opens it large over the page instead of in a new tab: the arrow keys step through the others, Escape closes it, and the original is one link away. Other files still open in the browser.

## admin/v0.1.0-alpha.3 (2026-12-11)

- Second security review: `admin.CanView` also asks the resource's own `Can`; the profile page refuses `id`, the timestamps, `deleted_at` and uploads at startup, and an action's form refuses uploads; the notification bell drops a stored link that is not a same-site path or http(s); lists and the dashboard clean rich text columns, and the dashboard's latest records show a Translatable value in the user's language instead of its JSON. `SECURITY.md` says that `CountStat` and `PerDay` read the whole table and that a page's widgets follow the page's `Can`.

## admin/v0.1.0-alpha.2 (2026-12-11)

- Security review fixes: a translatable rich text is cleaned per language on the way to the editor and the record page; a File field takes only the record's own files and uploads its user made for it, as Media does (upload names are signed); uploads are limited to 60 a user a minute; with roles on, a dashboard widget without `VisibleTo` is the super role's (`admin.CanView` ties one to a resource); plugin endpoints send `Cache-Control: no-store`; `admin.Notify` takes only same-site paths and http(s) links; a form that would write `id`, timestamps or `deleted_at` stops the app at startup. `SECURITY.md` now says that row visibility belongs in `Query`, and what the panel relies on the app for.

## admin/v0.1.0-alpha.1 (2026-12-11)

First public release of the admin panel (`github.com/tungstengo/tungsten/admin`). parity, which used to live here, has [its own repository](https://github.com/tungstengo/parity).

- Resources described in Go (`admin.Base[T]`): list with search, sorting, filters, tabs with counts, totals, saved views, column toggles; forms with sections, tabs, steps, repeaters, key-value pairs, rich text, uploads and galleries; detail pages with related records; bulk, row and header actions with forms; trash; CSV import and streamed CSV export; activity log; dashboard widgets.
- Own pages (`page.New`), notifications, settings, profile page, password reset, two-factor sign-in, a role matrix (`Config.Roles`), tenants (`Config.Tenancy`), plugins (`Config.Plugins`) and the `admin.RecordChanged` event.
- Every optional resource method is checked at startup, as are actions without a handler and resource slugs.
- Large tables: the list reads only its page (ids from an index, then those rows); counts, totals and widgets are cached for 15 seconds, and a user's own write makes them out of date for that user. Measured on 1,000,000 rows (`bench/README.md`).
- Money (integer cents, formatted by currency), Time and CheckboxList fields; the activity log shows them readably and no longer reports JSON values that only differ in key order as changes.
- Editable table cells (`column.X(...).Editable()`), saved through the form field with its rules and permissions.
- Excel export next to CSV: a streamed workbook with numbers, amounts and dates as real values and the header frozen; 100,000 rows in 9 s with the server at 48 MB.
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
