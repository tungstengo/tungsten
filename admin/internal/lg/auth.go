package lg

import (
	"context"
	"errors"
	"log/slog"
	"reflect"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/session"
	"go.laravel.com/web"
)

// ErrNoAuth says what an app without an authentication guard on its web
// routes must add for the panel to sign anyone in.
var ErrNoAuth = errors.New("admin: the panel needs a signed-in user: append auth.Session[models.User]{} to the web middleware group in bootstrap/app.go, after StartSession")

// HasAuth reports whether r carries an authentication guard. Laravel for
// Go offers no question for it that does not panic, so this one asks and
// turns the panic into false, in this one place.
func HasAuth(r *web.Request) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	auth.Check(r)
	return true
}

// Attempt checks email and password against the app's users and signs the
// user in: an *web.InputError when they do not match.
func Attempt(r *web.Request, email, password string, remember bool) error {
	return auth.Attempt(r, email, password, remember)
}

// Login signs user in without a password, once another proof was given.
func Login[U auth.Authenticatable](r *web.Request, user *U, remember bool) error {
	return auth.Login(r, user, remember)
}

// Logout signs the user out and renews the session.
func Logout(r *web.Request) error { return auth.Logout(r) }

// EndSession signs this browser out whatever happens. Logout first renews
// the user's remember token, and leaves the session as it is when that
// cannot be written; then the session alone is ended.
func EndSession(r *web.Request) {
	err := auth.Logout(r)
	if err == nil {
		return
	}
	slog.ErrorContext(r, "admin: signing out could not renew the user's remember token; only this browser is signed out", "error", err)
	if err := auth.LogoutCurrentDevice(r); err != nil {
		slog.ErrorContext(r, "admin: signing this browser out", "error", err)
	}
}

// SignedInAs is the signed-in user when the app's users are of type T, and
// nil otherwise. Laravel for Go panics when asked for a user of another
// type, and has no question for which type they are.
func SignedInAs[T any](r *web.Request) (user *T) {
	defer func() {
		if recover() != nil {
			user = nil
		}
	}()
	return auth.User[T](r)
}

// Account is record, a pointer to a model, as a user who can sign in, if
// its type is one.
func Account(record any) (auth.Authenticatable, bool) {
	if u, ok := record.(auth.Authenticatable); ok {
		return u, true
	}
	if v := reflect.ValueOf(record); v.Kind() == reflect.Pointer && !v.IsNil() {
		u, ok := v.Elem().Interface().(auth.Authenticatable)
		return u, ok
	}
	return nil, false
}

// ForgetResetLink makes the user's unused password reset link worthless.
// Laravel for Go keeps it in the cache under this key until it is used or
// an hour old, also when the password is changed meanwhile.
func ForgetResetLink(ctx context.Context, userID string) error {
	return cache.Forget(ctx, "password_reset:web:"+userID)
}

// UpdatePassword stores a new password for the signed-in user. This
// browser stays signed in; every other session and remember-me cookie of
// the user stops working.
func UpdatePassword(r *web.Request, password string) error { return auth.UpdatePassword(r, password) }

// CheckPassword reports whether password is the signed-in user's.
func CheckPassword(r *web.Request, password string) bool { return auth.CheckPassword(r, password) }

// ViaRemember reports whether a remember-me cookie signed the user in on
// this request.
func ViaRemember(r *web.Request) bool { return auth.ViaRemember(r) }

// HasRememberCookie reports whether the browser sent a remember-me cookie,
// good or not. Laravel for Go names it for the web guard.
func HasRememberCookie(r *web.Request) bool {
	_, err := r.Cookie("remember_web")
	return err == nil
}

// SignedInSession reports whether the session is somebody's.
func SignedInSession(r *web.Request) bool { return r.Session().Has(session.UserIDKey) }

// EndThisDevice signs this browser out, its remember-me cookie included;
// the user's other devices stay signed in.
func EndThisDevice(r *web.Request) {
	if err := auth.LogoutCurrentDevice(r); err != nil {
		slog.ErrorContext(r, "admin: signing this browser out", "error", err)
	}
}
