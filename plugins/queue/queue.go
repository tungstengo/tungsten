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
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// Name is the plugin's name: its pages live under /admin/pages/queue.
const Name = "queue"

// Keep is how long task runs and hourly job counts are kept.
const Keep = 14 * 24 * time.Hour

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
	r.Migrations(migrations...)
	r.Resources(FailedJobs{can: p.can}, TaskRuns{can: p.can})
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

func (p *Plugin) allowed(r *web.Request) error {
	if p.can == nil {
		return nil
	}
	return p.can(r)
}

// ago is how long ago t was, as people say it: "just now", "4 min ago",
// "3 h ago", "2 d ago".
func ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%d d ago", int(d/(24*time.Hour)))
}
