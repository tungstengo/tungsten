package admin

import (
	"context"
	"testing"
)

// Two callers that share a slug, kind and query but keep different types
// get their own values: the type is part of the key, and a value of
// another type is computed again rather than a panic.
func TestCacheKeepsTypesApart(t *testing.T) {
	ctx := withCountCache(context.Background(), newCountCache())
	n, err := remembered(ctx, "items", "count", "select 1", nil, func() (int, error) { return 7, nil })
	if err != nil || n != 7 {
		t.Fatalf("int = %v, %v", n, err)
	}
	f, err := remembered(ctx, "items", "count", "select 1", nil, func() (*float64, error) { v := 2.5; return &v, nil })
	if err != nil || f == nil || *f != 2.5 {
		t.Fatalf("*float64 = %v, %v", f, err)
	}
	again, _ := remembered(ctx, "items", "count", "select 1", nil, func() (int, error) { return 99, nil })
	if again != 7 {
		t.Errorf("the int was not kept: %d", again)
	}
}
