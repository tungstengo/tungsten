package admin

import (
	"log/slog"
	"net/url"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Heavy reads have a rate of their own: an export may read a million rows,
// an import check five thousand, a dashboard or a page every widget's
// query, a search every row it may. Counted per user and address, so one source cannot keep the
// database busy, while people sharing an account (a public demo) do not
// use up each other's.
var (
	exportRate    = lg.PerMinute(10)
	importRate    = lg.PerMinute(10)
	dashboardRate = lg.PerMinute(60)
	searchRate    = lg.PerMinute(120)
	activityRate  = lg.PerMinute(120)
)

// throttled answers 429, with Retry-After, once one user from one address
// has asked name limit's worth of times; otherwise it runs next. It goes
// inside guard, so a refused or signed-out request counts nothing.
func throttled(name string, limit lg.Limit, next web.Handler) web.Handler {
	return func(r *web.Request) *web.Response {
		if err := count(r, name, limit); err != nil {
			// A cache that is down must not take the pages with it, the
			// health page least of all. An export or an import waits.
			if lg.OverLimit(err) || name == "export" || name == "import" {
				return web.Fail(err)
			}
			slog.ErrorContext(r, "admin: the cache that keeps the rate limits does not answer", "limit", name, "error", err)
		}
		return next(r)
	}
}

func count(r *web.Request, name string, limit lg.Limit) error {
	return lg.Throttle(r, "admin-"+name+":"+auth.ID(r)+"|"+r.IPNetwork(), limit)
}

// searching is throttled for a handler that only sometimes searches: a
// request counts when it looks for something. Every search box shares one
// count, so a source cannot go from one to the next.
func searching(next web.Handler) web.Handler {
	limited := throttled("search", searchRate, next)
	return func(r *web.Request) *web.Response {
		if isSearch(r.URL.Query()) {
			return limited(r)
		}
		return next(r)
	}
}

// isSearch reports whether a list's or a picker's parameters look for
// something: a search, or a filter.
func isSearch(params url.Values) bool {
	for name, values := range params {
		if (name == "q" || name == "search" || strings.HasPrefix(name, "filter[")) && strings.TrimSpace(strings.Join(values, "")) != "" {
			return true
		}
	}
	return false
}
