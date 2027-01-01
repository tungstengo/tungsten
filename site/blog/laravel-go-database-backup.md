---
date: 2026-12-28
topics: Go, Laravel for Go, Backups
search-title: Back up a Laravel Go database: SQLite, Postgres, MySQL
description: Daily database backups for a Laravel for Go app, kept on a disk and listed in the admin panel to download, with the restore commands for each database.
image: database-backup
image-alt: The Backups page of the panel: the last backup and how many are kept, Back up now, and the list of backups with their sizes
caption: The Backups page in the demo app.
lead: A backup every night, the last seven kept, on a disk you choose. And the part most guides leave out: how to put one back.
---

# Back Up a Laravel Go Database: SQLite, PostgreSQL and MySQL

A backup has two halves. Making one is the easy half. Putting one back, on a bad day, with the app stopped and someone waiting, is the half that decides whether you had a backup at all.

This post does both for a Laravel for Go app, with the backups plugin of [Tungsten](https://github.com/tungstengo/tungsten), the admin panel I am building for Laravel for Go. Tungsten is in public alpha, and Laravel for Go is in beta.

## Install it

In an app that already has the panel ([the tutorial](../laravel-go-admin-panel-tutorial/) sets one up):

```shell
go get github.com/tungstengo/tungsten/plugins/backup
```

```go
c.Plugins = []admin.Plugin{backup.New()}
```

No migration: backups are files on a disk. **Backups** is in the menu's **System** group.

## How a backup is made

- **SQLite** is copied with `VACUUM INTO`: a consistent copy while the app keeps writing, with nothing to install.
- **PostgreSQL** uses `pg_dump --format=custom` and **MySQL** `mysqldump --single-transaction`. The client tools must be on the server's `PATH`. Without them the backup fails and says which is missing.

The database's password reaches `pg_dump` or `mysqldump` in a temporary file only the app's user can read. It is never on the command line or in the environment, where other users of the server may see it.

A backup runs every day at 03:00 UTC through the scheduler, from the page's **Back up now**, or from `go run . backup:run`. Each one is gzipped and named by its time. After each backup, those past the last 7 are deleted. Backups made with the button are counted apart, so pressing it many times deletes no daily backup.

## Keep them off the server

The default disk is `local`, which is the server the database is on. A disk elsewhere survives that server:

```go
backup.New().
    Disk("s3").
    At("01:30").
    Keep(14)
```

## Who may download one

A backup is the whole database, password hashes included. With the panel's roles on, only the super role may make, list and download them. Without roles the panel cannot tell its users apart, so nobody may until you say who:

```go
backup.New().Can(func(r *web.Request) error {
    return auth.Allow(models.CurrentUser(r).IsAdmin)
})
```

## Putting one back

There is no Restore button, on purpose: a button that overwrites the database is one click from a disaster. Download a backup, stop the app, then:

- **SQLite:** `gunzip` the backup to a file of its own and check it: `sqlite3 restored.sqlite "pragma integrity_check"` says `ok`. Only then move the database file and the `-wal` and `-shm` files beside it out of the way, and put the restored file in the database file's place. A `-wal` left from before is written over the backup when the app opens it. It brings back what you are undoing, with no error.
- **PostgreSQL:** `gunzip` it, then `pg_restore --clean --if-exists --no-owner -d <url> backup.pgdump`.
- **MySQL:** `gunzip` it, then `mysql <database> < backup.sql`.

Use client tools at least as new as the server: `pg_dump` refuses a server newer than itself.

Try a restore before you need one. Ours are tried: every change to Tungsten backs up a PostgreSQL, a MySQL and a SQLite database and restores each with these commands.

The plugin's page in the docs is [Backups](../../docs/backups/).
