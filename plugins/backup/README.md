# Database backups for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin: a copy of the database on a disk, made every day and on demand, the last few kept, listed in the panel to download. Its page in the docs: [tungstengo.com/docs/backups](https://tungstengo.com/docs/backups/).

```sh
go get github.com/tungstengo/tungsten/plugins/backup
```

```go
c.Plugins = []admin.Plugin{backup.New()}
```

- **SQLite** is copied with `VACUUM INTO`: a consistent copy while the app keeps writing, nothing to install.
- **PostgreSQL** uses `pg_dump --format=custom`, **MySQL** `mysqldump --single-transaction`: the database's client tools must be on the server's `PATH`. Without them the backup fails and says which is missing.
- Each backup is gzipped onto the disk as `backups/2026-12-13-030000.000.sqlite.gz` (`.pgdump.gz`, `.sql.gz`).
- Every day at 03:00 UTC through Laravel's scheduler (which must run), from the page's **Back up now**, or from `go run . backup:run`. After each one, backups past the last 7 are deleted; those made with the button (`-manual` in the name) are counted apart, so pressing it deletes no daily backup.

## Options

```go
backup.New().
    Disk("s3").      // a disk off the server survives it; local by default
    At("01:30").     // the daily backup's time, UTC; "" for none
    Keep(14).        // how many to keep, the button's counted apart
    Can(func(r *web.Request) error { ... })
```

A backup is the whole database, password hashes included. With roles on, only the super role may make, list and download them, unless `Can` says otherwise. Without roles nobody may until `Can` says who: the page then shows how the backups stand, and the daily backup goes on. `Can(admin.Super)` lets in everyone who may use the panel. Downloads go through the panel's sign-in and answer only for a name the listing gives. On a public demo, a visitor signed in with one of `Config.DemoAccounts` sees the list without download links, and a download is refused.

## Restoring

Left to you, on purpose: a button that overwrites the database is one click from a disaster. Download a backup, stop the app, then:

- SQLite: `gunzip` the backup to a file of its own and check it: `sqlite3 restored.sqlite "pragma integrity_check"` says `ok`. Only then move the database file **and the `-wal` and `-shm` files beside it** out of the way, and put the restored file in the database file's place. A `-wal` left from before is written over the backup when the app opens it: it brings back what you are undoing, with no error, or leaves a file that does not open. Keep the files you moved until the app runs on the restored ones: a download that broke off shows when it is unzipped, and by then they may be all you have.
- PostgreSQL: `gunzip` it, then `pg_restore --clean --if-exists --no-owner -d <url> backup.pgdump`. It replaces the tables that are there and works on an empty database too.
- MySQL: `gunzip` it, then `mysql <database> < backup.sql`.
