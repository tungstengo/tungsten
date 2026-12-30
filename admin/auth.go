package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
	"github.com/tungstengo/tungsten/admin/internal/scope"
)

// UserInfo describes the signed-in user for the panel's header.
type UserInfo struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	// Avatar is an image URL; without one the panel shows initials.
	Avatar string `json:"avatar,omitempty"`
}

// Sign-ins are counted three ways, and the first that is full makes the next
// try wait: one email from one address (a person mistyping), one address
// whatever the email (guesses spread over many accounts), and one account
// whatever the address (guesses spread over many addresses). Anyone may fill
// the last to keep the owner out, so a browser that signed in as the account
// before skips it (device.go), and filling it is logged.
//
// A try is counted before its password is checked, or many sent together
// would all be checked before the first was counted. The right password
// clears the counts of its email. An address's count of wrong ones cannot be
// cleared, as that would free every other guess from it, so the right
// password gives back only its own try; a ceiling on every try from the
// address, right ones included, holds a burst as well.
var (
	loginLimit        = lg.PerMinute(5)
	loginAddressLimit = lg.PerMinute(20)
	loginAddressTries = lg.PerMinute(60)
	loginAccountLimit = lg.PerHour(30)
)

type loginBucket struct {
	key   string
	limit lg.Limit
	// cleared by the right password.
	cleared bool
	// account is the count of one account from every address.
	account bool
}

// loginAddressKey counts the wrong passwords from one address.
func loginAddressKey(r *web.Request) string { return "admin-login-address:" + r.IPNetwork() }

// loginBuckets are the counts a sign-in as email from r's address takes from. A
// demo account's password is on the sign-in page, so guessing it means
// nothing: it has no account count, which anyone could fill to keep every
// visitor of a public demo out.
func (p *Panel) loginBuckets(r *web.Request, email string) []loginBucket {
	email = strings.ToLower(email)
	buckets := []loginBucket{
		// In this order: someone who keeps trying while told to wait takes
		// nothing from the address, which others share, and an address told
		// to wait takes nothing from the account.
		{"admin-login:" + email + "|" + r.IPNetwork(), loginLimit, true, false},
		{"admin-login-tries:" + r.IPNetwork(), loginAddressTries, false, false},
	}
	if !p.isDemoEmail(email) && !knownDevice(r, email) {
		// MySQL finds admin@ under ádmin@ as well, and under more spellings
		// than could be listed, control characters included: those with a sign
		// no plain address has share one count, or each would be a fresh set
		// of guesses at the account.
		account := email
		if strings.ContainsFunc(email, func(c rune) bool { return c <= ' ' || c > '~' }) {
			account = "(not plain)"
		}
		buckets = append(buckets, loginBucket{"admin-login-account:" + account, loginAccountLimit, true, true})
	}
	return buckets
}

// guard runs CanAccess before every panel request. A guest who is denied is
// sent to the login page (an API call gets 401); a signed-in user who is
// denied gets 403.
func (p *Panel) guard(next web.Handler) web.Handler {
	return p.secure(func(r *web.Request) *web.Response {
		if p.idleOut(r) {
			return p.timedOut(r)
		}
		if err := p.access(r); err != nil {
			if auth.ID(r) == "" {
				return p.unauthenticated(r)
			}
			return p.denied(r, err)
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
		ctx := context.WithValue(withContentLocales(withCountCache(r.Context(), p.countCache, auth.ID(r)), p.cfg.ContentLocales), panelKey{}, p)
		res := next(r.WithContext(scope.With(ctx, scope.Panel{Rows: p.scopedRows, HoldsDays: p.holdsDays})))
		// A write through the panel may have changed any count or total;
		// the request is over, so what it wrote is committed, and its user
		// is given only counts computed from now on.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			p.countCache.changed(auth.ID(r))
		}
		return res
	})
}

// denied answers a signed-in user the panel refuses. With a plugin's
// banner up, such as "You are signed in as Ada" while an admin
// impersonates someone who may not use the panel, the refusal carries it,
// and a page opens the panel's own shell to show it: the banner's button is
// then the way back, where a bare 403 would leave none.
func (p *Panel) denied(r *web.Request, err error) *web.Response {
	if fromClient(r) {
		return web.Fail(err) // a program has no use for a banner
	}
	banners := p.bannersFor(r)
	if len(banners) == 0 {
		return web.Fail(err)
	}
	if p.wantsJSON(r) {
		return lg.JSON(map[string]any{"message": tell(r, "You may not use the admin panel."), "banners": banners}).WithStatus(http.StatusForbidden)
	}
	if r.Method != http.MethodGet {
		return web.Fail(err)
	}
	return p.page(r, false).WithStatus(http.StatusForbidden)
}

