---
date: 2026-12-23
topics: Go, Security, IPv6
search-title: IPv6 rate limiting in Go: count the /64 network
description: An IPv6 connection has 2^64 addresses, so a limit per address stops nobody. Count the /64 network, and count the try before checking the password.
image: ipv6-network
image-alt: An IPv6 address split in two: the first 64 bits name the network, the last 64 bits are free to change with every request
caption: Count the left half. The right half can be new for every request.
lead: Five wrong passwords a minute per address sounds strict, until every guess comes from a new address. Two bugs, two small fixes.
---

# My Rate Limiter Counted IPv6 Addresses. One Connection Has 18 Quintillion.

Five wrong passwords a minute, then wait. That was the first rule on the sign-in page of my admin panel, counted per email and address. On IPv4 it did what it should.

An IPv6 connection usually does not get one address. It gets a network of them, at least a `/64`, and a `/64` holds 2^64 addresses. That is a bit over 18 quintillion. A script can send every guess from a new one, and every new address starts at zero. The small programs were run on the Go Playground, and the rest comes from my project's repository.

Here is the whole bug in one program. It sends 1000 guesses, each from the next address in the same network, to a limiter that allows five:

```go
package main

import (
	"fmt"
	"net/netip"
)

const limit = 5 // passwords per client

// guess sends 1000 passwords, each from a new address of one network,
// and reports how many were really checked.
func guess(clientOf func(ip string) string) (checked int) {
	counts := map[string]int{}
	for i := range 1000 {
		client := clientOf(fmt.Sprintf("2001:db8:0:1::%x", i+1))
		if counts[client] >= limit {
			continue // told to wait
		}
		counts[client]++
		checked++
	}
	return checked
}

func address(ip string) string { return ip }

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

func main() {
	fmt.Println("counting addresses:", guess(address), "of 1000 checked")
	fmt.Println("counting networks: ", guess(network), "of 1000 checked")
}
```

```out
counting addresses: 1000 of 1000 checked
counting networks:  5 of 1000 checked
```

The limiter is the same in both lines. Only the answer to "who is this?" changed.

## What it opened, and what held

