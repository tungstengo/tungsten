package backup

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/lang"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

func (p *Plugin) page() page.Page {
	return page.New("backups", "Backups").Group("System").Icon("database").
		Description("Copies of the database, the oldest deleted as new ones are made.").
		Can(p.maySee).
		Blocks(
			page.Widgets(
				widget.NewStat("Last backup", p.lastStat).DownIsGood(),
				widget.NewStat("Backups kept", p.countStat),
			),
			page.Form("run", "Back up now", p.runNow).Submit("Back up now").
				Description("Copies the database now. A large one takes a while: the copy goes on when you leave the page, and is listed here when it is done."),
			page.MarkdownFunc(p.list),
			page.Markdown("**Restoring** is left to you, on purpose. Download a backup and, with the app stopped: for SQLite, unzip the backup to a file of its own and check that it opens, then move the database file with the `-wal` and `-shm` files beside it out of the way and put the new one in its place; for PostgreSQL, `pg_restore --clean --if-exists --no-owner -d <url> backup.pgdump`; for MySQL, `mysql <db> < backup.sql`."),
		)
}

// runNow makes a backup beside the request, which Laravel for Go ends after
// 30 seconds: a small database is answered for at once, a large one goes on.
func (p *Plugin) runNow(r *web.Request, _ action.Input) (action.Result, error) {
	if err := p.mayUse(r); err != nil {
		return action.Result{}, err
	}
	if !p.begin(date.Now(r)) {
		return action.Result{Message: lang.Get(r, "A backup is being made already. It is listed here when it is done.")}, nil
	}
	type made struct {
		path string
		err  error
	}
	done := make(chan made)
	waiting, leave := context.WithTimeout(r, p.patience)
	defer leave()
	r.Background(func(ctx context.Context) error {
		path, err := p.finish(ctx)
		select {
		case done <- made{path, err}:
			return nil // the request reports it
		case <-waiting.Done():
			return err
		}
	})
	select {
	case m := <-done:
		if m.err != nil {
			return action.Result{}, m.err
		}
		return action.Result{Message: lang.Get(r, "Backed up to :path.", "path", m.path)}, nil
	case <-waiting.Done():
		return action.Result{Message: lang.Get(r, "The backup goes on. It is listed here when it is done.")}, nil
	}
}

// finish makes the backup and notes that it ended, however it did: one that
// panicked would otherwise stand as being made until the app restarts, and
// the button refuse a new one.
func (p *Plugin) finish(ctx context.Context) (path string, err error) {
	err = errors.New("backup: it did not finish")
	defer func() { p.end(date.Now(ctx), err) }()
	return p.backUp(ctx)
}

// begin notes that the button's backup is being made, unless one is.
func (p *Plugin) begin(now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started.IsZero() {
		return false
	}
	p.started = now
	return true
}

func (p *Plugin) end(now time.Time, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.started, p.failed = time.Time{}, time.Time{}
	if err != nil {
		p.failed = now
	}
}

// standing says how the button's backup stands, when there is something to
// say: the page may have been left while it was made.
func (p *Plugin) standing(ctx context.Context) string {
	now := date.Now(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case !p.started.IsZero():
		return lang.Get(ctx, "**A backup is being made**, started :when.", "when", ago(ctx, now, p.started)) + "\n\n"
	case !p.failed.IsZero():
		return lang.Get(ctx, "**The last backup failed**, :when. The app's log says why.", "when", ago(ctx, now, p.failed)) + "\n\n"
	}
	return ""
}

type backupInfo struct {
	name string
	size int64
	made time.Time
}

func (p *Plugin) infos(ctx context.Context) ([]backupInfo, error) {
	files, err := p.backups(ctx)
	if err != nil {
		return nil, err
	}
	disk := storage.Use(p.disk)
	out := make([]backupInfo, 0, len(files))
	for _, f := range files {
		meta, err := disk.Stat(ctx, f)
		if err != nil {
			return nil, err
		}
		out = append(out, backupInfo{name: path.Base(f), size: meta.Size, made: meta.LastModified})
	}
	return out, nil
}

