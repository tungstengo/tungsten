package health

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
)

// Status is a check's outcome.
type Status string

const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
)

// Result is one check: what was checked, how it went, what it found and
// how long it took.
type Result struct {
	Check  string
	Status Status
	Detail string
	Took   time.Duration
}

// check is one of the page's checks.
type check struct {
	name string
	run  func(ctx context.Context) (Status, string)
}

var checks = []check{
	{"Database", checkDatabase},
	{"Cache", checkCache},
	{"Storage", checkStorage},
	{"Queue", checkQueue},
	{"Scheduler", checkScheduler},
	{"Production settings", checkSettings},
}

// Run runs every check, in order: from an endpoint with its request, or in
// a command or a scheduled task with its context.
func Run(ctx context.Context) []Result {
	return runChecks(ctx, func(string) bool { return true })
}

func runChecks(ctx context.Context, keep func(name string) bool) []Result {
	var out []Result
	for _, c := range checks {
		if !keep(c.name) {
			continue
		}
		start := time.Now()
		status, detail := c.run(ctx)
		out = append(out, Result{Check: c.name, Status: status, Detail: detail, Took: time.Since(start)})
	}
	return out
}

func checkDatabase(ctx context.Context) (Status, string) {
	start := time.Now()
	n, err := db.Table("migrations").Count(ctx)
	if err != nil {
		return Fail, err.Error()
	}
	took := time.Since(start)
	status := OK
	if took > 200*time.Millisecond {
		status = Warn
	}
	return status, fmt.Sprintf("%d migrations ran; a query took %s", n, queryTime(took))
}

// queryTime says how long a query took: in milliseconds, and a quick one
// not as "0s".
func queryTime(d time.Duration) string {
	if d < time.Millisecond {
		return "under a millisecond"
	}
	return d.Round(time.Millisecond).String()
}

func probeName() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func checkCache(ctx context.Context) (Status, string) {
	store := config.From(ctx).Cache.Store
	key := "health-probe-" + probeName()
	if err := cache.Put(ctx, key, key, time.Minute); err != nil {
		return Fail, store + ": " + err.Error()
	}
	got, ok, err := cache.Get[string](ctx, key)
	_ = cache.Forget(ctx, key)
	switch {
	case err != nil:
		return Fail, store + ": " + err.Error()
	case !ok || got != key:
		return Fail, store + ": a value put was not read back"
	}
	if (store == "array" || store == "memory") && production(ctx) {
		return Warn, store + " store: rate limits and caches are not shared between servers or processes"
	}
	return OK, store + " store: a value put and read back"
}

func checkStorage(ctx context.Context) (Status, string) {
	disk := storage.From(ctx)
	path := "health/" + probeName() + ".txt"
	if err := disk.Put(ctx, path, []byte("ok")); err != nil {
		return Fail, "writing: " + err.Error()
	}
	got, err := disk.Get(ctx, path)
	delErr := disk.Delete(ctx, path)
	switch {
	case err != nil:
		return Fail, "reading: " + err.Error()
	case string(got) != "ok":
		return Fail, "a file written was not read back"
	case delErr != nil:
		return Warn, "deleting: " + delErr.Error()
	}
	return OK, "the default disk takes a file, gives it back and deletes it"
}

func checkQueue(ctx context.Context) (Status, string) {
	q := queue.From(ctx)
	name := q.DefaultConnection()
	if err := q.CheckConnection(name); err != nil {
		return Fail, err.Error()
	}
	sizes, ok, err := q.Sizes(ctx, name, "")
	if err != nil {
		return Fail, name + ": " + err.Error()
	}
	if !ok {
		return OK, name + ": connected (this driver does not count its jobs)"
	}
	detail := fmt.Sprintf("%s: %d pending, %d delayed, %d running", name, sizes.Pending, sizes.Delayed, sizes.Reserved)
	if !sizes.OldestPending.IsZero() {
		wait := date.Now(ctx).Sub(sizes.OldestPending)
		detail += "; the oldest has waited " + wait.Round(time.Second).String()
		if wait > 10*time.Minute {
			return Warn, detail + ": is a worker running?"
		}
	}
	return OK, detail
}

type beatRow struct {
	At time.Time `db:"at"`
}

func checkScheduler(ctx context.Context) (Status, string) {
	rows, err := db.Table(stateTable).WhereEq("key", "scheduler").Get[beatRow](ctx)
	if err != nil {
		return Fail, err.Error()
	}
	if len(rows) == 0 {
		return Fail, "has never run: add schedule:run to cron, every minute"
	}
	ago := date.Now(ctx).Sub(rows[0].At).Round(time.Second)
	if ago > 2*time.Minute {
		return Fail, "last ran " + ago.String() + " ago: is schedule:run in cron?"
	}
	return OK, "ran " + ago.String() + " ago"
}

func production(ctx context.Context) bool {
	return config.From(ctx).App.Env == config.Production
}

func checkSettings(ctx context.Context) (Status, string) {
	app := config.From(ctx).App
	if !production(ctx) {
		return OK, fmt.Sprintf("APP_ENV is %s: production settings are checked in production", app.Env)
	}
	var problems []string
	if app.Debug {
		problems = append(problems, "APP_DEBUG is on: error pages show messages and stacks to anyone")
	}
	if !strings.HasPrefix(app.URL, "https://") {
		problems = append(problems, "APP_URL is not https")
	}
	if len(problems) > 0 {
		return Fail, strings.Join(problems, "; ")
	}
	return OK, "APP_DEBUG off, APP_URL on https"
}

var errNoBuild = errors.New("no build information")
