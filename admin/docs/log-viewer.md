# Log viewer

The log viewer keeps the app's warnings and errors, from its web server and its queue workers, in the database and lists them in the panel. Who changed which record is another log, the panel's own [activity log](pages-and-settings.md#activity-log).

![The Logs list: level badges, messages and when each was logged, with a level filter](https://tungstengo.com/static/img/plugin-logs-light.webp)

## Install

```shell
go get github.com/tungstengo/tungsten/plugins/logs
```

```go
c.Plugins = []admin.Plugin{logs.New()}
```

Then `go run . migrate`, for one table, `log_entries`. **Logs** is in the menu's **System** group.

## What it shows

Each record's level, message, fields and host, newest first. Its fields include what the framework adds in the app's own log: the request's id, the command, job or task it came from, and your log context. Search covers the message and the fields; filters pick a level and a span of days. Open a record to read its fields, and delete what is dealt with. Nothing is written from the panel.

## How it works

- It sees every record through Laravel for Go's log handler hook and passes each one on, so the app's own channels (`stderr`, `daily`) are unchanged.
- Records at or above the level go into a buffer in memory. A tick in each `serve` and `queue:work` process writes them every 2 seconds, and once more when the process stops. Logging never waits for the database.
- What `schedule:run` and commands you run by hand log is not kept, as those processes end without writing it: look in the app's own log. What a job they put on the queue logs is kept, as the worker writes it, and so is the log of a command of yours with [ticks](https://laravel.com/go/docs/tasks#ticks).
- A write that fails is dropped, not retried, and the app's own log hears of it once, until one goes well again: a database that is down does not fill either log with errors about itself. A buffer that overflows (2,000 records) drops the oldest and then logs how many it dropped.
- A level of your app's own is kept under the standard one below it: `slog.LevelError + 4` is an error, for the filter and the Errors tab too.
- Fields are kept as JSON, with groups as dotted keys (`payment.err`). A model or another struct is kept as its own JSON: a field tagged `json:"-"`, as a generated model's password is, is left out. Without such a tag it is kept: give a type that holds a secret the tag, or a [`LogValue`](https://pkg.go.dev/log/slog#LogValuer) method that says what to log of it.
- A daily scheduled task deletes records older than the keep time, so the scheduler must run.

## Options

| Option | Default | |
| --- | --- | --- |
| `Level(slog.Level)` | `slog.LevelWarn` | The lowest level kept; `slog.LevelInfo` keeps info too, and many more rows |
| `Keep(time.Duration)` | 14 days | How long records are kept |
| `Can(func(*web.Request) error)` | none | Who may read and delete them, on top of the panel's rules |

```go
logs.New().
    Level(slog.LevelInfo).
    Keep(30 * 24 * time.Hour).
    Can(func(r *web.Request) error {
        return auth.Allow(models.CurrentUser(r).IsAdmin)
    })
```

> Without `Can` and without [roles](roles.md), **everyone the panel lets in reads the logs**, exports included. Logs may hold personal data, and secrets that slipped into a message: if your panel has users who do not debug the app, set `Can`. With roles on the list is in the role matrix, closed to a role until you tick it.

## In production

- With several servers, each writes its own records; the **Host** column, hidden until you show it, names the machine.
- A message longer than 4,000 bytes is cut there (4,000 English letters, fewer in other scripts), and of fields longer than 64 KB together the first 32 KB are kept. Bytes that are not text are replaced, as PostgreSQL would refuse the whole write for one of them.
- The [impersonation](impersonation.md) plugin logs each start and return at warning level, so the viewer keeps that trail.

[Versions](versions.md#compatibility) lists the plugin's current release and the panel release it needs.
