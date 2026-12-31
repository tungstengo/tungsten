package queuepanel

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"
	"go.laravel.com/schema"
)

const (
	runsTable  = "queue_panel_runs"
	jobsTable  = "queue_panel_jobs"
	stateTable = "queue_panel_state"

	// heartbeatTask runs every minute so the page can tell whether the
	// scheduler runs at all; it is not recorded as a task run.
	heartbeatTask = "queue-panel-heartbeat"
	pruneTask     = "queue-panel-prune"
)

var migrations = []db.Migration{
	{Name: "2026_12_12_100000_create_queue_panel_tables", Run: createTables},
}

func createTables(ctx context.Context) error {
	if err := schema.Create(ctx, runsTable, func(t *schema.Blueprint) {
		t.ID()
		t.String("task")
		t.String("expression")
		t.String("status") // ok, failed or skipped
		t.Integer("duration_ms")
		t.Text("error").Nullable()
		t.Timestamp("ran_at")
		t.Index("task", "ran_at")
		t.Index("ran_at")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, jobsTable, func(t *schema.Blueprint) {
		t.ID()
		t.Timestamp("hour")
		t.String("job")
		t.String("queue")
		t.Integer("processed").Default(0)
		t.Integer("failed").Default(0)
		t.BigInteger("total_ms").Default(0)
		t.Unique("hour", "job", "queue")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, stateTable, func(t *schema.Blueprint) {
		t.String("key").Primary()
		t.Timestamp("at")
	})
}

// recordTask notes a scheduled task's run: TaskFinished comes for every
// run, failed or not.
func recordTask(ctx context.Context, e schedule.TaskFinished) error {
	if e.Result.Task.Name == heartbeatTask {
		return nil
	}
	status, msg := "ok", any(nil)
	if e.Result.Err != nil {
		status, msg = "failed", truncate(e.Result.Err.Error(), 2000)
	}
	return db.Table(runsTable).Insert(ctx, db.Values{
		"task": e.Result.Task.Name, "expression": e.Result.Task.Expression, "status": status,
		"duration_ms": e.Result.Duration.Milliseconds(), "error": msg, "ran_at": date.Now(ctx).UTC(),
	})
}

// recordSkipped notes a due task that a check or a lock kept from running.
func recordSkipped(ctx context.Context, e schedule.TaskSkipped) error {
	return db.Table(runsTable).Insert(ctx, db.Values{
		"task": e.Task.Name, "expression": e.Task.Expression, "status": "skipped",
		"duration_ms": 0, "error": nil, "ran_at": date.Now(ctx).UTC(),
	})
}

// recordJob adds one attempt to its job's count for the hour. A job that
// is released or retried counts when it ends; one that fails for good
// counts as failed.
func recordJob(ctx context.Context, e queue.JobProcessed) error {
	switch e.Outcome {
	case queue.Released, queue.Retrying, queue.Debounced:
		return nil
	}
	failed := 0
	if e.Outcome == queue.Failed {
		failed = 1
	}
	hour := date.Now(ctx).UTC().Truncate(time.Hour)
	ms := e.Duration.Milliseconds()
	_, err := db.Table(jobsTable).UpsertSet(ctx,
		[]db.Values{{"hour": hour, "job": e.Job.Name, "queue": e.Job.Queue, "processed": 1, "failed": failed, "total_ms": ms}},
		[]string{"hour", "job", "queue"},
		db.Values{
			"processed": db.Raw(jobsTable + ".processed + 1"),
			"failed":    db.Raw(jobsTable+".failed + ?", db.Excluded("failed")),
			"total_ms":  db.Raw(jobsTable+".total_ms + ?", db.Excluded("total_ms")),
		})
	return err
}

// defineSchedule adds the heartbeat and the daily prune.
func defineSchedule(_ context.Context, s *schedule.Schedule) {
	s.Call(heartbeatTask, beat).EveryMinute()
	s.Call(pruneTask, prune).Daily()
}

func beat(ctx context.Context) error {
	_, err := db.Table(stateTable).Upsert(ctx, []db.Values{{"key": "scheduler", "at": date.Now(ctx).UTC()}}, []string{"key"}, []string{"at"})
	return err
}

func prune(ctx context.Context) error {
	before := date.Now(ctx).UTC().Add(-keepFor)
	if _, err := db.Table(runsTable).WhereLt("ran_at", before).Delete(ctx); err != nil {
		return err
	}
	_, err := db.Table(jobsTable).WhereLt("hour", before).Delete(ctx)
	return err
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD")
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
