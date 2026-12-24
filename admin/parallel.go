package admin

import (
	"errors"
	"runtime/debug"

	"go.laravel.com/web"
)

// sheltered runs f, which calls the app's own code (a Query, a Can, a
// widget) on a goroutine of the panel's, and returns a panic in it as an
// error. Laravel for Go recovers one on the request's own goroutine only:
// on another it would end the server, not the request.
func sheltered(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = &web.PanicError{Value: v, Stack: debug.Stack()}
		}
	}()
	return f()
}

// stackOf is, for a log line, where a panic in the app's code happened.
func stackOf(err error) []any {
	var p *web.PanicError
	if !errors.As(err, &p) {
		return nil
	}
	return []any{"stack", string(p.Stack)}
}
