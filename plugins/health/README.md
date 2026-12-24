# System health for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin: a page that checks, when it opens, whether what a Laravel for Go app depends on works. Its page in the docs: [tungstengo.com/docs/system-health](https://tungstengo.com/docs/system-health/).

| Check | How |
| --- | --- |
| Database | Counts the migrations table; warns when a query takes over 200 ms |
| Cache | Puts a value in the default store, reads it back, forgets it; warns about an `array` or `memory` store in production |
| Storage | Writes a file to the default disk, reads it back, deletes it |
| Queue | Checks the default connection; counts pending, delayed and running jobs; warns when the oldest pending job has waited over 10 minutes |
| Scheduler | A task the plugin schedules every minute; fails when it has never run or not for 2 minutes |
| Production settings | In production, fails with `APP_DEBUG` on or an `APP_URL` without https |

Beside the checks: checks passing, heap memory, uptime, goroutines, and the running build (Go version, system, commit, the Laravel for Go and panel versions).

```sh
go get github.com/tungstengo/tungsten/plugins/health
```

```go
c.Plugins = []admin.Plugin{health.New()}
```

Then `go run . migrate` (one table, `health_state`, for the scheduler's heartbeat). Laravel for Go's own `/up` stays what a load balancer should ask; this page is for people.

The page follows the panel's rules for pages: with roles on it is the super role's. `health.New().Can(func(r *web.Request) error { ... })` narrows it further.

An app that runs no queue worker or scheduler leaves those checks out; otherwise the scheduler check fails for good, and the queue check warns once jobs wait. Without the scheduler check no heartbeat is scheduled:

```go
health.New().Skip("queue", "scheduler")
```
