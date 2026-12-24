---
date: 2026-12-23
topics: Laravel, Go, Tutorial
search-title: Laravel Go tutorial: build a tested admin panel
description: Build a products screen in Laravel for Go from an empty app: migration, model, admin panel, permissions and five tests, with every file in the post.
image: products-list
image-alt: A list of products in the Tungsten admin panel in dark mode, with prices, stock, filters and a search box
caption: A products screen in the panel. This app also has categories and prices in dollars.
lead: One table, one model, one screen, one rule about who may delete, and five tests. Every file you write is in this post.
---

# Laravel Go in Practice: From an Empty App to a Tested Admin Panel

If you know Laravel and wonder what the Go version feels like, a small CRUD is a good way to find out. It touches migrations, models, authorization, factories and tests, and at the end there is something to click on.

We will build a products screen: a list with search, sorting and filters, a form that checks its input, and a rule that a product still in stock cannot be deleted. (The code comes from my project's docs, and it was built, migrated and tested in a new app before it went in there.)

The admin panel is [Tungsten](https://github.com/tungstengo/tungsten), which I am building. It is open source and in public alpha, and Laravel for Go itself is in beta. Good enough to learn with, too early to promise you that nothing will change.

## What you need

Go 1.27 or later, Node.js and Git. `laravel new` uses Node for your app's own pages. The panel does not need it: its interface is already built and sits inside the Go package.

Then the Laravel CLI. On macOS and Linux:

```sh
curl -fsSL https://laravel.com/install.sh | sh
```

On Windows, in PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -c "irm https://laravel.com/install.ps1 | iex"
```

If you come from PHP, check one thing before you go on. Herd and the older Composer installer also have a command called `laravel`, and whichever comes first in your `PATH` wins. Open a new terminal and run `laravel --version`. The answer should start with `Laravel CLI`.

## A new app with a panel in it

```sh
laravel new store --go
cd store
go get github.com/tungstengo/tungsten/admin@latest
go run github.com/tungstengo/tungsten/admin/cmd/install --sqlite
```

A new app expects PostgreSQL on your computer. `--sqlite` moves it to a SQLite file instead, so there is nothing to install. Leave it off if you have PostgreSQL running.

The installer writes a `panel/` folder with a screen for each model it finds, which in a new app is the user, and registers the panel in `bootstrap/app.go`. It does not overwrite files that exist, and `--dry-run` shows what it would do.

Now the tables, an account for yourself, and the server:

```sh
go run . migrate
go run . admin:make-user
laravel dev
```

`admin:make-user` asks for a name, an email and a password. It also adds the email to `ADMIN_EMAILS` in `.env`, and that matters: with the list empty, the panel stays locked for everyone.

Open `http://127.0.0.1:8000/admin` and sign in. Leave `laravel dev` running. Go is compiled, so a running server knows nothing about code you add later, and `laravel dev` rebuilds and restarts the app when a `.go` file changes.

## The table

In a second terminal:

```sh
laravel make:migration create_products_table
```

This writes the file and also adds it to a list in `database/migrations/migrations.go`. The list is there because Go cannot look into a folder at run time and find your functions, as PHP can. Fill in the columns:

```go
// database/migrations/2026_12_19_151013_create_products_table.go
package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createProductsTable(ctx context.Context) error {
	return schema.Create(ctx, "products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("description").Nullable()
		table.BigInteger("price") // in cents: 1250 is €12.50
		table.Integer("stock").Default(0)
		table.Boolean("published").Default(false)
		table.Timestamps()
	})
}
```

The price is a whole number of cents. The panel insists on that: give a money field a float in the model and the app does not start.

## The model

There is no `make:model`, so this one is typed by hand. It is a plain struct:

```go
// models/product.go
package models

import "time"

type Product struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Price       int64     `json:"price"`
	Stock       int       `json:"stock"`
	Published   bool      `json:"published"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
```

Nothing to extend, no `$fillable`, no `$casts`. The struct's name gives the table, `products`, and `CreatedAt` is the column `created_at`.

The star on `Description` is the part to remember. The column can be `NULL`, and a Go string cannot: its empty value is `""`. A pointer can be `nil`, so nullable columns are pointers.

## The screen

```sh
laravel admin:resource Product
```

The command reads the struct and writes `panel/products.go`. It guesses from names and types. `price` is an integer with a telling name, so it becomes money, in US dollars. `description` becomes a text area, and an optional one because of that star. `published` becomes a switch in the form, a column in the list and a filter above it. `created_at` gets a date range filter, and the newest product comes first.

They are guesses, so read the file. I changed three things: the currency to euros, a lower limit of zero for price and stock, and the `Can` method at the end, which the command does not write for you.

```go
// panel/products.go
package panel

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"app/models"
)

type Products struct{ admin.Base[models.Product] }

func (Products) Meta() admin.Meta {
	return admin.Meta{
		Slug:        "products",
		Label:       "Products",
		Singular:    "product",
		Icon:        "package",
		DefaultSort: "-created_at",
	}
}

func (Products) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Money("price").Currency("EUR").Sortable(),
		column.Number("stock").Sortable(),
		column.Boolean("published"),
		column.Date("created_at").Since().Sortable(),
	}
}

