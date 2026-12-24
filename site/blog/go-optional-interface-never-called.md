---
date: 2026-12-23
topics: Go, Interfaces, Reflection
search-title: Go optional interfaces: catch a method that never runs
description: A Go method with a slightly wrong signature never satisfies an optional interface, and nothing tells you. How to catch it when the app starts.
image: panel-list
image-alt: A list of companies in the Tungsten admin panel, with a search box, tabs, filters and a table
caption: The demo panel. Each screen like this is one Go type.
lead: Optional methods fail silently when the signature is off by one star. Here is how I made my admin panel refuse to start instead.
---

# This Go Permission Check Compiles. It Also Never Runs.

A small rule: a product that is still in stock may not be deleted.

```go
func (Products) CanDelete(p Product) error {
	if p.Stock > 0 {
		return errors.New("sell the stock first")
	}
	return nil
}
```

It compiles, `go vet` has nothing to say about it, and it is never called. (The code is real: the small programs were run on the Go Playground, and the rest comes from my project's repository.)

Here is the program around it:

```go
package main

import (
	"errors"
	"fmt"
)

type Product struct {
	Name  string
	Stock int
}

// deleteChecker is optional: a screen without it allows every delete.
type deleteChecker interface {
	CanDelete(p *Product) error
}

func tryDelete(screen any, p *Product) error {
	if c, ok := screen.(deleteChecker); ok {
		return c.CanDelete(p)
	}
	return nil
}

type Products struct{}

func (Products) CanDelete(p Product) error {
	if p.Stock > 0 {
		return errors.New("sell the stock first")
	}
	return nil
}

func main() {
	teapot := &Product{Name: "Teapot", Stock: 4}
	fmt.Println("refused because:", tryDelete(Products{}, teapot))
}
```

It prints:

```out
refused because: <nil>
```

Four teapots in stock, and the delete goes through.

The interface asks for `CanDelete(p *Product)`. The method takes a `Product`. One star is missing, so `Products` does not implement `deleteChecker`, the type assertion answers `false`, and the code moves on.

Go did nothing wrong here. With an ordinary interface you find out at once: you pass the value to a function that needs the interface, and the build fails. This interface is optional, so "does not implement it" is a normal answer. It is also the answer you get from an author who never wanted a check. The program cannot tell the two apart.

## Where I ran into this

I am building [Tungsten](https://github.com/tungstengo/tungsten), an open-source admin panel for Laravel for Go. Both are young: Tungsten is in public alpha, and Laravel for Go itself is in beta.

In the panel, each model gets a Go type that describes its screens. Two methods are required. The rest are optional, and one of them decides who may do what:

```go
func (Products) Can(r *web.Request, op admin.Op, p *models.Product) error {
	switch op {
	case admin.OpView, admin.OpExport, admin.OpCreate, admin.OpUpdate:
		return nil
	case admin.OpDelete:
		if p != nil && p.Stock > 0 {
			return auth.Deny("Sell or write off the stock first.")
		}
		return nil
	}
	return auth.Deny("Not allowed.")
}
```

If a type has no `Can`, the panel allows the operation, unless the app has turned on the role matrix and that refuses it first. This is less careless than it sounds: who gets into the panel at all is a separate rule, and the panel stays locked until the app writes one. But it means that a `Can` with the wrong signature is not a broken check. It is no check. Before I closed this gap, a `Can` that took the record by value was never called, and none of its rules held.

There is a second way to get there. Write the method with the right signature on a pointer receiver, `func (*Products) Can(...)`, then register the value `Products{}`. The method set of a value does not include pointer methods, so the assertion fails again, just as quietly.

What bothered me is how good this bug looks. The method is there, in the right file, with the right name and sensible logic. In a code review I would have nodded at it.

## The usual answer, and why it was not enough

Go developers know this line:

```go
var _ deleteChecker = Products{}
```

It turns the silence into a build error, and a good one:

```out
cannot use Products{} (value of struct type Products) as deleteChecker value
in variable declaration: Products does not implement deleteChecker
(wrong type for method CanDelete)
		have CanDelete(Product) error
		want CanDelete(*Product) error
```

When you own both the interface and the type, write that line. For a library it has a weakness: the person who needs it is the person who does not know they need it. Someone who got the signature wrong believes the method is fine. They will not add a line to prove it.

`go vet` does something close to what I wanted, but only for names it knows. Its `stdmethods` check looks for methods called `MarshalJSON`, `WriteTo` and the like whose signature is not the one the standard library expects. It cannot know about my `Can`.

## Ask a second question

The type assertion asks one question: does this value implement the interface? When the answer is no, there is a second question worth asking: does it have a method with that name anyway?

If it does, the author meant something by it, and the program should not go on.

```go
func checkScreen(screen any) error {
	if _, ok := screen.(deleteChecker); ok {
		return nil // the right method, and it will be called
	}
	t := reflect.TypeOf(screen)
	if m, ok := t.MethodByName("CanDelete"); ok {
		return fmt.Errorf("%s.CanDelete is %s, want CanDelete(*Product) error: it would never be called", t.String(), m.Type)
	}
	if t.Kind() != reflect.Pointer {
		if _, ok := reflect.PointerTo(t).MethodByName("CanDelete"); ok {
			return fmt.Errorf("%s.CanDelete has a pointer receiver, but the screen is registered as a value", t.String())
		}
	}
	return nil // no such method: the author did not ask for a check
}
```

Here is what it says about four screens: one with the missing star, one with a pointer receiver registered as a value, the same one registered as a pointer, and one with no check at all.

```out
main.Products: main.Products.CanDelete is func(main.Products, main.Product) error, want CanDelete(*Product) error: it would never be called
main.Orders: main.Orders.CanDelete has a pointer receiver, but the screen is registered as a value
*main.Orders: <nil>
main.Notes: <nil>
```

The first two are mistakes and are named as such. The last two are fine and pass. (`reflect` prints the receiver as the first parameter, which is why `main.Products` shows up in the first message. In the panel I leave it out.)

Tungsten does this for the eight optional methods a screen can have, once, when the app starts. With the star missing from `Can`, the app does not come up. It stops with this, on one line:

```out
admin: Products.Can is func(*web.Request, admin.Op, models.Product) error,
but the panel calls Can(r *web.Request, op admin.Op, record *models.Product) error;
with any other signature it is never called
```

I wanted three things in that message: what you wrote, what is expected, and what would have happened. The last part matters most. Without it, "wrong signature" sounds like a formality.

## What it costs, and what it misses

The check runs once per registered type at startup, not per request.

There is one side effect to know about. If you call `MethodByName` with a name that is not a constant, as the panel does when it loops over its list, the Go linker can no longer tell which methods you will look up. It then keeps the exported methods of the types in use, even the ones nothing calls, and the binary may grow. With a constant name, as in the example above, it can still tell.

And it does not catch everything:

- **A misspelled name.** `Cann` is a method the panel has never heard of. It says nothing.
- **A lowercase name.** `can` is not exported, so reflection does not find it.
- **Wrong logic.** A `Can` with a perfect signature may still allow what it should refuse.

For these you need a test, and it matters which one. A test that an allowed delete works would have passed all along, star or no star. The useful test is the refusal. This one is from the panel's quick start:

```go
func TestAProductInStockIsNotDeleted(t *testing.T) {
	client := signedInAdmin(t)
	stocked := client.Create(factories.Product, func(p *models.Product) { p.Stock = 3 })
	sold := client.Create(factories.Product, func(p *models.Product) { p.Stock = 0 })

	client.DeleteJSON(fmt.Sprintf("/admin/api/r/products/%d", stocked.ID)).AssertForbidden()
	client.DeleteJSON(fmt.Sprintf("/admin/api/r/products/%d", sold.ID)).AssertSuccessful()
	client.AssertDatabaseCount("products", 1)
}
```

## The rule I kept

Optional interfaces are a good tool, and I still use them all over the panel. I only changed how I treat the "no":

**If leaving a method out means "allow", then getting it wrong must not look the same as leaving it out.**

It is worth a look in your own code. Search for type assertions of the form `x.(someInterface)` with an `ok`, and ask what happens on `false`. If the answer is "we skip the check", someone will skip it by accident one day, with a method that looks perfectly fine.

The full version is in [`admin/methods.go`](https://github.com/tungstengo/tungsten/blob/main/admin/methods.go), in the first hundred lines or so, with [its tests](https://github.com/tungstengo/tungsten/blob/main/admin/methods_internal_test.go) next to it. If you see a case it misses, I would like to hear about it.
