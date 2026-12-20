# Quick start: a complete CRUD

One page, top to bottom, for a `products` table: the migration, the model, the resource, who may do what, and tests. Every file below is whole, so you can copy it as it is, or give this page to your AI agent and ask it to build the same for your own table.

It starts from an app with the panel installed and you signed in: see [Installation](../installation/). Laravel for Go has no `make:model`, so the model and its factory are written by hand; the migration and the resource come from commands.

## 1. The table

```sh
laravel make:migration create_products_table
```

The command writes the file and adds it to `database/migrations/migrations.go`. Fill in the columns:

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

Money is an integer of cents, never a float: the panel refuses to start on a float `Money` field.

## 2. The model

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

Fields map to columns in snake case (`CreatedAt` is `created_at`). A nullable column is a pointer.

## 3. The resource

```sh
laravel admin:resource Product
```

The command reads the model and writes `panel/products.go` with its guesses. Here it is reviewed, with euros, rules and a `Can` method:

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

- `Table` is the list. Only `Sortable` columns sort and only `Searchable` columns are searched. See [Tables](../tables/).
- `Form` is create and edit. The panel writes only these columns and runs the rules on the server. See [Forms](../forms/).
- `Filters` are the chips above the list. See [Filters and tabs](../filters-and-tabs/).
- `Can` is what Laravel calls a policy. Write it as an allow list that ends in a refusal, as here, so an operation a later release adds stays denied until you decide. The message of an `auth.Deny` is shown to the user. See [Resources](../resources/#can-what-a-user-may-do).

## 4. Register it

In `panel/panel.go`, add it to the panel's resources:

```go
c.Resources = []admin.Resource{Users{}, Products{}}
```

Then run the migration, let the panel check itself, and start the app again:

```sh
go run . migrate
go run . admin:doctor
go run . serve        # stop the one already running first (Ctrl+C)
```

Go compiles the app when it starts, so a server that was running before you added `Products` does not have it: stop it and start it again after every change to Go code (`laravel dev` does that for you). `admin:doctor` says whether the panel's migrations have run and every resource matches its table. Open `/admin/r/products`: the list with search, sorting and filters, the form with its checks, the record page, delete, and export all work.

## 5. Tests

A factory makes products for the tests:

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

The tests talk to the panel's JSON API, the one its screens use, so they need no browser:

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

```sh
go test ./...
```

A request sends a Money field as an amount in a string (`"12.50"`) or as cents in a number (`1250`).

## Where to go next

- [Actions](../actions/): buttons that do something to one record or many, such as "Publish".
- [Detail pages and relations](../detail-and-relations/): what the record page shows, and related records under it.
- [Roles](../roles/): who may do what, set in the panel instead of in code.
- [Your first resource](../first-resource/): the same parts explained one at a time.
