package lg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// Limit is how many attempts a span of time allows.
type Limit = rate.Limit

// PerMinute, PerHour and PerDay are limits of max attempts in that span.
func PerMinute(max int) Limit { return rate.PerMinute(max) }
func PerHour(max int) Limit   { return rate.PerHour(max) }
func PerDay(max int) Limit    { return rate.PerDay(max) }

// Address is who a limit counts r against: the client's IPv4 address, or the
// /64 network of an IPv6 one. A single connection has that whole network and
// may send each request from a new address in it. Laravel for Go has it as
// Request.IPNetwork from v0.5.0; the panel still runs on v0.4.
func Address(r *web.Request) string { return network(r.IP()) }

func network(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if addr = addr.Unmap(); addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr, 64).Masked().String()
}

// Take counts one attempt of key, or answers how many whole seconds it must
// wait and counts nothing. Looking and counting are one step, so of many
// requests sent together only as many pass as limit allows. A guess takes
// its attempt before it is checked; a right one gives them back with Clear.
func Take(ctx context.Context, key string, limit Limit) (wait int, err error) {
	if _, err := rate.Attempt(ctx, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return int(tooMany.RetryAfter.Seconds() + 0.999), nil
		}
		return 0, err
	}
	return 0, nil
}

// Left is how many attempts key has left under limit now.
func Left(ctx context.Context, key string, limit Limit) (int, error) {
	q, err := rate.Check(ctx, key, limit)
	if _, full := errors.AsType[*rate.TooManyAttemptsError](err); full {
		return 0, nil
	}
	return q.Remaining, err
}

// GiveBack returns one attempt that Take counted for key under limit, as if
// it had not been made. A count that the right answer may not clear, as
// it is shared with other guesses, takes its attempt before the check and
// gives it back afterwards: requests sent together cannot all pass a look
// and be counted later.
//
// Laravel for Go's rate package can count and clear but not give back, so
// this changes its count in the cache as it stores it: per key, a bucket
// per span, each holding the time it is full again, which every attempt
// moves one interval later. A test in this package takes and gives back
// through the framework, so a change to that format fails there.
func GiveBack(ctx context.Context, key string, limit Limit) error {
	span, interval, err := spanOf(limit)
	if err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(key))
	stored := "rate_limit:" + hex.EncodeToString(hash[:16])
	for range 100 {
		buckets, found, err := cache.Get[[]rateBucket](ctx, stored)
		if err != nil || !found {
			return err
		}
		now := date.Now(ctx).UnixNano()
		changed := make([]rateBucket, 0, len(buckets))
		latest := now
		for _, b := range buckets {
			if b.Span == span.Milliseconds() {
				b.Full -= int64(interval)
			}
			if b.Full > now {
				changed = append(changed, b)
				latest = max(latest, b.Full)
			}
		}
		var swapped bool
		if len(changed) == 0 {
			// Nothing counted is the same as no buckets; a swap needs a
			// lifetime, so keep an empty list for a moment.
			swapped, err = cache.CompareAndSwap(ctx, stored, buckets, changed, time.Millisecond)
		} else {
			swapped, err = cache.CompareAndSwap(ctx, stored, buckets, changed, time.Duration(latest-now))
		}
		if err != nil || swapped {
			return err
		}
	}
	return fmt.Errorf("admin: the count %s kept changing while one attempt was given back", key)
}

// rateBucket is how the rate package stores one span of a key's count.
type rateBucket struct {
	Span int64 `json:"span"`
	Full int64 `json:"full"`
}

// spanOf reads a limit's span and the time it takes to give one attempt
// back from its "max/span" string, the only way the rate package shows it.
func spanOf(limit Limit) (span, interval time.Duration, err error) {
	most, spanText, ok := strings.Cut(limit.String(), "/")
	n, nErr := strconv.Atoi(most)
	span, spanErr := time.ParseDuration(spanText)
	if !ok || nErr != nil || spanErr != nil || n < 1 {
		return 0, 0, fmt.Errorf("admin: cannot read the rate limit %q", limit.String())
	}
	return span, max(span/time.Duration(n), 1), nil
}

// Hit counts one attempt of key under limit.
func Hit(ctx context.Context, key string, limit Limit) error { return rate.Hit(ctx, key, limit) }

// Clear forgets key's attempts.
func Clear(ctx context.Context, key string) error { return rate.Clear(ctx, key) }

// Throttle counts one attempt of key and fails past limit with an error
// that web.Fail answers as 429 with Retry-After.
func Throttle(ctx context.Context, key string, limit Limit) error {
	_, err := rate.Attempt(ctx, key, limit)
	return err
}
