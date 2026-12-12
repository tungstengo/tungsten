package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// UserInfo describes the signed-in user for the panel's header.
type UserInfo struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	// Avatar is an image URL; without one the panel shows initials.
	Avatar string `json:"avatar,omitempty"`
}

// Failed sign-ins are counted three ways, and the first that is full makes
// the next try wait: one email from one address (a person mistyping), one
// address whatever the email (guesses spread over many accounts), and one
// account whatever the address (guesses spread over many addresses). The
// last is generous, as anyone may fill it to keep the owner out for a while.
var (
	loginLimit        = rate.PerMinute(5)
	loginAddressLimit = rate.PerMinute(20)
	loginAccountLimit = rate.PerHour(30)
)

type loginBucket struct {
	key   string
	limit rate.Limit
	// cleared by the right password; an address keeps its count, as an
	// office shares one.
	cleared bool
}

// loginBuckets are the counts a sign-in as email from r's address fills. A
// demo account's password is on the sign-in page, so guessing it means
// nothing: it has no account count, which anyone could fill to keep every
// visitor of a public demo out.
func (p *Panel) loginBuckets(r *web.Request, email string) []loginBucket {
	email = strings.ToLower(email)
	buckets := []loginBucket{
		{"admin-login:" + email + "|" + r.IP(), loginLimit, true},
		{"admin-login-address:" + r.IP(), loginAddressLimit, false},
	}
	if !slices.ContainsFunc(p.cfg.DemoAccounts, func(d DemoAccount) bool { return strings.EqualFold(d.Email, email) }) {
		buckets = append(buckets, loginBucket{"admin-login-account:" + email, loginAccountLimit, true})
	}
	return buckets
}

// guard runs CanAccess before every panel request. A guest who is denied is
// sent to the login page (an API call gets 401); a signed-in user who is
// denied gets 403.
func (p *Panel) guard(next web.Handler) web.Handler {
	return p.secure(func(r *web.Request) *web.Response {
		if err := p.access(r); err != nil {
			if auth.ID(r) == "" {
				return p.unauthenticated(r)
			}
			return web.Fail(err)
		}
		// Two-factor holds for every way into the session (the app's own
		// login, social login, a remember-me cookie), not only the panel's
		// sign-in: a user with it on shows their code before the panel opens.
		if need, err := p.needsCode(r); err != nil {
			return web.Fail(err)
		} else if need {
			return p.askForCode(r)
		}
		if p.cfg.Tenancy != nil {
			withTenant, err := p.withTenant(r)
			if err != nil {
				return web.Fail(err)
			}
			r = withTenant
		}
		if p.cfg.Roles != nil {
			withGrants, err := p.withGrants(r)
			if err != nil {
				return web.Fail(err)
			}
			r = withGrants
		}
		res := next(r.WithContext(context.WithValue(withContentLocales(withCountCache(r.Context(), p.countCache), p.cfg.Locales), panelKey{}, p)))
		// A write through the panel may have changed any count or total;
		// the request is over, so what it wrote is committed.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			p.countCache.changed()
		}
		return res
	})
}

func (p *Panel) access(r *web.Request) error {
	if p.cfg.CanAccess == nil {
		return auth.Deny("The admin panel is locked: set admin.Config.CanAccess.")
	}
	return p.cfg.CanAccess(r)
}

func (p *Panel) unauthenticated(r *web.Request) *web.Response {
	if strings.HasPrefix(r.URL.Path, p.apiPrefix()) || r.Header.Get("Accept") == "application/json" {
		return web.JSON(map[string]string{"message": "Sign in to use the admin panel."}).WithStatus(http.StatusUnauthorized)
	}
	return web.Redirect(p.prefix() + "/login?next=" + url.QueryEscape(r.URL.RequestURI()))
}

// loginPage serves the shell for /login; a signed-in user with access goes
// straight to the panel.
// guestPage serves the shell for the password pages, which a guest opens
// from the sign-in page or an email; a signed-in user goes to the panel.
func (p *Panel) guestPage(r *web.Request) *web.Response {
	if auth.ID(r) != "" && p.access(r) == nil {
		return web.Redirect(p.cfg.Path)
	}
	return p.page(r, false)
}

