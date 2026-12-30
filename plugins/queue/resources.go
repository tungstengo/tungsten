package queuepanel

import (
	"fmt"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// failedJob is a row of the queue's failed_jobs table.
type failedJob struct {
	ID         int64     `json:"id"`
	JobID      string    `json:"job_id"`
	Connection string    `json:"connection"`
	Queue      string    `json:"queue"`
	Payload    string    `json:"payload"`
	Error      string    `json:"error"`
	FailedAt   time.Time `json:"failed_at"`
}

// failedJobs lists the jobs that failed for good, newest first, with
// Retry (back onto their queue) and Delete.
type failedJobs struct {
	admin.Base[failedJob]
	can func(*web.Request) error
}

func (failedJobs) Meta() admin.Meta {
	return admin.Meta{Slug: "failed-jobs", Label: "Failed jobs", Singular: "failed job", Group: "Queue", Icon: "bug", DefaultSort: "-failed_at", Deletable: true}
}

func (failedJobs) Table() []column.Column {
	return []column.Column{
		column.Text("error").Label("Error").Searchable(),
		column.Text("queue").Label("Queue").Sortable(),
		column.Text("connection").Label("Connection").HiddenByDefault(),
		// The job's name and data are in the payload: searchable, shown in
		// full on the record's page.
		column.Text("payload").Label("Payload").Searchable().HiddenByDefault(),
		column.Date("failed_at").Label("Failed").Since().Sortable(),
	}
}

func (failedJobs) Detail() []column.Column {
	return []column.Column{
		column.Text("job_id").Label("Job ID"),
		column.Text("connection").Label("Connection"),
		column.Text("queue").Label("Queue"),
		column.Date("failed_at").Label("Failed"),
		column.Text("error").Label("Error"),
		column.Text("payload").Label("Payload"),
	}
}

// Form is empty: failed jobs are not written from the panel.
func (failedJobs) Form() []field.Field { return nil }

func (failedJobs) Filters() []filter.Filter {
	return []filter.Filter{filter.DateRange("failed_at").Label("Failed")}
}

func (f failedJobs) Actions() []action.Action {
	return []action.Action{
		action.Row("retry", "Retry").Handle(retry),
		action.Bulk("retry", "Retry").Handle(retry),
	}
}

// Can allows viewing, deleting and Retry; nothing is created or edited.
func (f failedJobs) Can(r *web.Request, op admin.Op, _ *failedJob) error {
	switch op {
	case admin.OpCreate, admin.OpUpdate, admin.OpImport:
		return auth.Deny(lang.Get(r, "Failed jobs come from the queue."))
	}
	if f.can != nil {
		return f.can(r)
	}
	return nil
}

// retry pushes each chosen job back onto its queue with a fresh attempt
// count; the queue removes it from failed_jobs.
func retry(r *web.Request, in action.Input) (action.Result, error) {
	rows, err := model.Query[failedJob]().WhereIn("id", in.IDs).Get(r)
	if err != nil {
		return action.Result{}, err
	}
	q := queue.From(r)
	retried := 0
	for _, row := range rows {
		job, ok, err := q.Failed().Find(r, queue.JobID(row.JobID))
		if err != nil {
			return action.Result{}, err
		}
		if !ok {
			return action.Result{}, auth.Deny(lang.Get(r, "This failed job is gone: someone retried or deleted it."))
		}
		if err := q.Retry(r, job); err != nil {
			return action.Result{}, fmt.Errorf("retrying %s: %w", row.JobID, err)
		}
		retried++
	}
	return action.Result{Message: lang.Choice(r, retried, "The job is back on its queue.", ":count jobs are back on their queues.")}, nil
}

// taskRun is one run of a scheduled task, as the plugin recorded it.
type taskRun struct {
	ID         int64     `json:"id"`
	Task       string    `json:"task"`
	Expression string    `json:"expression"`
	Status     string    `json:"status"`
	DurationMS int64     `json:"duration_ms" db:"duration_ms"`
	Error      *string   `json:"error"`
	RanAt      time.Time `json:"ran_at"`
}

// TableName is the plugin's own table.
func (taskRun) TableName() string { return runsTable }

// taskRuns lists scheduled task runs, newest first, kept for keepFor.
type taskRuns struct {
	admin.Base[taskRun]
	can func(*web.Request) error
}

func (taskRuns) Meta() admin.Meta {
	return admin.Meta{Slug: "task-runs", Label: "Scheduled tasks", Singular: "task run", Group: "Queue", Icon: "clock", DefaultSort: "-ran_at"}
}

var statusTones = map[any]string{"ok": "positive", "failed": "danger", "skipped": "neutral"}

func (taskRuns) Table() []column.Column {
	return []column.Column{
		column.Text("task").Label("Task").Searchable().Sortable(),
		column.Badge("status").Label("Status").Map(map[any]string{"ok": "OK", "failed": "Failed", "skipped": "Skipped"}).Tones(statusTones),
		column.Number("duration_ms").Label("ms").Sortable(),
		column.Text("expression").Label("Schedule").HiddenByDefault(),
		column.Date("ran_at").Label("Ran").Since().Sortable(),
	}
}

func (taskRuns) Detail() []column.Column {
	return []column.Column{
		column.Text("task").Label("Task"),
		column.Badge("status").Label("Status").Map(map[any]string{"ok": "OK", "failed": "Failed", "skipped": "Skipped"}).Tones(statusTones),
		column.Text("expression").Label("Schedule (UTC cron)"),
		column.Number("duration_ms").Label("Duration (ms)"),
		column.Date("ran_at").Label("Ran"),
		column.Text("error").Label("Error"),
	}
}

func (taskRuns) Form() []field.Field { return nil }

func (taskRuns) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status").Label("Status").Options(map[string]string{"ok": "OK", "failed": "Failed", "skipped": "Skipped"}),
		filter.DateRange("ran_at").Label("Ran"),
	}
}

// Can makes the runs read-only: the scheduler writes them.
func (t taskRuns) Can(r *web.Request, op admin.Op, _ *taskRun) error {
	switch op {
	case admin.OpCreate, admin.OpUpdate, admin.OpImport, admin.OpDelete, admin.OpAction:
		return auth.Deny(lang.Get(r, "Task runs are written by the scheduler."))
	}
	if t.can != nil {
		return t.can(r)
	}
	return nil
}
