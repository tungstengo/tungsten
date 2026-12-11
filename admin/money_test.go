package admin_test

import (
	"context"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// Product has a price in cents, an opening time and a list of features.
type Product struct {
	ID        int64
	Name      string
	Price     int64
	Opens     *string
	Features  *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func createProducts(ctx context.Context) error {
	return schema.Create(ctx, "products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.BigInteger("price")
		table.String("opens").Nullable()
		table.Text("features").Nullable()
		table.Timestamps()
	})
}

var features = []field.Option{{Value: "wifi", Label: "Wi-Fi"}, {Value: "parking", Label: "Parking"}, {Value: "terrace", Label: "Terrace"}}

type Products struct{ admin.Base[Product] }

func (Products) Meta() admin.Meta { return admin.Meta{Slug: "products", Import: true} }
func (Products) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.Money("price").Currency("eur").Sum(),
		column.Text("opens"),
		column.Tags("features").Map(map[any]string{"wifi": "Wi-Fi", "parking": "Parking", "terrace": "Terrace"}),
	}
}
func (Products) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.Money("price").Currency("EUR").Required().Min(0).Max(10000),
		field.Time("opens"),
		field.CheckboxList("features").Options(features).MaxItems(2),
	}
}

func newProductApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_products", Run: createProducts}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Products{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
}

func TestMoneyTimeAndCheckboxList(t *testing.T) {
	client := newProductApp(t)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.table.1.type", "money").
		AssertJSONPath("resources.0.table.1.currency", "EUR").
		AssertJSONPath("resources.0.form.1.currency", "EUR")

	// A number is minor units, as the form sends; text is an amount.
	client.PostJSON("/admin/api/r/products", map[string]any{"name": "Tea", "price": 1250, "opens": "9.30", "features": []any{"wifi", "terrace"}}).AssertCreated()
	client.AssertDatabaseHas("products", db.Values{"name": "Tea", "price": 1250, "opens": "09:30", "features": `["wifi","terrace"]`})
	for text, cents := range map[string]int{"12.5": 1250, "1,234.56": 123456, "1.234,56": 123456, "7,5": 750, "2.000": 200000, "0": 0} {
		client.PostJSON("/admin/api/r/products", map[string]any{"name": "P " + text, "price": text}).AssertCreated()
		client.AssertDatabaseHas("products", db.Values{"name": "P " + text, "price": cents})
	}

	bad := []struct {
		field, rule string
		value       any
	}{
		{"price", "integer", 12.5},    // minor units are whole
		{"price", "money", "12.3456"}, // EUR has two digits
		{"price", "money", "twelve"},
		{"price", "min", "-1"},
		{"price", "max", "10000.01"},
		{"opens", "time", "25:00"},
		{"features", "in", []any{"pool"}},
		{"features", "max_items", []any{"wifi", "parking", "terrace"}},
	}
	for _, b := range bad {
		body := map[string]any{"name": "Bad", "price": 100, b.field: b.value}
		client.PostJSON("/admin/api/r/products", body).AssertUnprocessable().AssertJSONPath("errors."+b.field+".0.rule", b.rule)
	}

	// The list's total is in minor units too; the export writes amounts and labels.
	client.GetJSON("/admin/api/r/products?search=").AssertOK().AssertJSONPath("summary.price.sum", float64(1250+1250+123456+123456+750+200000))
	csv := client.Get("/admin/api/r/products/export").AssertOK().Body
	if !strings.Contains(csv, "Tea,12.50,09:30,\"Wi-Fi, Terrace\"") || !strings.Contains(csv, "P 0,0.00,") {
		t.Fatalf("export:\n%s", csv)
	}
}

func TestImportReadsAmountsAndLabels(t *testing.T) {
	client := newProductApp(t)
	file := "name,price,opens,features\n" +
		"Tea,\"3,50\",8:00,\"Wi-Fi, parking\"\n"
	client.Upload("/admin/api/r/products/import", nil, csvFile(file)).AssertOK().AssertJSONPath("imported", 1)
	client.AssertDatabaseHas("products", db.Values{"name": "Tea", "price": 350, "opens": "08:00", "features": `["wifi","parking"]`})
}