The panel is [Tungsten](https://github.com/tungstengo/tungsten), an open-source admin panel for Laravel for Go. Tungsten is in public alpha, and Laravel for Go is in beta. Its sign-in counts a try in several ways, and the first count that is full makes you wait:

- one email from one address: 5 a minute, for a person who mistypes
- one address, whatever the email: 20 wrong passwords a minute, for guesses spread over many accounts
- one account, whatever the address: 30 tries an hour, for guesses spread over many addresses

On IPv6 the first two counted single addresses, so one connection could walk around them. The third one held, because it does not care where a guess comes from. One account got at most 30 tries an hour, however many addresses they came from.

That still left a lot open. Thirty tries an hour at one account is little. Thirty tries an hour at every account you can name, from one connection, is what the second limit was there to stop. The limits on password reset links, exports and searches had the same hole.

I fixed it in the release of 22 December. If you use the panel, that is `v0.1.0-alpha.38` or later.

## The fix, and the line that is easy to forget

The fix is the `network` function from the program above. An IPv4 address stays as it is. An IPv6 address is cut down to its first 64 bits, so everything in one network shares one count.

The line to look at is `addr.Unmap()`. An IPv4 client can show up written as an IPv6 address, such as `::ffff:203.0.113.7`. Its first 64 bits are all zero, and that is true for every IPv4 address written this way. Here is what the function answers with that line and without it:

```out
address                without Unmap        with Unmap
::ffff:203.0.113.7     ::/64                203.0.113.7
::ffff:198.51.100.9    ::/64                198.51.100.9
2001:db8:0:1::1        2001:db8:0:1::/64    2001:db8:0:1::/64
2001:db8:0:2::1        2001:db8:0:2::/64    2001:db8:0:2::/64
```

Without it, every IPv4 visitor who arrives in that form becomes the same client. Five wrong passwords from anyone, and everyone waits. You would have replaced a limit that stops nobody with one that stops everybody.

If you are on Laravel for Go, you do not need the function at all. Version 0.5.0, released the same day, counts the network in its own limits and has `r.IPNetwork()` for yours.

## The other way around a limit: do not wait for the answer

Six days earlier I had fixed a different hole in the same limits, and this one had nothing to do with IPv6.

The code did three things in an order that reads well. Look whether the count is full. Check the password. If it was wrong, add one to the count.

Checking a password is slow, because password hashes are slow on purpose. So what happens when 40 requests arrive at the same moment? All 40 look before the first one has added anything.

```go
func lookThenCount(l *limiter) bool {
	if l.full() {
		return false
	}
	checkPassword()
	l.hit()
	return true
}

func countFirst(l *limiter) bool {
	if !l.take() {
		return false
	}
	checkPassword()
	return true
}
```

`take` looks and counts in one step, under one lock. With 40 tries at once and a limit of five:

```out
look, check, count: 40 of 40 checked
count, then check:  5 of 40 checked
```

A lock around each single step does not help the first version. `full` and `hit` are both locked in my test program. The gap is between them.

So count the try before you check it. When the password turns out to be right, give the try back.

## The one I left behind

That was on 16 December, and I left one count out. The 20 wrong passwords per address were still looked at first and added up afterwards. I even had a reason in a comment: clearing that count after a right password would also forgive all the wrong ones, so it could not work like the others. A second limit of 60 tries of any kind was meant to hold a burst.

And I had a test that agreed with me. It sent 150 guesses at once and failed when more than 60 got through. The docs said 20.

Four days later I fixed that one as well. The right password now gives back its own single try and leaves the rest of the count alone. The test today expects exactly 20.

I take that as the lesson of the whole thing, more than the IPv6 part. A test that allows what the code happens to do is a description, not a check. The number in the test should come from the promise.

## The tests

For the network, every request comes from a new address, and the neighbour next door must not be affected:

```go
func TestLoginThrottleCountsAnIPv6Network(t *testing.T) {
	client := newAuthApp(t).Freeze()
	right := map[string]any{"email": "admin@example.com", "password": "password"}
	for i := range 5 {
		fromNetwork(client, i).PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "nope"}).
			AssertJSONPath("errors.email.0.rule", "credentials")
	}
	fromNetwork(client, 5).PostJSON("/admin/api/login", right).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
	client.WithIP(nextNetwork).PostJSON("/admin/api/login", right).AssertOK()
}
```

The sixth try has the right password and is still told to wait. The same password from the next network gets in.

For the burst, the requests wait at a closed channel until all of them are ready, and then go together:

```go
start := make(chan struct{})
for i := range n {
	wg.Go(func() {
		<-start
		res := send(i)
		// count the answers that were not told to wait
	})
}
close(start)
wg.Wait()
```

The full versions are in [`address_test.go`](https://github.com/tungstengo/tungsten/blob/main/admin/address_test.go) and [`burst_test.go`](https://github.com/tungstengo/tungsten/blob/main/admin/burst_test.go).

## What this does not solve

- **Bigger networks.** Some connections get a `/56` or a `/48`. A `/56` has 256 networks of size `/64`, and a `/48` has 65,536. Counting by `/64` makes guessing much harder, not impossible, so keep a limit per account as well.
- **The limit per account has a price.** Anyone can fill it on purpose and lock the owner out. In the panel, a browser that has signed in to the account before may still try.
- **People who share a network share the count.** That was already so for an office behind one IPv4 address. It is a reason to count wrong passwords more strictly than right ones.
- **A proxy in front.** If your app sees the load balancer's address instead of the visitor's, all visitors are one client. If it believes any `X-Forwarded-For` header, every visitor can be anyone. Name the proxies you trust.

## Two questions for your own code

Search for the place where your limiter builds its key, and for the place where it counts.

If the key contains an IP address, ask what happens when the next request comes from the next address. If the count goes up after the slow part, ask what happens when 40 requests arrive together. Both take one small test to answer, and mine had been wrong on both.