const lockedPanel = "The admin panel is locked: set admin.Config.CanAccess."

// access is CanAccess, and refuses an account that a users resource of the
// panel holds in its trash: deleted there, it is deleted here.
func (p *Panel) access(r *web.Request) error {
	if p.cfg.CanAccess == nil {
		return auth.Deny(lockedPanel)
	}
	if err := p.cfg.CanAccess(r); err != nil {
		return err
	}
	for _, res := range p.cfg.Resources {
		if res.trashedUser(r, res) {
			return auth.Deny(tell(r, "You may not use the admin panel."))
		}
	}
	return nil
}

// wantsJSON tells a program's request, and any to the panel's API, from a
// browser's that opens a page.
func (p *Panel) wantsJSON(r *web.Request) bool {
	return strings.HasPrefix(r.URL.Path, p.apiPrefix()) || r.WantsJSON()
}

func (p *Panel) unauthenticated(r *web.Request) *web.Response {
	if p.wantsJSON(r) {
		return lg.JSON(map[string]string{"message": "Sign in to use the admin panel."}).WithStatus(http.StatusUnauthorized)
	}
	return web.Redirect(p.prefix() + "/login?next=" + url.QueryEscape(r.URL.RequestURI()))
}

// guestPage serves the shell for the password pages, which a guest opens
// from the sign-in page or an email; a signed-in user goes to the panel.
func (p *Panel) guestPage(r *web.Request) *web.Response {
	if auth.ID(r) != "" && p.access(r) == nil {
		return web.Redirect(p.cfg.Path)
	}
	return p.page(r, false)
}

