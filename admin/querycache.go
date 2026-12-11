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
// filter's, is part of the key), and by a write generation that every write
// request to the panel moves on once it has finished and committed: a user
// never sees a count from before their own change. A write made outside the
// panel (a job, another app) shows within countTTL.

const (
	countTTL        = 15 * time.Second
	countCacheLimit = 4096
)

type cachedValue struct {
	value any
	until time.Time
}

type countCache struct {
	sync.Mutex
	values     map[string]cachedValue
	generation uint64
}

func newCountCache() *countCache { return &countCache{values: map[string]cachedValue{}} }

// changed marks every count and total out of date.
func (c *countCache) changed() {
	c.Lock()
	c.generation++
	c.Unlock()
}

type countCacheKey struct{}

func withCountCache(ctx context.Context, c *countCache) context.Context {
	return context.WithValue(ctx, countCacheKey{}, c)
}

// remembered returns compute's value, from the panel's cache while it is
// fresh. Outside a panel request it just computes. A failed computation is
// not kept.
func remembered[V any](ctx context.Context, slug, kind, sql string, args []any, compute func() (V, error)) (V, error) {
	return rememberedFor(ctx, countTTL, true, slug, kind, sql, args, compute)
}

// rememberedFor is remembered with its own lifetime. With followWrites, a
// write to the panel's records forgets it; without, it is kept until its
// lifetime ends.
func rememberedFor[V any](ctx context.Context, ttl time.Duration, followWrites bool, slug, kind, sql string, args []any, compute func() (V, error)) (V, error) {
	c, ok := ctx.Value(countCacheKey{}).(*countCache)
	if !ok {
		return compute()
	}
	c.Lock()
	generation := c.generation
	if !followWrites {
		generation = 0
	}
	// The arguments go into the key as JSON: %v would print ["a b","c"]
	// and ["a","b c"] alike.
	argsKey, err := json.Marshal(args)
	if err != nil {
		argsKey = fmt.Appendf(nil, "%#v", args)
	}
	// The value's type is part of the key too, so two callers that share a
	// kind but keep different types never read each other's value.
	key := fmt.Sprintf("%s|%s|%T|%d|%s|%s", slug, kind, *new(V), generation, sql, argsKey)
	if v, ok := c.values[key]; ok && time.Now().Before(v.until) {
		if value, ok := v.value.(V); ok {
			c.Unlock()
			return value, nil
		}
	}
	c.Unlock()

	v, err := compute()
	if err != nil {
		return v, err
	}
	c.Lock()
	if len(c.values) >= countCacheLimit {
		c.values = map[string]cachedValue{}
	}
	c.values[key] = cachedValue{value: v, until: time.Now().Add(ttl)}
	c.Unlock()
	return v, nil
}
