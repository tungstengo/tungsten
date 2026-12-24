package admin

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

const (
	// activeKey holds, in the session, when the user last used the panel
	// (Unix seconds).
	activeKey = "admin.active_at"
	// rememberedKey marks a session that a remember-me cookie began on
	// another page of the app.
	rememberedKey = "admin.remembered"
	// backgroundHeader marks a request the panel sends by itself, such as
	// the bell's poll: it is not the user at work, so it keeps no one
	// signed in.
	backgroundHeader = "X-Admin-Background"
)

// idleOut tells whether Config.IdleTimeout has run out for the signed-in
// user, and then signs this browser out; otherwise it notes the request as
// activity. A remember-me cookie does not open the panel either: it would
// sign back in whoever just timed out.
func (p *Panel) idleOut(r *web.Request) bool {
	if p.cfg.IdleTimeout <= 0 || auth.ID(r) == "" || !r.HasSession() {
		return false
	}
	now := date.Now(r)
	last, seen := r.Session().Value[int64](activeKey)
	remembered := lg.ViaRemember(r) || (!seen && r.Session().Has(rememberedKey))
	if remembered || (seen && now.Sub(time.Unix(last, 0)) > p.cfg.IdleTimeout) {
		lg.EndThisDevice(r)
		return true
	}
	if !seen || r.Header.Get(backgroundHeader) == "" {
		r.Session().Put(activeKey, now.Unix())
	}
	return false
}

// watchRemembered is a middleware for the app's own pages, which comes
// before the one that loads the user. The framework tells of the cookie only
// in the request it signs the user in with, and that may be one for the
// app's front page: the panel, opened next, would see a session like any.
func watchRemembered(r *web.Request, next web.Next) *web.Response {
	if !r.HasSession() || lg.SignedInSession(r) || !lg.HasRememberCookie(r) {
		return next(r)
	}
	res := next(r)
	if lg.SignedInSession(r) {
		r.Session().Put(rememberedKey, true)
	}
	return res
}

// markActive starts the idle clock at a sign-in.
func (p *Panel) markActive(r *web.Request) {
	if p.cfg.IdleTimeout > 0 && r.HasSession() {
		r.Session().Put(activeKey, date.Now(r).Unix())
	}
}

// timedOut answers a request whose user idleOut signed out: the sign-in
// page says why, and brings them back to where they were.
func (p *Panel) timedOut(r *web.Request) *web.Response {
	if strings.HasPrefix(r.URL.Path, p.apiPrefix()) || r.Header.Get("Accept") == "application/json" {
		return web.JSON(map[string]any{"message": "You were signed out after a while without using the panel.", "idle": true}).WithStatus(http.StatusUnauthorized)
	}
	return web.Redirect(p.prefix() + "/login?idle=1&next=" + url.QueryEscape(r.URL.RequestURI()))
}

// alive answers the interface's sign that the user is at work in a page
// that sends no request of its own, such as a long form being typed.
func (p *Panel) alive(_ *web.Request) *web.Response {
	return web.JSON(map[string]bool{"ok": true})
}
