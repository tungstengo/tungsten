package panel

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"shop/models"
)

var cityOptions = []string{"London", "Berlin", "Paris", "Madrid", "Amsterdam", "Vienna", "Prague", "Lisbon"}

type Customers struct{ admin.Base[models.Customer] }

func (Customers) Meta() admin.Meta {
	return admin.Meta{Slug: "customers", Label: "Customers", Singular: "customer", Icon: "users", Group: "Sales", DefaultSort: "-created_at", Search: []string{"email", "phone"}}
}

func (Customers) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable().Searchable(),
		column.Text("email").Label("Email"),
		column.Text("city").Label("City").Sortable(),
		column.Boolean("newsletter").Label("Newsletter"),
		column.Date("created_at").Label("Customer since").Since().Sortable(),
	}
}

func (Customers) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Name").Required().Max(120).Half(),
		field.Email("email").Label("Email").Required().Unique("customers", "email").Half(),
		field.Text("phone").Label("Phone").Max(30).Half(),
		field.Select("city").Label("City").Options(cityOptions).Required().Half(),
		field.Toggle("newsletter").Label("Receives the newsletter"),
	}
}

func (Customers) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("city").Label("City").Options(cityOptions),
		filter.Boolean("newsletter").Label("Newsletter"),
	}
}

func (Customers) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("orders", "customer_id").Label("Orders")}
}

// Can keeps customers' records: nobody deletes a customer who has orders,
// so nobody deletes one here.
func (Customers) Can(_ *web.Request, op admin.Op, _ *models.Customer) error {
	if op == admin.OpDelete || op == admin.OpForceDelete {
		return auth.Deny("Customers stay on file with their orders.")
	}
	return nil
}

type Coupons struct{ admin.Base[models.Coupon] }

func (Coupons) Meta() admin.Meta {
	return admin.Meta{Slug: "coupons", Label: "Coupons", Singular: "coupon", Icon: "ticket", Group: "Sales", DefaultSort: "code"}
}

func (Coupons) Table() []column.Column {
	return []column.Column{
		column.Text("code").Label("Code").Sortable().Searchable(),
		column.Number("percent").Label("% off").Sortable(),
		column.Money("min_order").Label("Minimum order").Currency(currency),
		column.Date("valid_until").Label("Valid until").Sortable(),
		column.Toggle("active").Label("Active"),
	}
}

func (Coupons) Form() []field.Field {
	return []field.Field{
		field.Text("code").Label("Code").Required().Max(30).Regex(`^[A-Z0-9]+$`).Unique("coupons", "code").Help("Capitals and digits, e.g. WELCOME10."),
		field.Number("percent").Label("Discount (%)").Required().Min(1).Max(90).Half(),
		field.Money("min_order").Label("Minimum order").Currency(currency).Min(0).Half().Help("Leave empty for any order."),
		field.Date("valid_until").Label("Valid until").Half(),
		field.Toggle("active").Label("Active").Default(true),
	}
}

// Can leaves coupons, which give money away, to managers.
func (Coupons) Can(r *web.Request, op admin.Op, _ *models.Coupon) error {
	if op == admin.OpView || models.IsManager(r) {
		return nil
	}
	return auth.Deny("Only managers change coupons.")
}