func (Products) Form() []field.Field {
	return []field.Field{
		field.Text("name").Max(255).Required(),
		field.Textarea("description"),
		field.Money("price").Currency("EUR").Min(0).Required(),
		field.Number("stock").Min(0).Required(),
		field.Toggle("published"),
	}
}

func (Products) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Boolean("published"),
		filter.DateRange("created_at"),
	}
}

// Can says who may do what. Everyone the panel lets in may list, export,
// create and edit products; a product still in stock cannot be deleted.
// Anything else (an operation a later release adds) is refused.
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

If you have used Filament or Nova, the shape will look familiar: one class, here one type, that describes the list, the form and the filters. (The imports start with `app/` because every new Laravel for Go app is a module called `app`, whatever you named the folder.)

`Can` is what Laravel calls a policy. Three details in it are worth a look:

- **It ends in a refusal.** The operations you allow are listed, and everything else is denied. If a later version of the panel adds an operation, it stays closed until you decide.
- **`p` can be nil.** The panel also asks about products in general, before there is one: may this user see the list at all, or create a product? That is why the stock check starts with `p != nil`.
- **The message is for the user.** The text in `auth.Deny` is shown to the person who pressed Delete.

Without a `Can`, everyone the panel lets in may do everything with products, unless you use the panel's roles. The same happens if you write one with a slightly wrong signature, or would, if the panel did not refuse to start. I wrote about that [in another post](../go-optional-interface-never-called/).

## Plug it in

In `panel/panel.go`, add the new screen to the list:

```go
c.Resources = []admin.Resource{Users{}, Products{}}
```

Then create the table and let the panel check itself:

```sh
go run . migrate
go run . admin:doctor
```

`admin:doctor` says whether the panel's own tables are there and whether each screen matches its table in the database. It is the first thing to run when something looks off.

Reload the panel, and Products is in the menu. Add one, search for it, then try to delete it while it has stock.

![The edit form of a product, with name, category, price, stock, description and a published switch](/static/img/blog/product-form.webp)

This is the form of the demo app, which has a category too. The optional field is the one with the pointer.

## Five tests

First a factory, so that a test only has to mention what it cares about:

```go
// database/factories/product.go
package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Product = factory.New(func(fake *factory.Faker) models.Product {
	return models.Product{
		Name:      fake.Unique().Word(),
		Price:     1250,
		Stock:     10,
		Published: true,
	}
})
```

The tests need no browser. The panel's screens talk to a JSON API, and the tests use the same one. Everything below goes into one file. It starts with a helper that signs in as someone the panel lets in:

