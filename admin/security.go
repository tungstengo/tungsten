package admin

import (
	"crypto/rand"
	"errors"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// The panel locks its own pages down without the app having to: every
// response says what the browser may do with it, and the shell page carries
// a Content-Security-Policy that runs only the panel's script and the app's
// Config.Scripts. A script slipped into a record (a company name, a rich
// text body) would not run even if some escaping were missed.

// secure adds the panel's security headers to a handler's response.
func (p *Panel) secure(next web.Handler) web.Handler {
	return func(r *web.Request) *web.Response {
		// Every write checks the CSRF token itself, whatever the app's
		// web group holds (GET and HEAD always pass).
		res := lg.CheckCSRF(r, next)
		if res == nil {
			return nil
		}
		res = res.
			WithHeader("X-Content-Type-Options", "nosniff").
			WithHeader("Referrer-Policy", "same-origin").
			WithHeader("X-Frame-Options", "SAMEORIGIN")
		// API answers hold records: no copy in the browser's or a proxy's
		// cache, where the back button or the next user of a shared
		// computer could find them.
		if strings.HasPrefix(r.URL.Path, p.apiPrefix()) {
			res = res.WithHeader("Cache-Control", "no-store")
		}
		return res
	}
}

func (p *Panel) apiPrefix() string { return p.prefix() + "/api/" }

// prefix is what the panel's addresses start with: its Path, or "" when
// the panel is mounted at the root, so that prefix()+"/login" is "/login"
// and never "//login" (which a browser reads as the host "login").
func (p *Panel) prefix() string {
	if p.cfg.Path == "/" {
		return ""
	}
	return p.cfg.Path
}

// nonceFor is the request's CSP nonce: the app's, when its own middleware
// set one with vite.WithCSPNonce (its policy then governs the page), or a
// fresh one.
func nonceFor(r *web.Request) string {
	if n := vite.CSPNonce(r); n != "" {
		return n
	}
	return rand.Text()
}

// contentSecurityPolicy is the shell page's policy. Scripts: the panel's
// own and the app's Config.Scripts, each only with the nonce; styles: the
// panel's stylesheet and the brand <style> with the nonce (style properties
// React sets from code are not affected). Images may come from any https
// host, since uploads can live on a cloud disk; everything else is
// same-origin, and nothing may frame the panel from another site.
func (p *Panel) contentSecurityPolicy(nonce string) string {
	if p.cfg.CSP != "" {
		return strings.ReplaceAll(p.cfg.CSP, "{nonce}", nonce)
	}
	// An https script is allowed by its exact address, not its whole host:
	// a shared CDN would otherwise let any file on it run in the panel.
	scripts := []string{"'self'", "'nonce-" + nonce + "'"}
	for _, s := range p.cfg.Scripts {
		if u, err := url.Parse(s); err == nil && u.Scheme == "https" && !strings.ContainsAny(s, " ;,'") {
			if !slices.Contains(scripts, s) {
				scripts = append(scripts, s)
			}
		}
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + strings.Join(scripts, " "),
		"style-src 'self' 'nonce-" + nonce + "'",
		"img-src 'self' data: blob: https:",
		"font-src 'self'",
		"connect-src 'self'",
		"object-src 'none'",
		"frame-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'self'",
	}, "; ")
}

// passwordLimit is how many wrong passwords a signed-in user may give per
// minute where the panel asks for it again (profile, two-factor): someone
// at a session left open must not try passwords at full speed.
var passwordLimit = rate.PerMinute(5)

// checkPassword checks the signed-in user's password, counting wrong ones.
// It answers the rule to report on the password field, or "".
func checkPassword(r *web.Request, password string) (rule string, retryAfter int, err error) {
	key := "admin-password:" + auth.ID(r)
	if _, err := rate.Check(r, key, passwordLimit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return "throttled", int(tooMany.RetryAfter.Seconds() + 0.999), nil
		}
		return "", 0, err
	}
	if password == "" {
		return "required", 0, nil
	}
	if !auth.CheckPassword(r, password) {
		return "current_password", 0, rate.Hit(r, key, passwordLimit)
	}
	return "", 0, rate.Clear(r, key)
}
