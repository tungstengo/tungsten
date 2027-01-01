# Backups

The backups plugin copies the database onto a disk every day and on demand, keeps the last few, and lists them in the panel to download.

![The Backups page: the last backup and how many are kept, Back up now, and the list of backups with their sizes](https://tungstengo.com/static/img/plugin-backups-light.webp)

## Install

```shell
go get github.com/tungstengo/tungsten/plugins/backup
```

```go
c.Plugins = []admin.Plugin{backup.New()}
```

No migration: backups are files on a disk. **Backups** is in the menu's **System** group. If your panel has no [roles](roles.md), say [who may](#who-may) make and download them: until then nobody does.

## How a backup is made

- **SQLite** is copied with `VACUUM INTO`: a consistent copy while the app keeps writing, with nothing to install.
- **PostgreSQL** uses `pg_dump --format=custom` and **MySQL** `mysqldump --single-transaction`. The database's client tools must be on the server's `PATH`; without them the backup fails and says which is missing. `mysqldump` connects as the app does, over TCP and to port 3306 when the address names none, also for `localhost`: never through a Unix socket.
- The database's password reaches `pg_dump` or `mysqldump` in a temporary file only the app's user can read (`PGPASSFILE`, `--defaults-extra-file`), deleted when the backup is done: never on the command line or in the environment, which other users of the server may see. An `sslpassword` in the address goes the same way (`PGSERVICEFILE`); with a PostgreSQL service of your own (`service=` or `PGSERVICE`), put it in the service's file instead: the backup fails and says so. Where the app gives each connection its password with `cfg.Database.Password`, such as a short-lived token, the backup asks for one too.
- **TLS to MySQL or MariaDB** is for `mysqldump`'s own option files to say, under `[mysqldump]`: it does not read `tls=` in the app's address. MySQL's client goes on without TLS where the server offers none, unless told otherwise: `ssl-mode=VERIFY_IDENTITY`, with `ssl-ca`. MariaDB's client does not know `ssl-mode`: since 11.4 it checks the server's certificate by itself, before that `ssl-verify-server-cert` asks for it.
- With MySQL's client, a server that takes the password as it is (`allowCleartextPasswords=true` in the address, as with the short-lived tokens of some clouds) needs `enable-cleartext-plugin` there too, and never without that `ssl-mode`: the password could go out unencrypted.
- `~/.my.cnf` and `~/.mylogin.cnf`, in the home directory of the app's user, are read last: a password in one of them wins over the app's.
- Each backup is gzipped onto the disk, named by its time in UTC to the millisecond: `backups/2026-12-13-030000.000.sqlite.gz` (`.pgdump.gz` for PostgreSQL, `.sql.gz` for MySQL). Two backups of the same moment keep apart. Other files in `backups/` are left alone: only those with such a name are listed, counted and deleted.
- A backup runs every day at 03:00 UTC through the scheduler, from the page's **Back up now**, or from `go run . backup:run`. **Back up now** answers as soon as the copy is made, or after 20 seconds; the copy of a large database then goes on, and is listed on the page when it is done. One made with the button that fails is on the page and in the app's log; a daily one that fails is in the app's log alone, so look now and then that the newest on the page is of last night. After each backup, those past the last 7 are deleted. Backups made with the button have `-manual` after the time in their name and are counted apart: the last 7 of them are kept beside the last 7 others, so pressing it many times deletes no daily backup; those of `backup:run` count with the daily ones. Where several servers run the scheduler, each makes a daily backup: `Keep(7)` with two of them holds three days and a half.

## Options

| Option | Default | |
| --- | --- | --- |
| `Disk(name)` | `"local"` | The disk backups go to; one off the server, such as `s3`, survives it |
| `At("HH:MM")` | `"03:00"` | The daily backup's time, UTC; `""` turns the daily backup off and leaves the button and the command |
| `Keep(n)` | 7 | How many backups are kept, at least 1; those made with the button are counted apart |
| `Can(func(*web.Request) error)` | the super role | Who may make, list and download backups |

```go
backup.New().
    Disk("s3").
    At("01:30").
    Keep(14)
```

`(*backup.Plugin).Run(ctx)` makes a backup from code of your own and returns its path on the disk.

## Who may

A backup is the whole database, password hashes included. With [roles](roles.md) on, only the super role may make, list and download them, unless `Can` says otherwise. Under [Tenancy](tenancy.md#roles-and-tenants) too a backup holds every tenant's data, so nobody of one tenant should have that role.

Without roles the panel cannot tell its users apart, so nobody may until `Can` says who. The page then shows how the backups stand and what is missing; the daily backup and `backup:run` go on.

```go
backup.New().Can(func(r *web.Request) error {
    return auth.Allow(models.CurrentUser(r).IsAdmin)
})
```

`Can(admin.Super)` lets in everyone who may use the panel, for a panel whose users are all owners.

Downloads go through the panel's sign-in and answer only for a name the list gives.

On a public demo, a visitor signed in with one of `Config.DemoAccounts` sees the list without download links, and a download is refused ([A public demo](access.md#a-public-demo)).

## Restoring

Restoring is left to you, on purpose: a button that overwrites the database is one click from a disaster. Download a backup, stop the app, then:

- SQLite: `gunzip` the backup to a file of its own and check it: `sqlite3 restored.sqlite "pragma integrity_check"` says `ok`. Only then move the database file **and the `-wal` and `-shm` files beside it** out of the way, and put the restored file in the database file's place. A `-wal` left from before is written over the backup when the app opens it: it brings back what you are undoing, with no error, or leaves a file that does not open. Keep the files you moved until the app runs on the restored ones: a download that broke off shows when it is unzipped, and by then they may be all you have.
- PostgreSQL: `gunzip` it, then `pg_restore --clean --if-exists --no-owner -d <url> backup.pgdump`. It replaces the tables that are there and works on an empty database too.
- MySQL: `gunzip` it, then `mysql <database> < backup.sql`.

Try a restore before you need one: a backup is only as good as the last time it was restored. Ours are: every change to Tungsten backs up a PostgreSQL, a MySQL and a SQLite database and restores each with these commands, the first two also into an empty database.

Use client tools at least as new as the server: `pg_dump` refuses a server newer than itself.

[Versions](versions.md#compatibility) lists the plugin's current release and the panel release it needs.