func (p *Panel) loginPage(r *web.Request) *web.Response {
	if need, err := p.needsCode(r); err == nil && need {
		p.holdForCode(r)
		return p.page(r, false)
	}
	if auth.ID(r) != "" && p.access(r) == nil {
		return web.Redirect(safeNext(r.URL.Query().Get("next"), p.cfg.Path))
	}
	return p.page(r, false)
}

// login answers POST {path}/api/login with {"email", "password", "remember"}.
func (p *Panel) login(r *web.Request) (resp *web.Response) {
	// auth.Attempt panics when the app has no authentication guard...
	defer func() {
		if recover() != nil {
			resp = web.Fail(errors.New("admin: login needs auth.Session middleware in bootstrap/app.go"))
		}
	}()

	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	email, _ := body["email"].(string)
	password, _ := body["password"].(string)
	remember, _ := body["remember"].(bool)
	email = strings.TrimSpace(email)

	errs := fieldErrors{}
	if email == "" {
		errs.add("email", "required", nil)
	}
	if password == "" {
		errs.add("password", "required", nil)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}

	buckets := p.loginBuckets(r, email)
	for _, b := range buckets {
		if _, err := rate.Check(r, b.key, b.limit); err != nil {
			if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
				errs.add("email", "throttled", int(tooMany.RetryAfter.Seconds()+0.999))
				return invalid(errs)
			}
			return web.Fail(err)
		}
	}

	twoStep, err := p.signIn(r, email, password, remember)
	if err != nil {
		if _, failed := errors.AsType[*web.InputError](err); failed {
			for _, b := range buckets {
				if hitErr := rate.Hit(r, b.key, b.limit); hitErr != nil {
					return web.Fail(hitErr)
				}
			}
			errs.add("email", "credentials", nil)
			return invalid(errs)
		}
		return web.Fail(err)
	}
	for _, b := range buckets {
		if !b.cleared {
			continue
		}
		if err := rate.Clear(r, b.key); err != nil {
			return web.Fail(err)
		}
	}
	// The password was right; the code is the second step.
	if twoStep {
		return web.JSON(map[string]bool{"two_factor": true})
	}

	// A valid account without panel access is signed out again, so a
	// customer's login cannot linger in the admin's session cookie...
	if err := p.access(r); err != nil {
		_ = auth.Logout(r)
		return web.JSON(map[string]string{"message": "This account cannot use the admin panel."}).WithStatus(http.StatusForbidden)
	}

	return web.JSON(map[string]string{"redirect": safeNext(fmt.Sprint(body["next"]), p.cfg.Path)})
}

// signIn checks the password and signs in, or, for a user with two-factor
// on, holds the sign-in until their code.
func (p *Panel) signIn(r *web.Request, email, password string, remember bool) (twoStep bool, err error) {
	if p.cfg.TwoFactor == nil {
		return false, auth.Attempt(r, email, password, remember)
	}
	r.Session().Forget(pendingKey)
	return p.beginTwoFactor(r, email, password, remember)
}

func (p *Panel) logout(r *web.Request) *web.Response {
	// A sign-in waiting for its code ends too.
	if p.cfg.TwoFactor != nil && r.HasSession() {
		r.Session().Forget(pendingKey)
	}
	if auth.ID(r) != "" {
		if err := auth.Logout(r); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(map[string]string{"redirect": p.prefix() + "/login"})
}

// me answers GET {path}/api/me with the signed-in user's header details.
func (p *Panel) me(r *web.Request) *web.Response {
	return web.JSON(p.meFor(r))
}

func (p *Panel) meFor(r *web.Request) UserInfo {
	info := UserInfo{Name: "Admin"}
	if id := auth.ID(r); id != "" {
		info.Name = "#" + id
	}
	if p.cfg.User != nil {
		info = p.cfg.User(r)
	}
	return info
}

// safeNext keeps a post-login redirect inside the panel, so a crafted link
// cannot send a fresh session to another site. base is the panel's Path;
// at the root ("/") every path of the site is the panel's.
func safeNext(next, base string) string {
	home := base
	if base == "/" {
		base = ""
	}
	u, err := url.Parse(next)
	if err != nil || next == "" || u.IsAbs() || u.Host != "" || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") {
		return home
	}
	if !strings.HasPrefix(u.Path, "/") || (base != "" && u.Path != base && !strings.HasPrefix(u.Path, base+"/")) {
		return home
	}
	return u.RequestURI()
}
