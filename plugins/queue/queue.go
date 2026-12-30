// Package queuepanel is the Tungsten admin panel's queue and scheduler
// monitor: how many jobs wait on each queue, which failed and why (with
// Retry and Delete), how many ran each hour, and whether the scheduler is
// running at all, with each scheduled task's recent runs.
//
//	c.Plugins = []admin.Plugin{queuepanel.New()}
//
// It reads the database queue's failed_jobs table (Laravel for Go's
// create_jobs_table migration makes it) and adds tables of its own for
// task runs, hourly job counts and the scheduler's heartbeat.
package queuepanel

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// Name is the plugin's name: its pages live under /admin/pages/queue.
const Name = "queue"

// keepFor is how long task runs and hourly job counts are kept.
const keepFor = 14 * 24 * time.Hour

// Plugin is the queue monitor. Build it with New.
type Plugin struct {
	can func(*web.Request) error
}

// New returns the queue monitor. Without Can, its pages and resources
// follow the panel's own rules: the role matrix when roles are on (its
// pages are then the super role's), everyone the panel lets in when not.
func New() *Plugin { return &Plugin{} }

// Can limits the monitor to the users can allows, on top of the panel's
// rules. A failed job's payload may hold personal data.
func (p *Plugin) Can(can func(*web.Request) error) *Plugin {
	p.can = can
	return p
}

// Name is "queue".
func (*Plugin) Name() string { return Name }

// Register adds the monitor's tables, page, resources, listeners and
// scheduled tasks.
func (p *Plugin) Register(r *admin.Registry) error {
	if err := translate(r); err != nil {
		return err
	}
	r.Migrations(migrations...)
	r.Resources(failedJobs{can: p.can}, taskRuns{can: p.can})
	r.Pages(p.page())

	if app := r.App(); app != nil {
		app.Listeners(
			laravel.Listen(recordTask),
			laravel.Listen(recordSkipped),
			laravel.Listen(recordJob),
		)
		app.Schedule(defineSchedule)
	}
	return nil
}

// allowed is the page's rule: admin.Super, the rule of a page without
// Can (the page has one, so the panel does not apply it), then Can, which
// narrows it.
func (p *Plugin) allowed(r *web.Request) error {
	if err := admin.Super(r); err != nil {
		return err
	}
	if p.can == nil {
		return nil
	}
	return p.can(r)
}

// ago is how long ago t was, as people say it: "just now", "4 min ago",
// "3 h ago", "2 d ago".
func ago(ctx context.Context, now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return lang.Get(ctx, "just now")
	case d < time.Hour:
		return lang.Get(ctx, ":count min ago", "count", int(d/time.Minute))
	case d < 48*time.Hour:
		return lang.Get(ctx, ":count h ago", "count", int(d/time.Hour))
	}
	return lang.Get(ctx, ":count d ago", "count", int(d/(24*time.Hour)))
}
