package lg_test

import (
	"testing"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// GiveBack changes the rate package's count in the cache itself: taking
// through the framework and giving back here must leave the count as it
// was, and a key never taken is left alone.
func TestGiveBack(t *testing.T) {
	ctx := testContext(t)
	limit := lg.PerMinute(3)
	other := lg.PerHour(30)
	left := func(key string, limit lg.Limit) int {
		t.Helper()
		n, err := lg.Left(ctx, key, limit)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for range 2 {
		if wait, err := lg.Take(ctx, "k", limit); err != nil || wait != 0 {
			t.Fatalf("take: wait %d, %v", wait, err)
		}
	}
	if _, err := lg.Take(ctx, "k", other); err != nil {
		t.Fatal(err)
	}
	if n := left("k", limit); n != 1 {
		t.Fatalf("after two takes %d left, want 1", n)
	}
	if err := lg.GiveBack(ctx, "k", limit); err != nil {
		t.Fatal(err)
	}
	if n := left("k", limit); n != 2 {
		t.Errorf("after giving one back %d left, want 2", n)
	}
	// The other span's count is untouched.
	if n := left("k", other); n != 29 {
		t.Errorf("the hour's count has %d left, want 29", n)
	}
	if err := lg.GiveBack(ctx, "k", limit); err != nil {
		t.Fatal(err)
	}
	if n := left("k", limit); n != 3 {
		t.Errorf("after giving both back %d left, want 3", n)
	}
	// A full count gives one back and lets one more in.
	for range 3 {
		if _, err := lg.Take(ctx, "full", limit); err != nil {
			t.Fatal(err)
		}
	}
	if wait, _ := lg.Take(ctx, "full", limit); wait == 0 {
		t.Fatal("a fourth take passed a limit of three")
	}
	if err := lg.GiveBack(ctx, "full", limit); err != nil {
		t.Fatal(err)
	}
	if wait, err := lg.Take(ctx, "full", limit); err != nil || wait != 0 {
		t.Errorf("after giving one back: wait %d, %v", wait, err)
	}
	if err := lg.GiveBack(ctx, "never", limit); err != nil {
		t.Errorf("giving back an unknown key: %v", err)
	}
	if n := left("never", limit); n != 3 {
		t.Errorf("an unknown key has %d left, want 3", n)
	}
}