// loginPage serves the shell for /login; a signed-in user with access goes
// straight to the panel.
func (p *Panel) loginPage(r *web.Request) *web.Response {
	// Without a guard no one could sign in: say what to add, on the first
	// visit, rather than fail at the first password.
	if !lg.HasAuth(r) {
		return web.Fail(lg.ErrNoAuth)
	}
	// As in guard: whom the idle timeout turns away from the panel is not
	// asked for a code here either, which would sign them back in.
	if p.idleOut(r) {
		return web.Redirect(p.prefix() + "/login?idle=1&next=" + url.QueryEscape(safeNext(r.URL.Query().Get("next"), p.cfg.Path)))
	}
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
func (p *Panel) login(r *web.Request) *web.Response {
	if !lg.HasAuth(r) {
		return web.Fail(lg.ErrNoAuth)
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	email, _ := body["email"].(string)
	password, _ := body["password"].(string)
	// With an idle timeout, no cookie may outlast it.
	remember, _ := body["remember"].(bool)
	remember = remember && p.cfg.IdleTimeout <= 0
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
	// The address's count of wrong passwords is taken first, so an address
	// told to wait takes nothing from the others, and given back unless the
	// password turns out wrong.
	wait, err := lg.Take(r, loginAddressKey(r), loginAddressLimit)
	if err != nil {
		return web.Fail(err)
	}
	if wait > 0 {
		errs.add("email", "throttled", wait)
		return invalid(errs)
	}
	notWrong := func() error { return lg.GiveBack(r, loginAddressKey(r), loginAddressLimit) }
	for _, b := range buckets {
		wait, err := lg.Take(r, b.key, b.limit)
		if err != nil {
			return web.Fail(errors.Join(err, notWrong()))
		}
		if wait > 0 {
			if err := notWrong(); err != nil {
				return web.Fail(err)
			}
			errs.add("email", "throttled", wait)
			return invalid(errs)
		}
	}

	twoStep, err := p.signIn(r, email, password, remember)
	if wait := lg.ToldToWait(err); wait > 0 {
		// Laravel's own limit, which the app's sign-in form fills too. The
		// password was not looked at, so it counts as no guess here.
		for _, b := range buckets {
			if b.cleared {
				err = errors.Join(err, lg.GiveBack(r, b.key, b.limit))
			}
		}
		if err := notWrong(); err != nil {
			return web.Fail(err)
		}
		errs.add("email", "throttled", wait)
		return invalid(errs)
	}
	if err != nil {
		if _, failed := errors.AsType[*web.InputError](err); failed {
			for _, b := range buckets {
				if b.account {
					if left, _ := lg.Left(r, b.key, b.limit); left == 0 {
						slog.WarnContext(r, "admin: sign-in held for an hour after many wrong passwords; browsers that signed in as it before may still try", "email", email)
					}
				}
			}
			errs.add("email", "credentials", nil)
			return invalid(errs)
		}
		return web.Fail(errors.Join(err, notWrong()))
	}
	if err := notWrong(); err != nil {
		return web.Fail(err)
	}
	for _, b := range buckets {
		if !b.cleared {
			continue
		}
		if err := lg.Clear(r, b.key); err != nil {
			return web.Fail(err)
		}
	}
	// The password was right; the code is the second step.
	if twoStep {
		return lg.JSON(map[string]bool{"two_factor": true})
	}

	return p.letIn(r, email, body)
}

// letIn answers a sign-in that has shown all it owes. A valid account
// without panel access is signed out again, so a customer's login cannot
// linger in the admin's session cookie. email is what was typed, or "" for
// who signed in elsewhere and was only asked for a code here.
func (p *Panel) letIn(r *web.Request, email string, body map[string]any) *web.Response {
	if err := p.access(r); err != nil {
		if p.behind(r) != "" {
			lg.EndThisDevice(r) // see logout
		} else {
			lg.EndSession(r)
		}
		return p.noAccess(r)
	}
	p.markActive(r)
	res := lg.JSON(map[string]string{"redirect": safeNext(fmt.Sprint(body["next"]), p.cfg.Path)})
	if email == "" {
		return res
	}
	p.markDemo(r, email)
	return p.rememberDevice(r, res, email)
}

// signIn checks the password and signs in, or, for a user with two-factor
// on, holds the sign-in until their code.
func (p *Panel) signIn(r *web.Request, email, password string, remember bool) (twoStep bool, err error) {
	// A code shown in this session before was someone else's sign-in: an
	// impersonation started from this one must not count it.
	r.Session().Forget(passedKey)
	r.Session().Forget(appCodeKey)
	if p.cfg.TwoFactor == nil {
		err = lg.Attempt(r, email, password, remember)
	} else {
		r.Session().Forget(pendingKey)
		twoStep, err = p.beginTwoFactor(r, email, password, remember)
	}
	if errors.Is(err, lg.ErrOwesCode) {
		r.Session().Put(appCodeKey, email)
		return true, nil
	}
	return twoStep, err
}

// logout ends the user's sign-in, on every browser that keeps them signed in.
// Someone signed in as them, such as an admin who impersonates a customer,
// ends it here alone: the customer's own devices are not theirs to sign out.
func (p *Panel) logout(r *web.Request) *web.Response {
	// A sign-in waiting for its code ends too.
	if r.HasSession() {
		r.Session().Forget(pendingKey)
		r.Session().Forget(appCodeKey)
	}
	switch {
	case auth.ID(r) == "":
	case p.behind(r) != "":
		lg.EndThisDevice(r)
	default:
		if err := lg.Logout(r); err != nil {
			return web.Fail(err)
		}
	}
	return lg.JSON(map[string]string{"redirect": p.prefix() + "/login"})
}

// me answers GET {path}/api/me with the signed-in user's header details.
func (p *Panel) me(r *web.Request) *web.Response {
	return lg.JSON(p.meFor(r))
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
	// The browser takes "/admin/../x" for "/x", however the dots are written.
	if slices.ContainsFunc(strings.Split(u.Path, "/"), func(s string) bool { return s == "." || s == ".." }) {
		return home
	}
	if !strings.HasPrefix(u.Path, "/") || (base != "" && u.Path != base && !strings.HasPrefix(u.Path, base+"/")) {
		return home
	}
	return u.RequestURI()
}

// noAccess refuses an account the panel's CanAccess turns away. A panel
// without one lets nobody in and says so to whoever sets it up. On a
// developer's machine (APP_DEBUG on, not production) with ADMIN_EMAILS
// empty it also says why, since the installer's rule admits only those
// emails: a new app's first sign-in otherwise ends at a refusal with no clue.
// The panel cannot tell that rule from one the app wrote, a role say, so the
// hint names whose rule it speaks of.
func (p *Panel) noAccess(r *web.Request) *web.Response {
	body := map[string]string{"message": "This account cannot use the admin panel."}
	app := config.From(r).App
	switch {
	case p.cfg.CanAccess == nil:
		body["hint"] = lockedPanel
	case len(p.cfg.AdminEmails) == 0 && app.Debug && app.Env != config.Production:
		body["hint"] = "CanAccess in panel/panel.go refused this account. The rule the installer writes lets in only the emails ADMIN_EMAILS in .env lists, and it lists none: put yours there and restart the app. A rule you wrote yourself decides on its own."
	}
	return lg.JSON(body).WithStatus(http.StatusForbidden)
}
