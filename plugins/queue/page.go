package queuepanel

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// page is the monitor's overview: the default queue's counts, the
// scheduler's heartbeat, jobs per hour, and each job and task at a glance.
func (p *Plugin) page() page.Page {
	return page.New("queue", "Queue").Group("Queue").Icon("layers").
		Description("Jobs waiting and failed, and whether the scheduler runs.").
		Can(p.allowed).
		Blocks(
			page.Widgets(
				sizeStat("Pending", "ready for a worker", func(s queue.Sizes) int64 { return s.Pending }),
				sizeStat("Delayed", "waiting for their time", func(s queue.Sizes) int64 { return s.Delayed }),
				sizeStat("Running", "taken by a worker now", func(s queue.Sizes) int64 { return s.Reserved }),
				widget.NewStat("Failed jobs", failedStat).DownIsGood(),
				widget.NewStat("Scheduler", schedulerStat).DownIsGood(),
			),
			page.Widgets(
				widget.Line("Jobs per hour", jobsPerHour("processed")).Description("Last 24 hours").Half(),
				widget.Bar("Failures per hour", jobsPerHour("failed")).Description("Last 24 hours").Half(),
			),
			page.Table("Jobs, last 24 hours", jobRows).With(
				column.Text("job").Label("Job"),
				column.Text("queue").Label("Queue"),
				column.Number("processed").Label("Ran"),
				column.Number("failed").Label("Failed"),
				column.Number("avg_ms").Label("Average ms"),
			).EmptyText("No job has run in the last 24 hours, or no worker runs."),
			page.Table("Scheduled tasks, last run", taskRows).With(
				column.Text("task").Label("Task"),
				column.Badge("status").Label("Status").Map(map[any]string{"ok": "OK", "failed": "Failed", "skipped": "Skipped"}).Tones(statusTones),
				column.Text("ran").Label("Ran"),
				column.Text("error").Label("Error"),
			).EmptyText("No scheduled task has run yet."),
		)
}

// sizeStat is one of the default queue's counts; a driver that cannot
// count (some can't) shows nothing rather than a wrong zero.
func sizeStat(label, hint string, pick func(queue.Sizes) int64) widget.Widget {
	return widget.NewStat(label, func(r *web.Request) (widget.Stat, error) {
		q := queue.From(r)
		sizes, ok, err := q.Sizes(r, q.DefaultConnection(), "")
		if err != nil {
			return widget.Stat{}, err
		}
		if !ok {
			return widget.Stat{Hint: lang.Get(r, "this queue driver cannot count its jobs")}, nil
		}
		return widget.Stat{Value: float64(pick(sizes)), Hint: lang.Get(r, hint)}, nil
	})
}

func failedStat(r *web.Request) (widget.Stat, error) {
	n, err := db.Table("failed_jobs").Count(r)
	if err != nil {
		return widget.Stat{}, err
	}
	return widget.Stat{Value: float64(n), Hint: lang.Get(r, "kept until retried or deleted")}, nil
}

type beatRow struct {
	At time.Time `db:"at"`
}

// schedulerStat is the minutes since the scheduler last ran the
// plugin's every-minute heartbeat: more than a couple means it is not
// running.
func schedulerStat(r *web.Request) (widget.Stat, error) {
	rows, err := db.Table(stateTable).WhereEq("key", "scheduler").Get[beatRow](r)
	if err != nil {
		return widget.Stat{}, err
	}
	if len(rows) == 0 {
		return widget.Stat{Hint: lang.Get(r, "has never run: add schedule:run to cron, every minute")}, nil
	}
	now := date.Now(r)
	minutes := now.Sub(rows[0].At) / time.Minute
	when := ago(r, now, rows[0].At)
	hint := lang.Get(r, "last ran :when", "when", when)
	if minutes > 2 {
		hint = lang.Get(r, "last ran :when: is schedule:run in cron?", "when", when)
	}
	return widget.Stat{Value: float64(minutes), Hint: hint}, nil
}

type hourRow struct {
	Hour      time.Time `db:"hour"`
	Processed int64     `db:"processed"`
	Failed    int64     `db:"failed"`
}

// jobsPerHour charts the last 24 hours of one count, an hour a point.
func jobsPerHour(count string) func(*web.Request) (widget.Chart, error) {
	return func(r *web.Request) (widget.Chart, error) {
		end := date.Now(r).UTC().Truncate(time.Hour)
		start := end.Add(-23 * time.Hour)
		rows, err := db.Table(jobsTable).Select("hour").SelectRaw("sum(processed) as processed, sum(failed) as failed").
			WhereGe("hour", start).GroupBy("hour").Get[hourRow](r)
		if err != nil {
			return widget.Chart{}, err
		}
		byHour := map[time.Time]hourRow{}
		for _, row := range rows {
			byHour[row.Hour.UTC()] = row
		}
		c := widget.Chart{Labels: make([]string, 24), Values: make([]float64, 24)}
		for i := range 24 {
			h := start.Add(time.Duration(i) * time.Hour)
			c.Labels[i] = h.Format("15:04")
			if count == "failed" {
				c.Values[i] = float64(byHour[h].Failed)
			} else {
				c.Values[i] = float64(byHour[h].Processed)
			}
		}
		return c, nil
	}
}

type jobRow struct {
	Job       string `db:"job"`
	Queue     string `db:"queue"`
	Processed int64  `db:"processed"`
	Failed    int64  `db:"failed"`
	TotalMS   int64  `db:"total_ms"`
}

func jobRows(r *web.Request) ([]map[string]any, error) {
	since := date.Now(r).UTC().Add(-24 * time.Hour).Truncate(time.Hour)
	rows, err := db.Table(jobsTable).Select("job", "queue").
		SelectRaw("sum(processed) as processed, sum(failed) as failed, sum(total_ms) as total_ms").
		WhereGe("hour", since).GroupBy("job", "queue").OrderByRaw("sum(processed) desc").Limit(50).Get[jobRow](r)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		avg := int64(0)
		if row.Processed > 0 {
			avg = row.TotalMS / row.Processed
		}
		out[i] = map[string]any{"job": row.Job, "queue": row.Queue, "processed": row.Processed, "failed": row.Failed, "avg_ms": avg}
	}
	return out, nil
}

// taskRows is each task's latest run, or for one that never ran that it was
// skipped. A later skip does not stand in for the run: of two servers that
// share a task (OnOneRunner), one skips it every time, and would hide that it
// failed on the other.
func taskRows(r *web.Request) ([]map[string]any, error) {
	latest := db.Table(runsTable).SelectRaw("coalesce(max(case when status <> 'skipped' then id end), max(id)) as id").GroupBy("task")
	rows, err := db.Table(runsTable).WhereIn("id", latest).OrderByDesc("ran_at").OrderByDesc("id").Get[taskRun](r)
	if err != nil {
		return nil, err
	}
	now := date.Now(r)
	var out []map[string]any
	for _, run := range rows {
		msg := ""
		if run.Error != nil {
			msg = *run.Error
		}
		out = append(out, map[string]any{"task": run.Task, "status": run.Status, "ran": ago(r, now, run.RanAt), "error": msg})
	}
	return out, nil
}
