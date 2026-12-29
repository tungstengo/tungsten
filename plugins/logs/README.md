# Log viewer for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin: the app's warnings and errors, from its web server and its queue workers, kept in the database and listed in the panel. Search the message and the fields, filter by level and day, open one to read its fields, delete what is dealt with. Its page in the docs: [tungstengo.com/docs/log-viewer](https://tungstengo.com/docs/log-viewer/).

```sh
go get github.com/tungstengo/tungsten/plugins/logs
```

```go
c.Plugins = []admin.Plugin{logs.New()}
```

Then `go run . migrate` (one table, `log_entries`).

## How it works

- It sees every record through Laravel for Go's log handler hook and passes each one on: the app's own channels (`stderr`, `daily`) are unchanged.
- Records at or above the level (warning unless `Level` says otherwise) go into an in-memory buffer; a tick writes them every 2 seconds, in each `serve` and `queue:work` process, and once more when the process stops. Logging never waits for the database, and a database that is down fills neither log with errors about itself: a write that fails is dropped and reported once, and a buffer that overflows (2,000 records) drops the oldest and says how many.
- Fields are kept as JSON, with groups as dotted keys (`payment.err`). A struct is kept as its own JSON: a field tagged `json:"-"` is left out.
- A daily scheduled task deletes records older than 14 days (`Keep`), so the scheduler must run.

## Options

```go
logs.New().
    Level(slog.LevelInfo).            // keep info too
    Keep(30 * 24 * time.Hour).        // 30 days
    Can(func(r *web.Request) error {  // logs may hold personal data
        return auth.Allow(models.CurrentUser(r).IsAdmin)
    })
```

Without `Can` the viewer follows the panel's rules: with roles on it is in the role matrix. Records can be read and deleted, never written from the panel.
