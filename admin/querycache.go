package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Counts and totals over a large table are the slow part of a list: a
// COUNT or SUM reads every matching row, where the page itself reads 25.
// Each panel keeps them for a short while, keyed by the query's own SQL and
// arguments (so every scope that narrowed it, the user's, the tenant's, a
// filter's, is part of the key).
//
// Every write request to the panel moves a write generation on once it has
// finished and committed, and notes that generation as its user's. A value
// remembers the generation its computation started at, and a user is only
// given values started after their own last write: nobody sees a count from
// before their own change. Someone else's write, like a write made outside
// the panel (a job, another app), shows within countTTL. Dropping every
// count on every write instead made each save cost every user a full
// COUNT: on a busy table of a million rows, that was most of the database's
// work.
//
// Requests that need the same value at once share one computation rather
// than each running the query.

const (
	countTTL        = 15 * time.Second
	countCacheLimit = 4096
)

type cachedValue struct {
	value      any
	until      time.Time
	generation uint64
}

// flight is a computation under way, which others may wait for.
type flight struct {
	done       chan struct{}
	generation uint64
	value      any
	err        error
	waiters    int // requests waiting for it, for tests
}

type countCache struct {
	sync.Mutex
	values     map[string]cachedValue
	flights    map[string]*flight
	generation uint64
	// wrote is each user's last write generation. When it grows past
	// countCacheLimit it is emptied and floor, which every user must see,
	// moves up to the current generation: no one's own write is forgotten.
	wrote map[string]uint64
	floor uint64
}

// land ends a flight, with c locked: who waits for it goes on.
func (c *countCache) land(key string, f *flight) {
	close(f.done)
	if c.flights[key] == f {
		delete(c.flights, key)
	}
}

func newCountCache() *countCache {
	return &countCache{values: map[string]cachedValue{}, flights: map[string]*flight{}, wrote: map[string]uint64{}}
}

// changed records a finished write by user: from now on that user is only
// given counts and totals computed after it.
func (c *countCache) changed(user string) {
	c.Lock()
	defer c.Unlock()
	c.generation++
	if _, ok := c.wrote[user]; !ok && len(c.wrote) >= countCacheLimit {
		c.wrote = map[string]uint64{}
		c.floor = c.generation
	}
	c.wrote[user] = c.generation
}

// needs is the oldest generation a value given to user may come from.
// The caller holds the lock.
func (c *countCache) needs(user string) uint64 {
	return max(c.floor, c.wrote[user])
}

type countCacheKey struct{}

type cacheUse struct {
	cache *countCache
	user  string
}

// withCountCache makes the panel's cache available to the request of user
// (auth.ID; "" for none).
func withCountCache(ctx context.Context, c *countCache, user string) context.Context {
	return context.WithValue(ctx, countCacheKey{}, cacheUse{c, user})
}

// remembered returns compute's value, from the panel's cache while it is
// fresh. Outside a panel request it just computes. A failed computation is
// not kept.
func remembered[V any](ctx context.Context, slug, kind, sql string, args []any, compute func() (V, error)) (V, error) {
	return rememberedFor(ctx, countTTL, true, slug, kind, sql, args, compute)
}

// rememberedFor is remembered with its own lifetime. With followWrites, the
// user's own writes to the panel's records make it out of date for them;
// without, it is kept until its lifetime ends.
func rememberedFor[V any](ctx context.Context, ttl time.Duration, followWrites bool, slug, kind, sql string, args []any, compute func() (V, error)) (V, error) {
	use, ok := ctx.Value(countCacheKey{}).(cacheUse)
	if !ok {
		return compute()
	}
	c := use.cache
	// The arguments go into the key as JSON: %v would print ["a b","c"]
	// and ["a","b c"] alike.
	argsKey, err := json.Marshal(args)
	if err != nil {
		argsKey = fmt.Appendf(nil, "%#v", args)
	}
	// The value's type is part of the key too, so two callers that share a
	// kind but keep different types never read each other's value.
	key := fmt.Sprintf("%s|%s|%T|%t|%s|%s", slug, kind, *new(V), followWrites, sql, argsKey)

	c.Lock()
	var needs uint64
	if followWrites {
		needs = c.needs(use.user)
	}
	if v, ok := c.values[key]; ok && time.Now().Before(v.until) && v.generation >= needs {
		if value, ok := v.value.(V); ok {
			c.Unlock()
			return value, nil
		}
	}
	if f, ok := c.flights[key]; ok && f.generation >= needs {
		f.waiters++
		c.Unlock()
		select {
		case <-f.done:
			if value, ok := f.value.(V); ok && f.err == nil {
				return value, nil
			}
			// The shared computation failed, perhaps only because its own
			// request ended: this request runs the query itself.
			return compute()
		case <-ctx.Done():
			var zero V
			return zero, ctx.Err()
		}
	}
	f := &flight{done: make(chan struct{}), generation: c.generation}
	c.flights[key] = f
	c.Unlock()

	// A computation that panics is over too: the requests that wait for it,
	// and the ones after it, compute for themselves.
	returned := false
	defer func() {
		if !returned {
			c.Lock()
			defer c.Unlock()
			c.land(key, f)
		}
	}()
	v, err := compute()
	returned = true

	c.Lock()
	defer c.Unlock()
	f.value, f.err = v, err
	c.land(key, f)
	if err != nil {
		return v, err
	}
	// A value started later may have been kept meanwhile; keep the newer.
	if old, ok := c.values[key]; ok && old.generation > f.generation && time.Now().Before(old.until) {
		return v, nil
	}
	if len(c.values) >= countCacheLimit {
		c.values = map[string]cachedValue{}
	}
	c.values[key] = cachedValue{value: v, until: time.Now().Add(ttl), generation: f.generation}
	return v, nil
}
