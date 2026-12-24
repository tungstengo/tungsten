package admin

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// A demo account is shared by everyone trying the panel, so what one
// visitor does to the account itself would lock the next one out: a new
// password or email, two-factor sign-in, a reset link. Those are refused
// for a user who signed in through one of Config.DemoAccounts; everything
// else (records, roles, settings) stays theirs to try. Plugins ask with
// IsDemoAccount, as the backups plugin does before a download.

// A demo visitor is known four ways: the session that signed in on the
// panel's page with a demo account's email, any later session of that user
// (a remember-me cookie, kept in memory until a restart), for a sign-in
// elsewhere, the email Config.User reports, and as a user that a demo
// visitor made or changed (in memory as well): signed in as an account of
// their own making, they would be past every refusal here.

// demoUsers holds the ids of the users who signed in with a demo account's
// email on the panel's sign-in page.
type demoUsers struct {
	sync.Mutex
	ids map[string]bool
}

func (d *demoUsers) add(id string) {
	d.Lock()
	defer d.Unlock()
	if d.ids == nil {
		d.ids = map[string]bool{}
	}
	d.ids[id] = true
}

func (d *demoUsers) has(id string) bool {
	d.Lock()
	defer d.Unlock()
	return d.ids[id]
}

// isDemoEmail reports whether email is one of Config.DemoAccounts.
func (p *Panel) isDemoEmail(email string) bool {
	return slices.ContainsFunc(p.cfg.DemoAccounts, func(d DemoAccount) bool { return strings.EqualFold(d.Email, strings.TrimSpace(email)) })
}

// demoSessionKey marks a session that signed in with a demo account. It
// follows the session, so a demo admin who signs in as another user (the
// impersonation plugin) is still a demo visitor.
const demoSessionKey = "admin.demo"

// markDemo notes the signed-in user, and the session, as a demo account's
// when email is one, and the session of a user that a demo visitor made.
func (p *Panel) markDemo(r *web.Request, email string) {
	id := auth.ID(r)
	switch {
	case id == "":
		return
	case p.isDemoEmail(email):
		p.demo.add(id)
	case !p.demoMade.has(id):
		return
	}
	if r.HasSession() {
		r.Session().Put(demoSessionKey, true)
	}
}

// noteDemoAccount remembers a user that a demo visitor makes or changes, a
// new password included: whoever signs in with it is still that visitor.
func noteDemoAccount(r *web.Request, record any) {
	p, ok := r.Context().Value(panelKey{}).(*Panel)
	if !ok || !p.demoUser(r) {
		return
	}
	if user, ok := lg.Account(record); ok {
		p.demoMade.add(user.AuthIdentifier())
	}
}

func (p *Panel) demoUser(r *web.Request) bool {
	if len(p.cfg.DemoAccounts) == 0 || auth.ID(r) == "" {
		return false
	}
	if r.HasSession() {
		if marked, ok := r.Session().Value[bool](demoSessionKey); ok && marked {
			return true
		}
	}
	if p.demo.has(auth.ID(r)) || p.demoMade.has(auth.ID(r)) {
		return true
	}
	// Signed in some other way (the app's own sign-in page, a remember-me
	// cookie after a restart): Config.User says who it is.
	return p.cfg.User != nil && p.isDemoEmail(p.cfg.User(r).Email)
}

// IsDemoAccount reports whether the request's user signed in as one of
// Config.DemoAccounts, whose password everyone can read on the sign-in
// page, or as a user that such a visitor made. A plugin refuses what would leak others' data or lock the account
// for the next visitor, such as downloading a backup. It is false outside
// a panel request.
func IsDemoAccount(r *web.Request) bool {
	p, ok := r.Context().Value(panelKey{}).(*Panel)
	return ok && p.demoUser(r)
}

// keepsDemoAccount refuses a demo visitor's change to a demo account's own
// row, through a resource of the app's users: its password and role stay as
// the sign-in page promises the next visitor. Other users are theirs to try.
func keepsDemoAccount(r *web.Request, record any) error {
	p, ok := r.Context().Value(panelKey{}).(*Panel)
	if !ok || !p.demoUser(r) {
		return nil
	}
	user, ok := lg.Account(record)
	if !ok {
		return nil
	}
	if email, _ := lg.Values(record, []string{"email"})["email"].(string); p.demo.has(user.AuthIdentifier()) || p.isDemoEmail(email) {
		return auth.Deny(demoRefusal(r))
	}
	return nil
}

func demoRefusal(ctx context.Context) string {
	return tell(ctx, "This is a shared demo account: its password, email and sign-in settings stay as they are for the next visitor.")
}

// refuseDemo answers a demo account's attempt to change the account itself.
func (p *Panel) refuseDemo(r *web.Request) *web.Response {
	if !p.demoUser(r) {
		return nil
	}
	return lg.JSON(map[string]string{"message": demoRefusal(r)}).WithStatus(http.StatusForbidden)
}
