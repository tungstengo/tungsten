// Package logs is the Tungsten admin panel's log viewer: the app's warnings
// and errors, from its web server and its queue workers, kept in the
// database and shown in the panel, searchable by message and filtered by
// level and day.
//
//	c.Plugins = []admin.Plugin{logs.New()}
//
// It sees every record through Laravel for Go's log handler hook and
// passes each on, so the app's own log channels are unchanged. Records are
// buffered in memory and written every few seconds, by a tick in each
// server and worker process, never inside the call that logged them.
package logs

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"slices"
	"sync/atomic"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schedule"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// Name is the plugin's name.
const Name = "logs"

const (
	table     = "log_entries"
	flushTick = "logs-flush"
	pruneTask = "logs-prune"
)

// Plugin is the log viewer. Build it with New.
type Plugin struct {
	level  slog.Level
	keep   time.Duration
	can    func(*web.Request) error
	buffer *buffer
	// failing is whether the last write failed.
	failing atomic.Bool
}

// New returns the log viewer: warnings and errors, kept 14 days.
func New() *Plugin {
	return &Plugin{level: slog.LevelWarn, keep: 14 * 24 * time.Hour, buffer: newBuffer(2000)}
}

// Level sets the lowest level kept: slog.LevelInfo keeps info too (and
// more rows).
func (p *Plugin) Level(l slog.Level) *Plugin {
	p.level = l
	return p
}

// Keep sets how long records are kept; a daily task deletes older ones.
func (p *Plugin) Keep(d time.Duration) *Plugin {
	p.keep = d
	return p
}

// Can limits the viewer to the users can allows. Logs may hold personal
// data and secrets that slipped into a message.
func (p *Plugin) Can(can func(*web.Request) error) *Plugin {
	p.can = can
	return p
}

// Name is "logs".
func (*Plugin) Name() string { return Name }

// Register adds the table, the resource, the log handler, the flush tick
// and the daily prune.
func (p *Plugin) Register(r *admin.Registry) error {
	if err := translate(r); err != nil {
		return err
	}
	r.Migrations(db.Migration{Name: "2026_12_13_010000_create_log_entries_table", Run: createTable})
	r.Resources(entryList{can: p.can})
	app := r.App()
	if app == nil {
		return nil
	}
	host, _ := os.Hostname()
	app.LogHandler(func(next slog.Handler) slog.Handler {
		// web.LogHandler adds what the framework knows of the record: the
		// request's id, the command, job or task, and the app's log context.
		return slog.NewMultiHandler(next, web.LogHandler(&capture{level: p.level, buffer: p.buffer, host: host}))
	})
	app.Ticks(laravel.Tick{Name: flushTick, Every: 2 * time.Second, RunOnShutdown: true, Run: p.flush})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Call(pruneTask, p.prune).Daily()
	})
	return nil
}

func createTable(ctx context.Context) error {
	return schema.Create(ctx, table, func(t *schema.Blueprint) {
		t.ID()
		t.String("level")
		t.Text("message")
		t.LongText("context").Nullable()
		t.String("host").Nullable()
		t.Timestamp("logged_at")
		t.Index("logged_at")
		t.Index("level", "logged_at")
	})
}

// flush writes what the handler buffered. A record that cannot be written
// is dropped, not retried: a database that is down would otherwise fill
// the buffer with the errors about itself. The app's own log hears of it
// once, until a write goes well again.
func (p *Plugin) flush(ctx context.Context) error {
	records, dropped := p.buffer.take()
	if dropped > 0 {
		records = append(records, entry{level: "WARN", message: "logs: records were dropped, more came than the buffer holds", at: time.Now().UTC(), context: map[string]any{"dropped": dropped}})
	}
	if len(records) == 0 {
		return nil
	}
	rows := make([]db.Values, len(records))
	for i, e := range records {
		rows[i] = e.values()
	}
	// A hundred at a time: what the database refuses in one takes few others
	// along, and no statement is larger than it reads.
	var failed error
	for some := range slices.Chunk(rows, 100) {
		if err := db.Table(table).Insert(ctx, some...); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	if said := p.failing.Swap(failed != nil); said {
		return nil
	}
	return failed
}

func (p *Plugin) prune(ctx context.Context) error {
	_, err := db.Table(table).WhereLt("logged_at", date.Now(ctx).UTC().Add(-p.keep)).Delete(ctx)
	return err
}
