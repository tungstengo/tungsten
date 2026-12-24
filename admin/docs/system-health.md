# System health

The system health page checks, each time it opens, whether what the app depends on works: the database, the cache, the default disk, the queue, the scheduler and the settings that matter in production.

![The System health page: checks passing, memory, uptime and goroutines above each check with its status, what it found and how long it took](https://tungstengo.com/static/img/plugin-health-light.webp)

## Install

```shell
go get github.com/tungstengo/tungsten/plugins/health
```

```go
c.Plugins = []admin.Plugin{health.New()}
```

Then `go run . migrate`, for one table, `health_state`, which holds the scheduler's heartbeat. The page is in the menu's **System** group.

## The checks

| Check | How | Warns or fails when |
| --- | --- | --- |
| Database | Counts the `migrations` table | A warning when the query takes over 200 ms; a failure when it errors |
| Cache | Puts a value in the default store, reads it back and forgets it | A failure when the value does not come back; a warning for an `array` or `memory` store in production, which servers and processes do not share |
| Storage | Writes a file to the default disk, reads it back and deletes it | A failure when writing or reading fails; a warning when deleting does |
| Queue | Checks the default connection and counts pending, delayed and running jobs | A failure when it cannot connect; a warning when the oldest pending job has waited over 10 minutes |
| Scheduler | Reads the heartbeat of a task the plugin schedules every minute | A failure when it has never run or not for 2 minutes |
| Production settings | Reads `APP_DEBUG` and `APP_URL`, in production only | A failure with `APP_DEBUG` on or an `APP_URL` without https |

Beside the checks the page shows how many passed, heap memory, uptime, goroutines, and the running build: the Go version, the system, the commit, and the Laravel for Go and panel versions.

## Options

An app that runs no queue worker or scheduler leaves those checks out; otherwise the scheduler check fails for good, and the queue check warns once jobs wait. Without the scheduler check, the plugin schedules no heartbeat. A name that is not a check stops the app at startup.

```go
health.New().Skip("queue", "scheduler")
```

Without `Can` the page follows the panel's rules for pages: with [roles](roles.md) on it is the super role's, without them it is everyone's the panel lets in. `Can` narrows it:

```go
health.New().Can(func(r *web.Request) error {
    return auth.Allow(models.CurrentUser(r).IsAdmin)
})
```

## In production

- Laravel for Go's own `/up` stays what a load balancer should ask: it says whether the app started. This page is for people, and runs every check each time it opens.
- `health.Run(ctx)` runs every check, skipped ones included, and returns the results, for an endpoint, a command or a scheduled task of your own.
- `admin:doctor` checks the panel's own setup from the command line ([Production](production.md)).

[Versions](versions.md#compatibility) lists the plugin's current release and the panel release it needs.
