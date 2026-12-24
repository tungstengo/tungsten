---
date: 2026-12-24
topics: AI, Go, Security
search-title: AI can write an admin panel. Why use a ready-made one?
description: An AI agent can write you an admin panel in one sitting. What a wrong line in my own installer says about who finds the next bug and who fixes it.
image: ai-or-ready-made
image-alt: The addresses mark@shop.example and mark@ſhop.example, the second with a long s. EqualFold says they are the same, the equals sign says they are not
caption: The second address is not Mark's.
lead: The first version is no longer the expensive part. One wrong line of mine shows what is.
---

# AI Can Write You an Admin Panel. Why Use a Ready-Made One?

Ask an AI agent for an admin panel and you will get one: a list, a form, a sign-in page, all in one sitting. So why would anyone still install a ready-made one?

I make one, so weigh what I say accordingly. It is called [Tungsten](https://github.com/tungstengo/tungsten), and it is an open-source panel for Laravel for Go. It is in public alpha, and Laravel for Go is in beta. Instead of praising it, I will start with a line in it that was wrong.

## One line that looked right

When you install Tungsten, it writes a rule into your app that says who may open the panel: signed-in users whose email is on a list. The rule ignored capital and small letters, because people type their address both ways. This is that comparison in a program of its own:

```go
package main

import (
	"fmt"
	"slices"
	"strings"
)

func main() {
	admins := []string{"mark@shop.example"}

	allowed := func(email string) bool {
		return slices.ContainsFunc(admins, func(a string) bool {
			return strings.EqualFold(a, email)
		})
	}

	for _, email := range []string{
		"Mark@shop.example",
		"mark@\u017Fhop.example", // the long s
		"eve@shop.example",
	} {
		fmt.Printf("%-20s %t\n", email, allowed(email))
	}
}
```

It prints:

```
Mark@shop.example    true
mark@ſhop.example    true
eve@shop.example     false
```

The second address is not Mark's. `EqualFold` compares by the rules of Unicode, and there `ſ`, the long s of old books, is a form of `s`. It does what its documentation says. It is the wrong tool for the question "is this the same account?"

In an app where anyone may sign up, a stranger could make an address that passed for an admin's. The line was in the installer from the first alpha to the forty-first. It compiles, and `go vet` has nothing to say about it. A test with `Mark@` and `mark@` would have been green. A security review before version 0.1 found it, and the fix is shorter than the bug:

```go
slices.Contains(emails, u.Email)
```

Would an AI agent write the first version? It might. It reads well, and people write it too. Would an agent find the mistake? It might do that as well, if you asked it to look for two different addresses that count as one. Somebody has to think of the question first.

## Where the fix goes

The same review found other holes. Those were in the panel and its plugins, so each was fixed once, and every app gets the fix with its next update.

This line was different. The installer had written it into `panel/panel.go`, a file in the app's own repository, where an update cannot reach it. So the release notes [begin with something an app must do itself](../../docs/upgrading/#your-app-s-own-access-rule), and an app whose owner does not read them keeps the old line.

For me that is the real difference between code you install and code you generate. A bug in installed code is fixed in one place and arrives with an update. A bug in generated code stays in your repository until somebody reads that line again and sees it. An admin panel written by an agent consists of such lines from top to bottom.

## What nobody puts in a prompt

None of the things below is hard to write. An agent will do each of them well once you ask for it. The hard part is knowing that you have to ask. All of them come from the panel's code and changelog:

- **Whose day is it?** A filter for 22 December has to know in which time zone. Mine counted days in UTC and [filed a record under the day before](../date-filter-timezone-bug/).
- **What is one visitor?** A limit of five passwords a minute for each address stops nobody on IPv6, where [one connection has 18 quintillion addresses](../ipv6-rate-limiter-go/).
- **Where else does a hidden value show?** Take the purchase price off the list, and it may still be in the edit form, the export, the activity log, or in a filter that answers "over 100?" with yes.
- **What if two people edit one record?** The second save quietly undoes the first, unless the form remembers which version it was opened on.
- **What does a spreadsheet do with your export?** A cell that starts with `=` is a formula. Checking the first character is not enough, because where the comma is the decimal mark, a semicolon inside a text can start a new cell.
- **What if a permission check has the wrong signature?** Then it is not a broken check, it is [no check at all](../go-optional-interface-never-called/).

Put these six into your prompt and your panel will be better for it. I mean that: take the list. Then there is the seventh, which I do not know yet either.

## What you have to read

The panel is about 23,000 lines of Go and 14,000 of TypeScript today, with 18,000 lines of tests beside them. A panel for one app needs less, so yours would be smaller. But whatever its size, looking after it would be your job, on top of the app itself. And writing it is no longer the slow part. Reading it is.

With a ready-made panel, a screen looks like this:

```go
func (Companies) Table() []column.Column {
    return []column.Column{
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Toggle("published"),
        column.Date("created_at").Since().Sortable(),
    }
}
```

An agent can write that too, and should. You can check it in a minute, because it says only what is yours: which columns, in which order, and what can be searched.

## We all get 24 hours

There is a human side to this too. Whatever we know and wherever we start from, each of us gets 24 hours a day. AI makes them go further, but it does not add one.

I spend mine on things like the long `s`. That comes naturally to me, because the security and the progress of this panel are what I care about. For another founder, the same hours would be wasted. Nobody books a room or buys a pair of shoes because the export handles a semicolon well. Those hours belong to the rooms and the shoes.

That is the trade a ready-made part offers. An hour I spend on a hole in the panel is an hour that nobody who uses it has to spend.

## Give the agent something to stand on

So for me the answer is not AI or ready-made. An agent does its best work where a mistake is loud, and that is something a ready-made part can offer.

In Go, a method that does not exist does not compile. In Tungsten, the app also refuses to start when a screen is wrong. Forget to register the categories that the companies refer to, and it stops with this, on one line:

```
admin: field category_id of "companies" names resource "categories", which is not
registered; add it to Config.Resources (or a plugin's), or fix the slug
```

That message is meant for people, and an agent can act on it just as well. What is left for you is the part that only you know. A request like this one, [from the docs](../../docs/ai-agents/), says it in two sentences:

> Editors see only the companies they own; admins see all of them. Test both.

## When I would let AI write all of it

- **It is for you alone.** A small tool on your own machine, where a mistake costs you a minute.
- **It will be thrown away.** A prototype to find out whether the idea is any good.
- **The screen is the product.** A map editor, a planner, a cutting room. No panel will guess that for you.
- **You fight the ready-made thing at every step.** Then it is the wrong one, and working around it costs more than it saves.

Ready-made has its price as well. You follow someone else's releases, and in an alpha the API still changes. A bug in it is in everybody's app on the same day.

## The question I would ask

"Can AI write this?" is no longer a useful question. It can. I would ask this instead:

**Who finds the next bug, and how does the fix get to me?**

For a chart that is slightly off, "I will notice" is a good answer. For the code that decides who gets in, I want it to be somebody's job. In Tungsten it is mine, and I am obsessive about it. The same question fits sign-in, payments, uploads and time zones. Let the agent write the part that only you can describe, and let it build on something that is looked after.
