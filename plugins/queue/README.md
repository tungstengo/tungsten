# Queue monitor for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin: the queue and the scheduler of a Laravel for Go app, in its admin panel.

- **Queue page:** jobs pending, delayed and running on the default queue; failed jobs; whether the scheduler runs and when it last did; jobs and failures per hour over the last 24 hours; each job's count, failures and average time; each scheduled task's last run.
- **Failed jobs:** every job that failed for good, newest first, searchable (its payload too), with **Retry** (back onto its queue, one or many) and Delete.
- **Scheduled tasks:** each run of each task, with its status (OK, failed, skipped), duration and error, kept for 14 days.

```sh
go get github.com/tungstengo/tungsten/plugins/queue
```

```go
import queuepanel "github.com/tungstengo/tungsten/plugins/queue"

admin.New(func(c *admin.Config) {
    c.Plugins = []admin.Plugin{queuepanel.New()}
})
```

Then `go run . migrate`. It reads the database queue's `failed_jobs` table, which a new app's `create_jobs_table` migration makes, and adds three tables of its own: `queue_panel_runs`, `queue_panel_jobs` and `queue_panel_state`.

## How it knows

- Job counts come from the queue's own `JobProcessed` event, task runs from the scheduler's `TaskFinished` and `TaskSkipped`: workers and `schedule:run` record them as they go, on any queue driver. The pending, delayed and running counts come from the driver (the database and Redis drivers count; a driver that cannot says so).
- The scheduler's heartbeat is a task the plugin schedules every minute. With **Scheduler** showing more than two minutes, `schedule:run` is not in cron.
- A daily task deletes runs and counts older than 14 days.

## Who sees it

Without more, the panel's own rules: with roles on, the resources are in the role matrix and the page is the super role's; without roles, everyone the panel lets in. A failed job's payload may hold personal data; to narrow it:

```go
queuepanel.New().Can(func(r *web.Request) error {
    return auth.Allow(models.CurrentUser(r).IsAdmin)
})
```

Failed jobs cannot be created or edited from the panel, and task runs are read-only.
