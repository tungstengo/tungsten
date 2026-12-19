package admin

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Two callers that share a slug, kind and query but keep different types
// get their own values: the type is part of the key, and a value of
// another type is computed again rather than a panic.
func TestCacheKeepsTypesApart(t *testing.T) {
	ctx := withCountCache(context.Background(), newCountCache(), "1")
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

// countFor is a remembered count for user that reports whether it ran.
func countFor(c *countCache, user string, n int) (int, bool) {
	ran := false
	v, _ := remembered(withCountCache(context.Background(), c, user), "items", "count", "select count(*)", nil, func() (int, error) {
		ran = true
		return n, nil
	})
	return v, ran
}

// A user's own write makes their counts out of date for them; someone
// else's shows within countTTL, as a write from outside the panel does.
func TestCacheFollowsTheUsersOwnWrites(t *testing.T) {
	c := newCountCache()
	if n, ran := countFor(c, "ada", 10); n != 10 || !ran {
		t.Fatalf("first count = %d, ran %v", n, ran)
	}
	c.changed("ada")
	if n, ran := countFor(c, "bob", 11); n != 10 || ran {
		t.Errorf("bob, after ada's write: %d (ran %v), want the kept 10", n, ran)
	}
	if n, ran := countFor(c, "ada", 11); n != 11 || !ran {
		t.Errorf("ada, after her own write: %d (ran %v), want a new 11", n, ran)
	}
	// Computed after ada's write: it serves her, and bob, from now on.
	if n, ran := countFor(c, "ada", 12); n != 11 || ran {
		t.Errorf("ada again: %d (ran %v), want the kept 11", n, ran)
	}
	if n, ran := countFor(c, "bob", 12); n != 11 || ran {
		t.Errorf("bob again: %d (ran %v), want the kept 11", n, ran)
	}
}

// Requests that need the same count at once run its query once.
func TestCacheSharesAComputationUnderWay(t *testing.T) {
	c := newCountCache()
	ctx := withCountCache(context.Background(), c, "ada")
	release := make(chan struct{})
	var runs atomic.Int32
	var wg sync.WaitGroup
	got := make([]int, 20)
	for i := range got {
		wg.Go(func() {
			got[i], _ = remembered(ctx, "items", "count", "select count(*)", nil, func() (int, error) {
				runs.Add(1)
				<-release
				return 5, nil
			})
		})
	}
	waitUntil(t, func() bool { return waiters(c) == len(got)-1 })
	close(release)
	wg.Wait()
	if runs.Load() != 1 {
		t.Errorf("the query ran %d times, want once", runs.Load())
	}
	for i, n := range got {
		if n != 5 {
			t.Errorf("request %d got %d", i, n)
		}
	}
}

// A computation that started before a user's write is not given to them:
// it may not see what they wrote.
func TestCacheDoesNotShareAnOlderComputation(t *testing.T) {
	c := newCountCache()
	release := make(chan struct{})
	started := make(chan struct{})
	done := make(chan int)
	go func() {
		n, _ := remembered(withCountCache(context.Background(), c, "bob"), "items", "count", "select count(*)", nil, func() (int, error) {
			close(started)
			<-release
			return 1, nil
		})
		done <- n
	}()
	<-started
	c.changed("ada")
	// Given bob's computation, ada would wait for it; it ends only below.
	own := make(chan int)
	go func() { n, _ := countFor(c, "ada", 2); own <- n }()
	select {
	case n := <-own:
		if n != 2 {
			t.Errorf("ada got %d, want her own count 2", n)
		}
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("ada waits for a computation that started before her write")
	}
	close(release)
	if n := <-done; n != 1 {
		t.Errorf("bob got %d, want 1", n)
	}
	// The older computation, finished last, does not replace ada's newer one.
	if n, ran := countFor(c, "ada", 3); n != 2 || ran {
		t.Errorf("ada after both: %d (ran %v), want the kept 2", n, ran)
	}
}

// A failed shared computation is not given to those waiting for it: each
// runs the query itself, and nothing is kept.
func TestCacheWaitersRunAFailedComputationThemselves(t *testing.T) {
	c := newCountCache()
	ctx := withCountCache(context.Background(), c, "ada")
	release := make(chan struct{})
	var runs atomic.Int32
	failed := make(chan error)
	go func() {
		_, err := remembered(ctx, "items", "count", "select count(*)", nil, func() (int, error) {
			runs.Add(1)
			<-release
			return 0, errors.New("canceled")
		})
		failed <- err
	}()
	waitUntil(t, func() bool { return runs.Load() == 1 })
	got := make(chan int)
	go func() {
		n, _ := remembered(ctx, "items", "count", "select count(*)", nil, func() (int, error) { return 4, nil })
		got <- n
	}()
	waitUntil(t, func() bool { return waiters(c) == 1 })
	close(release)
	if err := <-failed; err == nil {
		t.Error("the failed computation reported no error")
	}
	if n := <-got; n != 4 {
		t.Errorf("the waiter got %d, want its own 4", n)
	}
}

// Past countCacheLimit users, the record of who wrote when starts over,
// and every user is held to the newest write so none sees an older count.
func TestCacheForgetsWritersSafely(t *testing.T) {
	c := newCountCache()
	countFor(c, "ada", 1)
	c.changed("ada")
	for i := range countCacheLimit {
		c.changed(fmt.Sprint("user", i))
	}
	if n, ran := countFor(c, "ada", 2); n != 2 || !ran {
		t.Errorf("ada after the record started over: %d (ran %v), want a new 2", n, ran)
	}
}

// waiters counts the requests waiting for computations under way.
func waiters(c *countCache) int {
	c.Lock()
	defer c.Unlock()
	n := 0
	for _, f := range c.flights {
		n += f.waiters
	}
	return n
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
	}
}

// A remembered count is squared with the page just read, so a list never
// says fewer records than it shows, or more than a short last page ends at.
func TestTheTotalAgreesWithThePage(t *testing.T) {
	for _, c := range []struct {
		name                  string
		total, page, per, got int
		want                  int
	}{
		{"kept count is right", 40, 1, 25, 25, 40},
		{"rows came after the count", 1, 1, 25, 2, 2},
		{"a full page beyond the count", 10, 2, 25, 25, 50},
		{"rows went after the count", 30, 1, 25, 3, 3},
		{"a short last page", 99, 3, 25, 4, 54},
		{"page one is empty", 5, 1, 25, 0, 0},
		{"a page past the end says nothing", 40, 9, 25, 0, 40},
	} {
		if got := totalSeen(c.total, c.page, c.per, c.got); got != c.want {
			t.Errorf("%s: totalSeen(%d, %d, %d, %d) = %d, want %d", c.name, c.total, c.page, c.per, c.got, got, c.want)
		}
	}
}
