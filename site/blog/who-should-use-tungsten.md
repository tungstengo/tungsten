---
date: 2026-12-24
topics: Laravel, Go, Admin panel
search-title: Laravel Go admin panel: who should use Tungsten?
description: Who the Tungsten admin panel for Laravel for Go suits today, who should wait or pick something else, and five questions that settle it.
image: who-should-use
image-alt: Two columns. Look elsewhere, or wait: not on Laravel for Go, no room for breaking changes, needs a plugin marketplace. Use it: new app on Laravel for Go, a team with different rights, one file to deploy
caption: The short version.
lead: I make it, so I will start with the people who should not use it.
---

# Who Should Use Tungsten, and Who Should Wait

Ask the maker of a tool who should use it, and you will hear "everyone". I make [Tungsten](https://github.com/tungstengo/tungsten), so I will start at the other end.

Tungsten is an open-source admin panel for Laravel for Go. You describe a model in a Go type and get its screens at `/admin`. This is one:

```go
type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta {
    return admin.Meta{Slug: "companies", Label: "Companies"}
}

func (Companies) Table() []column.Column {
    return []column.Column{
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Toggle("published"),
        column.Date("created_at").Since().Sortable(),
    }
}

func (Companies) Form() []field.Field {
    return []field.Field{
        field.Text("name").Required().Max(160),
        field.BelongsTo("category_id", "categories").Required(),
        field.Toggle("published"),
    }
}
```

That is a list with search and sorting, a form that checks its input, and a page for each record.

## Do not use it if

**Your app is not on Laravel for Go.** The panel lives inside the app and uses its database layer, its sessions and its users. There is no version for other Go frameworks, and none for Laravel PHP. If you are on PHP and need a panel, use [Filament](https://filamentphp.com). It is mature and has hundreds of plugins. Moving an app to another language to get a different admin panel is a bad trade.

**You have no room for breaking changes.** Tungsten is in public alpha, and Laravel for Go itself is in beta. Since 11 December there have been 43 alphas, and 15 of them asked something of at least some apps. One moved them to a newer Laravel for Go. Another asked for a changed line in a file of their own, to close a security hole. The [changelog](../../changelog/) marks those releases and says what to do. Version 0.1 is planned for early January 2027, together with the stable Laravel for Go. If your project can wait for it, wait.

**You count on finding a plugin for everything.** There are seven official ones and a way to write your own. There is no marketplace, and no kanban board either. [Versions and limits](../../docs/versions/) lists what else to know before you build on it.

**You want the pages your customers see.** Tungsten draws screens for the people who run the business. The shop, the landing page and the customer's account are yours to build.

**You only build on projects with a team behind them.** It is true that I make Tungsten alone for now. It is also true that I am obsessive about it, and I would put what comes out beside the work of a small team. Read two weeks of the [changelog](../../changelog/) and judge for yourself. You do not have to take my word for the quality either: what I push is tested on SQLite, PostgreSQL and MySQL, and every night the panel is tried against the newest Laravel for Go. And it is MIT licensed, so what you build on it stays yours.

## Use it if

**You are starting an app on Laravel for Go, and somebody has to run it.** Products, orders, users, the one setting that marketing changes every week. The installer writes a first screen for each model you have, and leaves the files that are already there alone.

**Several people with different rights will share the panel.** This is where a panel of your own needs the most care. Here a resource says which records a user may see:

```go
func (Companies) Query(r *web.Request, q *model.Builder[models.Company]) *model.Builder[models.Company] {
    u := auth.User[models.User](r)
    if u.IsAdmin {
        return q
    }
    return q.WhereEq("owner_id", u.ID)
}
```

The panel asks it for the list, and also for the counts, the search, the export, the pickers in other forms, and a record opened by its address. A column hidden from some users is gone from the form, the export and the activity log as well. [Security](../../docs/security/) has the whole list.

**You like to deploy one file.** The interface is built into the Go package, so `go build` gives you one program with the panel inside it. The server needs no Node, no PHP and no asset step.

**Not everyone who works there reads English.** Each user picks one of seven languages, Arabic from right to left among them, and [your own labels](../../docs/languages/) follow from a JSON file. English and Turkish are written by the panel's authors. The other five are machine translations that native speakers have yet to review.

**An AI agent writes part of your code.** The installer gives it the panel's rules on one page, and the app refuses to start when a screen is wrong, with a message that says how to fix it. I wrote more about that in [the other post](../ai-or-ready-made-admin-panel/).

## If you come from Filament

You know most of this already: a resource with a table, a form, filters and actions, and rules for who may do what. The ecosystem is much smaller, and the code is Go. There is [a page](../../docs/coming-from-filament/) that shows each Filament piece beside its counterpart here.

## What trying it costs

You can look before you install anything. [A car dealership's panel](https://demo.tungstengo.com/admin) and [a hotel group's](https://hotel.tungstengo.com) are open to everyone, with the accounts on the page, and start over every hour.

In an app of your own, preferably on a branch, it is this:

```sh
go get github.com/tungstengo/tungsten/admin@latest
go run github.com/tungstengo/tungsten/admin/cmd/install
go run . migrate
go run . admin:make-user
go run . serve
```

If your computer has no PostgreSQL, add `--sqlite` to the second line. Then open `/admin`.

Leaving matters as much as starting. Your models, migrations and tables stay ordinary Laravel for Go. The screens are files in one folder, `panel/`, and the panel keeps its own data in tables that start with `admin_`. Three features do put your data there: settings pages, shared tags and the media library. If you want an easy way out, keep tags and files in columns of your own, which the panel supports too.

## Five questions

1. Is your app on Laravel for Go, or about to be?
2. Is there something in it that people have to look after, such as products, orders or users?
3. Can you read the changelog before you upgrade, while it is in alpha?
4. Is what you need for your first version in the docs today?
5. Would you like a say in what comes next, while the API can still change?

If the first four are a yes, try it. A no to the first means this is not your tool. A no to the second means you may not need a panel yet. A no to the third or the fourth means not yet, and 0.1 is a good time to look again.

The fifth is not a condition, it is an invitation. What people tell me now can still shape the panel, so if something is missing or does not fit, [tell me](https://github.com/tungstengo/tungsten/discussions). That helps me more than a star does.
