package queuepanel_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	queuepanel "github.com/tungstengo/tungsten/plugins/queue"
)

func allow(*web.Request) error { return nil }

func newApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    drivers,
		Migrations: []db.Migration{{Name: "0001_create_jobs_table", Run: queue.CreateTables}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Plugins = []admin.Plugin{queuepanel.New()}
		})},
	}, laraveltest.Env(map[string]string{
		"DATABASE_URL":     testDatabase(t),
		"QUEUE_CONNECTION": "database",
		"APP_KEY":          "base64:MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
	}), laraveltest.RefreshDatabase)
}

// The overview answers with the default queue's counts, the failed jobs
// and the scheduler's heartbeat, and its tables.
func TestTheQueuePage(t *testing.T) {
	client := newApp(t)
	client.GetJSON("/admin/api/pages/queue").AssertOK().
		AssertJSONPath("blocks.0.widgets.0.label", "Pending").
		AssertJSONPath("blocks.0.widgets.4.label", "Scheduler")
}

// A failed job's Retry puts it back on its queue and out of failed_jobs.
func TestRetryAFailedJob(t *testing.T) {
	client := newApp(t)
	payload := `{"version":1,"id":"0190a1b2-0000-7000-8000-000000000001","job":"SendWelcome","data":{},"dispatched_at":1}`
	if err := db.Table("failed_jobs").Insert(client.Context(), db.Values{
		"job_id": "0190a1b2-0000-7000-8000-000000000001", "connection": "database", "queue": "default",
		"payload": payload, "error": "smtp: connection refused", "failed_at": time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/r/failed-jobs").AssertOK().AssertJSONPath("data.0.error", "smtp: connection refused")
	id, err := db.Table("failed_jobs").Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/api/r/failed-jobs/actions/retry", map[string]any{"ids": []any{id}}).AssertOK()
	client.AssertDatabaseCount("failed_jobs", 0)
	client.AssertDatabaseCount("jobs", 1)

	// Failed jobs are not written from the panel: there is no form to.
	client.PostJSON("/admin/api/r/failed-jobs", map[string]any{"queue": "x"}).AssertStatus(http.StatusMethodNotAllowed)
}

// Retry also takes the failed jobs selected in the list, all together.
func TestRetryFailedJobsTogether(t *testing.T) {
	client := newApp(t)
	for i := range 3 {
		id := fmt.Sprintf("0190a1b2-0000-7000-8000-00000000000%d", i)
		if err := db.Table("failed_jobs").Insert(client.Context(), db.Values{
			"job_id": id, "connection": "database", "queue": "default",
			"payload": `{"version":1,"id":"` + id + `","job":"SendWelcome","data":{},"dispatched_at":1}`,
			"error":   "smtp: connection refused", "failed_at": time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := db.Table("failed_jobs").OrderBy("id").Pluck[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/api/r/failed-jobs/actions/retry", map[string]any{"ids": []any{ids[0], ids[2]}}).
		AssertOK().AssertJSONPath("count", 2)
	client.AssertDatabaseCount("failed_jobs", 1)
	client.AssertDatabaseHas("failed_jobs", db.Values{"id": ids[1]})
	client.AssertDatabaseCount("jobs", 2)
}

// Delete takes a failed job off the list for good, one or several, and puts
// nothing back on the queue. The scheduler's runs are not deleted.
func TestFailedJobsAreDeleted(t *testing.T) {
	client := newApp(t)
	for i := range 3 {
		if err := db.Table("failed_jobs").Insert(client.Context(), db.Values{
			"job_id": fmt.Sprintf("0190a1b2-0000-7000-8000-00000000000%d", i), "connection": "database", "queue": "default",
			"payload": "{}", "error": "smtp: connection refused", "failed_at": time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := db.Table("failed_jobs").OrderBy("id").Pluck[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	client.DeleteJSON(fmt.Sprintf("/admin/api/r/failed-jobs/%d", ids[0])).AssertSuccessful()
	client.AssertDatabaseCount("failed_jobs", 2)
	client.PostJSON("/admin/api/r/failed-jobs/actions/delete", map[string]any{"ids": ids[1:]}).AssertOK()
	client.AssertDatabaseCount("failed_jobs", 0)
	client.AssertDatabaseCount("jobs", 0)
	client.DeleteJSON("/admin/api/r/task-runs/1").AssertStatus(http.StatusMethodNotAllowed)
}

// Scheduled tasks' runs and jobs' attempts are recorded from the
// framework's own events; the heartbeat is not a run.
func TestRunsAndJobsAreRecorded(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	dispatch := func(e any) {
		t.Helper()
		if err := event.Dispatch(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	dispatch(schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "send-digest", Expression: "0 8 * * *"}, Duration: 1500 * time.Millisecond}})
	dispatch(schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "sync-invoices", Expression: "0 * * * *"}, Err: errors.New("billing: timeout")}})
	dispatch(schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "queue-panel-heartbeat"}}})
	client.AssertDatabaseCount("queue_panel_runs", 2)
	client.AssertDatabaseHas("queue_panel_runs", db.Values{"task": "sync-invoices", "status": "failed", "error": "billing: timeout"})

	job := queue.JobInfo{Name: "SendWelcome", Queue: "default"}
	dispatch(queue.JobProcessed{Job: job, Outcome: queue.Succeeded, Duration: 20 * time.Millisecond})
	dispatch(queue.JobProcessed{Job: job, Outcome: queue.Failed, Duration: 40 * time.Millisecond})
	dispatch(queue.JobProcessed{Job: job, Outcome: queue.Released})
	client.AssertDatabaseHas("queue_panel_jobs", db.Values{"job": "SendWelcome", "processed": 2, "failed": 1, "total_ms": 60})

	client.GetJSON("/admin/api/pages/queue").AssertOK().
		AssertJSONPath("blocks.2.rows.0.job", "SendWelcome").AssertJSONPath("blocks.2.rows.0.avg_ms", 30)
	// The runs are read-only.
	client.GetJSON("/admin/api/r/task-runs").AssertOK().AssertJSONCount("data", 2)
}

// The scheduler's stat says when it last ran: never, then just now.
func TestSchedulerHeartbeat(t *testing.T) {
	client := newApp(t).Freeze()
	client.GetJSON("/admin/api/pages/queue").AssertOK().
		AssertJSONPath("blocks.0.widgets.4.data.hint", "has never run: add schedule:run to cron, every minute")
	client.Command("schedule:run").AssertSuccessful()
	client.GetJSON("/admin/api/pages/queue").AssertOK().
		AssertJSONPath("blocks.0.widgets.4.data.hint", "last ran just now")
	client.Travel(10 * time.Minute)
	client.GetJSON("/admin/api/pages/queue").AssertOK().
		AssertJSONPath("blocks.0.widgets.4.data.value", 10)
}

// The page has every task's last run, however many runs another has had
// since.
func TestADailyTaskStaysOnThePage(t *testing.T) {
	client := newApp(t)
	now := time.Now().UTC()
	rows := []db.Values{
		{"task": "daily", "expression": "", "status": "ok", "duration_ms": 1, "ran_at": now.Add(-20 * time.Hour)},
	}
	for i := range 600 {
		rows = append(rows, db.Values{"task": "each-minute", "expression": "", "status": "ok", "duration_ms": 1, "ran_at": now.Add(time.Duration(i-600) * time.Minute)})
	}
	for some := range slices.Chunk(rows, 100) {
		if err := db.Table("queue_panel_runs").Insert(client.Context(), some...); err != nil {
			t.Fatal(err)
		}
	}
	client.GetJSON("/admin/api/pages/queue").AssertOK().AssertJSONCount("blocks.3.rows", 2).
		AssertJSONPath("blocks.3.rows.0.task", "each-minute").AssertJSONPath("blocks.3.rows.1.task", "daily")
}

// Two servers share a task: one runs it, the other passes it over. The page
// has the run, also when it failed; a task that never ran says so.
func TestASkipDoesNotHideARun(t *testing.T) {
	client := newApp(t).Freeze()
	dispatch := func(e any) {
		t.Helper()
		if err := event.Dispatch(client.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
	invoices := schedule.TaskInfo{Name: "sync-invoices", Expression: "0 * * * *"}
	dispatch(schedule.TaskFinished{Result: schedule.Result{Task: invoices, Err: errors.New("billing: timeout")}})
	client.Travel(time.Second)
	dispatch(schedule.TaskSkipped{Task: invoices})
	client.GetJSON("/admin/api/pages/queue").AssertOK().AssertJSONCount("blocks.3.rows", 1).
		AssertJSONPath("blocks.3.rows.0.status", "failed").AssertJSONPath("blocks.3.rows.0.error", "billing: timeout")
	client.GetJSON("/admin/api/r/task-runs").AssertOK().AssertJSONCount("data", 2)

	client.Travel(time.Second)
	dispatch(schedule.TaskSkipped{Task: schedule.TaskInfo{Name: "holidays"}})
	client.GetJSON("/admin/api/pages/queue").AssertOK().AssertJSONCount("blocks.3.rows", 2).
		AssertJSONPath("blocks.3.rows.0.task", "holidays").AssertJSONPath("blocks.3.rows.0.status", "skipped")
}

// A failed task is on the page whatever its error says: PostgreSQL takes no
// text with a zero byte or one that is not UTF-8, and the run was lost.
func TestATasksErrorThatIsNotTextIsKept(t *testing.T) {
	client := newApp(t)
	for name, text := range map[string]string{"bytes": "bad \xff byte", "zero": "bad \x00 byte"} {
		task := schedule.TaskInfo{Name: name}
		if err := event.Dispatch(client.Context(), schedule.TaskFinished{Result: schedule.Result{Task: task, Err: errors.New(text)}}); err != nil {
			t.Fatal(err)
		}
		client.AssertDatabaseHas("queue_panel_runs", db.Values{"task": name, "status": "failed", "error": "bad \uFFFD byte"})
	}
}
