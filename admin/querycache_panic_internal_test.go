package admin

import (
	"context"
	"testing"
	"time"
)

// A computation that panics is over: the next request for its value does
// not wait for it.
func TestAPanicKeepsNoOneWaiting(t *testing.T) {
	ctx := withCountCache(t.Context(), newCountCache(), "1")
	func() {
		defer func() { _ = recover() }()
		_, _ = rememberedFor(ctx, time.Minute, false, "widget", "Sales", "0", nil, func() (any, error) { panic("the app's mistake") })
	}()
	next, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, err := rememberedFor(next, time.Minute, false, "widget", "Sales", "0", nil, func() (any, error) { return 1, nil })
	if err != nil || v != 1 {
		t.Errorf("the next request got %v, %v", v, err)
	}
}
