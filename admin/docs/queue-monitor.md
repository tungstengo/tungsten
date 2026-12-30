# Queue monitor

The queue monitor shows the queue and the scheduler of a Laravel for Go app in its panel: how many jobs wait, which failed and why, how many ran each hour, and whether the scheduler runs at all.

![The Queue page: pending, delayed, running and failed jobs, the scheduler's last run, and jobs and failures per hour](https://tungstengo.com/static/img/plugin-queue-light.webp)

## Install

```shell
go get github.com/tungstengo/tungsten/plugins/queue
```

```go
import queuepanel "github.com/tungstengo/tungsten/plugins/queue"

admin.New(func(c *admin.Config) {
    c.Plugins = []admin.Plugin{queuepanel.New()}
})
```

Then `go run . migrate`. The plugin adds three tables, `queue_panel_runs`, `queue_panel_jobs` and `queue_panel_state`, and reads the `failed_jobs` table that a new app's `create_jobs_table` migration makes. Its pages are in the menu's **Queue** group.

## What it shows

- **Queue**, a page: the default queue's jobs pending, delayed and running; failed jobs; when the scheduler last ran; jobs and failures per hour over the last 24 hours; each job's runs, failures and average time; each scheduled task's last run. A task shows as skipped there only if it has never run: with several servers, `OnOneRunner` skips it on all but one, each time.
- **Failed jobs**, a list of every job that failed for good, newest first (Laravel Cloud's managed queues keep theirs in the Cloud dashboard, not here). Search covers the error and the payload, which holds the job's name and data. **Retry** puts a job back onto its queue with a fresh attempt count, one row or many at once; the queue then removes it from the list. Delete removes it for good. Failed jobs cannot be created or edited from the panel.
- **Scheduled tasks**, a read-only list of each run of each task: its status (OK, failed or skipped), duration, schedule and error, filtered by status and day.

## How it knows

- Job counts come from the queue's own `JobProcessed` event and task runs from the scheduler's `TaskFinished` and `TaskSkipped`, so workers and `schedule:run` record them as they go, on any queue driver with workers. The `sync` driver runs a job where it is dispatched, with no worker and no event, so its jobs are not counted. A job that is released or retried counts once, when it ends.
- The pending, delayed and running counts come from the queue driver. The database, Redis and SQS drivers and Laravel Cloud's queues count; with a driver that cannot, the page says so under the number.
- The scheduler's heartbeat is a task the plugin schedules every minute. When **Scheduler** shows more than two minutes, `schedule:run` is not in cron.
- A daily task deletes task runs and hourly counts older than 14 days.

## Who sees it

Without more, the panel's own rules apply: with [roles](roles.md) on, the two lists are in the role matrix and the page is the super role's; without roles, everyone the panel lets in sees them. A failed job's payload may hold personal data. `Can` narrows the whole monitor, on top of the panel's rules:

```go
queuepanel.New().Can(func(r *web.Request) error {
    return auth.Allow(models.CurrentUser(r).IsAdmin)
})
```

## In production

- Run a worker (`queue:work`) and `schedule:run` every minute, as the app needs anyway; without them the counts and the heartbeat stay still.
- The [system health](system-health.md) page checks the queue and the scheduler too; the two plugins can run side by side.

[Versions](versions.md#compatibility) lists the plugin's current release and the panel release it needs.