// list is the backups as Markdown, each a link that downloads it for those
// who may.
func (p *Plugin) list(r *web.Request) (string, error) {
	infos, err := p.infos(r)
	if err != nil {
		return "", err
	}
	head := p.standing(r) + lang.Get(r, "**Backups on the :disk disk**", "disk", p.disk) + "\n\n"
	// Only what the app has yet to say refuses here: the page asked the rest.
	open := p.mayUse(r) == nil
	if !open {
		head = lang.Get(r, unset) + "\n\n" + head
	}
	if len(infos) == 0 {
		return head + lang.Get(r, "No backup yet."), nil
	}
	// The page's data comes from {path}/api/pages/backups: the panel's own
	// path is what comes before /api/.
	base, _, _ := strings.Cut(r.URL.Path, "/api/")
	now := date.Now(r)
	// A demo account's password is on the sign-in page, so a backup, which
	// holds every visitor's data and every password hash, is not theirs to
	// download: they see the list without links.
	demo := admin.IsDemoAccount(r)
	var b strings.Builder
	b.WriteString(head)
	for _, info := range infos {
		if demo || !open {
			fmt.Fprintf(&b, "- %s · %s · %s\n", info.name, size(info.size), ago(r, now, info.made))
			continue
		}
		fmt.Fprintf(&b, "- [%s](%s/plugins/backup/download?file=%s) · %s · %s\n", info.name, base, url.QueryEscape(info.name), size(info.size), ago(r, now, info.made))
	}
	if demo {
		b.WriteString("\n" + lang.Get(r, "Downloads are off for demo accounts.") + "\n")
	}
	return b.String(), nil
}

func (p *Plugin) lastStat(r *web.Request) (widget.Stat, error) {
	infos, err := p.infos(r)
	if err != nil {
		return widget.Stat{}, err
	}
	if len(infos) == 0 {
		return widget.Stat{Hint: lang.Get(r, "no backup yet")}, nil
	}
	since := date.Now(r).Sub(infos[0].made)
	if since < time.Hour {
		return widget.Stat{Value: float64(int(since.Minutes())), Hint: lang.Get(r, "minutes ago, :size", "size", size(infos[0].size))}, nil
	}
	hint := lang.Get(r, "hours ago, :size", "size", size(infos[0].size))
	if since > 26*time.Hour && p.at != "" {
		hint = lang.Get(r, "hours ago, :size: is the scheduler running?", "size", size(infos[0].size))
	}
	return widget.Stat{Value: float64(int(since.Hours())), Hint: hint}, nil
}

func (p *Plugin) countStat(r *web.Request) (widget.Stat, error) {
	infos, err := p.infos(r)
	if err != nil {
		return widget.Stat{}, err
	}
	var total int64
	for _, b := range infos {
		total += b.size
	}
	return widget.Stat{Value: float64(len(infos)), Hint: lang.Get(r, ":size in all; the last :keep are kept, and the last :keep made here", "size", size(total), "keep", p.keep)}, nil
}

// routes serves a backup as a download, to those who may see the page.
func (p *Plugin) routes(route *routing.Router) {
	route.Get("/download", func(r *web.Request) *web.Response {
		if err := p.mayUse(r); err != nil {
			return web.Fail(err)
		}
		if admin.IsDemoAccount(r) {
			return web.Abort(http.StatusForbidden)
		}
		name := r.URL.Query().Get("file")
		files, err := p.backups(r)
		if err != nil {
			return web.Fail(err)
		}
		// Only a name the listing gives: no path from the request reaches
		// the disk.
		i := slices.IndexFunc(files, func(f string) bool { return path.Base(f) == name })
		if name == "" || i < 0 {
			return web.Abort(http.StatusNotFound)
		}
		return web.DiskDownload(storage.Use(p.disk), files[i], name)
	})
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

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

// command is backup:run: a backup now, from a terminal or another cron.
type command struct{ p *Plugin }

func (*command) Name() string        { return "backup:run" }
func (*command) Description() string { return "Back up the database now and keep the last few" }

func (c *command) Run(ctx context.Context, con *console.Console) error {
	path, err := c.p.Run(ctx)
	if err != nil {
		return err
	}
	con.Successf("Backed up to %s", path)
	return nil
}
