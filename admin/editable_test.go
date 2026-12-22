package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// QuickProducts edits names and prices in the table.
type QuickProducts struct{ Products }

func (QuickProducts) Table() []column.Column {
	return []column.Column{column.Text("name").Editable(), column.Money("price").Currency("EUR").Editable(), column.Text("opens")}
}

func TestEditableCellSavesThroughTheForm(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{QuickProducts{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	client.PostJSON("/admin/api/r/products", map[string]any{"name": "Tea", "price": 350, "opens": "08:00"}).AssertCreated()

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.table.0.editable", true).
		AssertJSONPath("resources.0.table.1.editable", true).
		AssertJSONPath("resources.0.table.2.editable", false)

	// A cell sends its one field; the others stay as they are.
	client.PatchJSON("/admin/api/r/products/1", map[string]any{"price": 425}).AssertOK()
	client.AssertDatabaseHas("products", db.Values{"id": 1, "name": "Tea", "price": 425, "opens": "08:00"})

	// With the form's rules.
	client.PatchJSON("/admin/api/r/products/1", map[string]any{"name": ""}).AssertUnprocessable().AssertJSONPath("errors.name.0.rule", "required")
	client.PatchJSON("/admin/api/r/products/1", map[string]any{"price": -100}).AssertUnprocessable().AssertJSONPath("errors.price.0.rule", "min")
	client.AssertDatabaseHas("products", db.Values{"id": 1, "name": "Tea", "price": 425})
}

// HiddenPriceProducts edits prices in the table, but no one may see the
// price field.
type HiddenPriceProducts struct{ QuickProducts }

func (HiddenPriceProducts) Form() []field.Field {
	out := Products{}.Form()
	for i, f := range out {
		if def.Bridges.Field.(func(field.Field) def.Field)(f).Name == "price" {
			out[i] = f.VisibleTo(func(*web.Request) bool { return false })
		}
	}
	return out
}

func TestEditableCellNeedsAVisibleField(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{HiddenPriceProducts{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.table.0.editable", true).
		AssertJSONPath("resources.0.table.1.editable", false)
}