```go
// tests/feature/admin_products_test.go
package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// signedInAdmin is a test client signed in as someone the panel lets in:
// panel/panel.go admits the emails in ADMIN_EMAILS.
func signedInAdmin(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := tests.New(t, laraveltest.Env(map[string]string{"ADMIN_EMAILS": "admin@example.com"}))
	admin := client.Create(factories.User, func(u *models.User) { u.Email = "admin@example.com" })
	return client.ActingAs(&admin)
}
```

Then the list, a new product, and the form's rules:

```go
func TestProductsCanBeListedAndSearched(t *testing.T) {
	client := signedInAdmin(t)
	client.Create(factories.Product, func(p *models.Product) { p.Name = "Blue mug" })
	client.Create(factories.Product, func(p *models.Product) { p.Name = "Teapot" })

	client.GetJSON("/admin/api/r/products?search=mug").AssertOK().
		AssertJSONPath("total", 1).
		AssertJSONPath("data.0.name", "Blue mug")
}

func TestAProductCanBeCreated(t *testing.T) {
	client := signedInAdmin(t)

	client.PostJSON("/admin/api/r/products", map[string]any{
		"name": "Teapot", "price": "12.50", "stock": 4, "published": true,
	}).AssertCreated()

	client.AssertDatabaseHas("products", db.Values{"name": "Teapot", "price": 1250, "stock": 4})
}

func TestTheFormChecksItsRules(t *testing.T) {
	client := signedInAdmin(t)

	client.PostJSON("/admin/api/r/products", map[string]any{"name": "", "price": "-1", "stock": 1}).
		AssertUnprocessable().
		AssertJSONPath("errors.name.0.rule", "required").
		AssertJSONPath("errors.price.0.rule", "min")
}
```

Look at the price in the second test. It goes in as the text `"12.50"`, the way a person types it, and arrives in the database as `1250`. No float on the way.

The last two are about what must not happen:

```go
func TestAProductInStockIsNotDeleted(t *testing.T) {
	client := signedInAdmin(t)
	stocked := client.Create(factories.Product, func(p *models.Product) { p.Stock = 3 })
	sold := client.Create(factories.Product, func(p *models.Product) { p.Stock = 0 })

	client.DeleteJSON(fmt.Sprintf("/admin/api/r/products/%d", stocked.ID)).AssertForbidden()
	client.DeleteJSON(fmt.Sprintf("/admin/api/r/products/%d", sold.ID)).AssertSuccessful()
	client.AssertDatabaseCount("products", 1)
}

func TestOnlyAdminsGetIn(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"ADMIN_EMAILS": "admin@example.com"}))
	someone := client.Create(factories.User)

	client.ActingAs(&someone).GetJSON("/admin/api/r/products").AssertForbidden()
}
```

Run them:

```sh
go test ./...
```

Your development data is safe. With SQLite, each test client gets a new database in memory. With PostgreSQL, the tests run in databases of their own next to yours, such as `laravel_test_1`, so your database user needs permission to create them.

If you only keep one of the five, keep the one about stock. Change `p.Stock > 0` in `Can` to `p.Stock > 5` and think through what you would notice. The app builds and every screen looks the same. The only thing that tells you is this test, because its product has three left in stock.

## What you have now

You typed or changed six files: a migration, a model, a screen, one line in `panel.go`, a factory and a test. `go build` turns the app into one binary with the panel inside.

This is the small version. The next things people ask for are a category on each product, a picture, and roles that can be set without touching the code. The panel has all three, and the [quick start](../../docs/quick-start/) in the docs has this same example with links to them.

Until 1.0, a release may still change how some of this is written. When one does, the [changelog](https://github.com/tungstengo/tungsten/blob/main/CHANGELOG.md) says what to write instead. If a step here does not work for you, tell me which one and what it said. In an alpha, that is the most useful thing you can send.
