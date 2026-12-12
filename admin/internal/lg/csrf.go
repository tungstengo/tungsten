package lg

import (
	"go.laravel.com/middleware"
	"go.laravel.com/web"
)

// CheckCSRF runs Laravel's own CSRF check around next, for requests that
// carry a session. The web group runs it too; a second run of the same check
// is harmless, and it keeps the panel's writes protected when an app takes
// the middleware out of its group.
func CheckCSRF(r *web.Request, next web.Handler) *web.Response {
	if !r.HasSession() {
		return next(r)
	}
	return middleware.ValidateCSRFToken{}.Handle(r, web.Next(next))
}
