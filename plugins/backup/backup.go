// Package backup is the Tungsten admin panel's database backups: a copy of
// the database on a disk, made every day and on demand, the last few kept,
// listed in the panel to download or delete.
//
//	c.Plugins = []admin.Plugin{backup.New()}
//
// SQLite is copied with VACUUM INTO, which needs nothing installed.
// PostgreSQL uses pg_dump and MySQL mysqldump, which must be on the
// server's PATH. Restoring is left to you, on purpose: a panel button that
// overwrites the database is one click from a disaster.
package backup

import (
	"context"
	"sync"
	"time"

	"go.laravel.com/schedule"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// Name is the plugin's name.
const Name = "backup"

// Plugin is the backups page. Build it with New.
type Plugin struct {
	disk string
	dir  string
	at   string
	keep int
	can  func(*web.Request) error

	// The page's button: how long it waits for a backup, what makes one,
	// and how the one it started stands.
	patience time.Duration
	backUp   func(context.Context) (string, error)
	mu       sync.Mutex
	started  time.Time // of the one being made, or zero
	failed   time.Time // of the last that failed, until one succeeds
}

// New returns daily backups at 03:00 UTC on the local disk, under
// backups/, the last 7 kept.
func New() *Plugin {
	p := &Plugin{disk: "local", dir: "backups", at: "03:00", keep: 7, can: admin.Super, patience: 20 * time.Second}
	p.backUp = p.Run
	return p
}

// Disk sets the disk backups go to: one off the server (s3) survives it.
func (p *Plugin) Disk(name string) *Plugin {
	p.disk = name
	return p
}

// At sets the daily backup's time, UTC, as "HH:MM"; "" turns the daily
// backup off and leaves only the button.
func (p *Plugin) At(hhmm string) *Plugin {
	p.at = hhmm
	return p
}

// Keep sets how many backups are kept; older ones are deleted after each
// new one.
func (p *Plugin) Keep(n int) *Plugin {
	p.keep = max(n, 1)
	return p
}

// Can sets who may make, list and download backups. The default,
// admin.Super, is the super role with roles on and everyone the panel
// lets in without them: a backup is the whole database, password hashes
// included.
func (p *Plugin) Can(can func(*web.Request) error) *Plugin {
	p.can = can
	return p
}

// Name is "backup".
func (*Plugin) Name() string { return Name }

// Register adds the page, the download endpoint, the command and the daily
// backup.
func (p *Plugin) Register(r *admin.Registry) error {
	r.Pages(p.page())
	r.Routes(p.routes)
	app := r.App()
	if app == nil {
		return nil
	}
	app.Commands(&command{p: p})
	if p.at != "" {
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			s.Call("backup-daily", func(ctx context.Context) error {
				_, err := p.Run(ctx)
				return err
			}).DailyAt(p.at)
		})
	}
	return nil
}

// Run makes a backup now, deletes those past Keep and returns the new
// one's path on the disk.
func (p *Plugin) Run(ctx context.Context) (string, error) {
	path, err := p.dump(ctx)
	if err != nil {
		return "", err
	}
	return path, p.prune(ctx)
}

// stamp names a backup by its time to the millisecond, so names sort as
// times do and two backups of the same second keep apart.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02-150405.000") }
