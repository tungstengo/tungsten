package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// PasswordResets lets panel users who forgot their password get a link by
// email, from a "Forgot password?" link on the sign-in page. Build it with
// PasswordReset.
type PasswordResets struct {
	send     func(r *web.Request, email string) error
	validate func(r *web.Request, email, token string) (bool, error)
	reset    func(r *web.Request, email, token, password string) (userID string, err error)
}

// PasswordReset turns on password resets for T, the app's user model,
// which implements auth.Authenticatable and has a MailAddress method. It uses Laravel for Go's reset
// tokens (signed, single use, an hour long, kept in the cache) and mailer;
// reset emails are queued, so a queue worker must run.
//
// The panel serves the reset page and names it "password.reset", the route
// reset emails link to: an app with reset pages of its own keeps them and
// leaves this off.
//
//	c.PasswordReset = admin.PasswordReset[models.User]()
func PasswordReset[T auth.Authenticatable, P interface {
	*T
	mail.Recipient
}]() *PasswordResets {
	return &PasswordResets{
		send: func(r *web.Request, email string) error {
			return auth.SendResetLinkWith(r, email, func(ctx context.Context, user *T, link string) error {
				return mail.To(P(user)).Queue(ctx, auth.ResetPasswordEmail{URL: link})
			})
		},
		validate: func(r *web.Request, email, token string) (bool, error) {
			user, err := auth.ValidateResetToken[T](r, email, token)
			return user != nil, err
		},
		reset: func(r *web.Request, email, token, password string) (string, error) {
			user, err := auth.ResetPassword[T](r, email, token, password)
			if err != nil {
				return "", err
			}
			return (*user).AuthIdentifier(), nil
		},
	}
}

// forgotLimit is how many reset links one address may ask for per minute,
// whatever the email: each request costs a lookup and maybe an email.
var forgotLimit = lg.PerMinute(5)

// minPassword is the shortest new password a reset accepts.
const minPassword = 8

func (p *Panel) resetsOn() *web.Response {
	if p.cfg.PasswordReset == nil {
		return web.Abort(http.StatusNotFound)
	}
	return nil
}

// forgotPassword answers POST {path}/api/password/forgot with {"email"}.
// The answer is the same whether or not the email has an account.
func (p *Panel) forgotPassword(r *web.Request) *web.Response {
	if resp := p.resetsOn(); resp != nil {
		return resp
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	email, _ := body["email"].(string)
	email = strings.TrimSpace(email)
	errs := fieldErrors{}
	if email == "" {
		errs.add("email", "required", nil)
	} else if !strings.Contains(email, "@") {
		errs.add("email", "email", nil)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}

	wait, err := lg.Take(r, "admin-forgot:"+r.IPNetwork(), forgotLimit)
	if err != nil {
		return web.Fail(err)
	}
	if wait > 0 {
		errs.add("email", "throttled", wait)
		return invalid(errs)
	}
	// A demo account's password stays as the sign-in page shows it: no
	// link is sent, and the answer is the same as for any address, so it
	// says nothing about which addresses have accounts.
	if !p.isDemoEmail(email) {
		if err := p.cfg.PasswordReset.send(r, email); err != nil {
			return web.Fail(err)
		}
	}
	return lg.JSON(map[string]bool{"sent": true})
}

// checkReset answers GET {path}/api/password/check?email=&token= with
// whether the link still works, without spending it.
func (p *Panel) checkReset(r *web.Request) *web.Response {
	if resp := p.resetsOn(); resp != nil {
		return resp
	}
	if resp := resetThrottled(r); resp != nil {
		return resp
	}
	q := r.URL.Query()
	ok, err := p.cfg.PasswordReset.validate(r, q.Get("email"), q.Get("token"))
	if _, bad := errors.AsType[*web.InputError](err); bad {
		// Laravel for Go after 0.7 says so of a link that does not work.
		return lg.JSON(map[string]bool{"valid": false})
	}
	if err != nil {
		return web.Fail(err)
	}
	return lg.JSON(map[string]bool{"valid": ok})
}

// resetCheckLimit caps the reset links one address may try, right or wrong,
// on the check and on the reset itself: tokens are long and random, so this is
// defence in depth and a bound on the work they cost.
var resetCheckLimit = lg.PerMinute(10)

// resetThrottled counts one try, and answers 429 once an address has had too
// many, or nil.
func resetThrottled(r *web.Request) *web.Response {
	wait, err := lg.Take(r, "admin-reset-check:"+r.IPNetwork(), resetCheckLimit)
	if err != nil {
		return web.Fail(err)
	}
	if wait > 0 {
		return lg.JSON(map[string]any{"message": tell(r, "Too many attempts."), "retry_after": wait}).WithStatus(http.StatusTooManyRequests)
	}
	return nil
}

// resetPassword answers POST {path}/api/password/reset with {"email",
// "token", "password", "password_confirmation"}. It signs the user out
// everywhere and does not sign them in: they sign in with the new password.
func (p *Panel) resetPassword(r *web.Request) *web.Response {
	if resp := p.resetsOn(); resp != nil {
		return resp
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	text := func(k string) string { s, _ := body[k].(string); return s }
	email, token, password := strings.TrimSpace(text("email")), text("token"), text("password")
	errs := fieldErrors{}
	if email == "" || token == "" {
		errs.add("email", "reset_invalid", nil)
	}
	switch {
	case password == "":
		errs.add("password", "required", nil)
	case utf8.RuneCountInString(password) < minPassword:
		errs.add("password", "min_length", minPassword)
	case password != text("password_confirmation"):
		errs.add("password_confirmation", "confirmed", nil)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	if resp := resetThrottled(r); resp != nil {
		return resp
	}
	userID, err := p.cfg.PasswordReset.reset(r, email, token, password)
	if err != nil {
		if _, bad := errors.AsType[*web.InputError](err); bad {
			errs.add("email", "reset_invalid", nil)
			return invalid(errs)
		}
		return web.Fail(err)
	}
	// Nobody is signed in: the change is the account's own.
	dispatchChange(r, RecordChanged{Resource: ResourceAccount, Action: "password_reset", UserID: userID})
	return lg.JSON(map[string]string{"redirect": p.prefix() + "/login?reset=1"})
}
