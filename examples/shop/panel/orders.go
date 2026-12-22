// Package panel is the shop's back office: one admin resource per table,
// the dashboard and the sales report.
package panel

import (
	"context"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"shop/models"
)

const currency = "EUR"

var orderStatuses = []field.Option{
	{Value: models.OrderPending, Label: "Pending payment"},
	{Value: models.OrderPaid, Label: "Paid"},
	{Value: models.OrderShipped, Label: "Shipped"},
	{Value: models.OrderDelivered, Label: "Delivered"},
	{Value: models.OrderCancelled, Label: "Cancelled"},
	{Value: models.OrderRefunded, Label: "Refunded"},
}

var paymentMethods = []field.Option{
	{Value: "card", Label: "Card"},
	{Value: "paypal", Label: "PayPal"},
	{Value: "bank_transfer", Label: "Bank transfer"},
}

// orderTones colour each status by what it means.
var orderTones = map[any]string{
	models.OrderPending: "warning", models.OrderPaid: "accent", models.OrderShipped: "positive",
	models.OrderDelivered: "neutral", models.OrderCancelled: "neutral", models.OrderRefunded: "danger",
}

// labels turns options into a Badge column's map.
func labels(options []field.Option) map[any]string {
	m := make(map[any]string, len(options))
	for _, o := range options {
		m[o.Value] = o.Label
	}
	return m
}

type Orders struct{ admin.Base[models.Order] }

func (Orders) Meta() admin.Meta {
	return admin.Meta{Slug: "orders", Label: "Orders", Singular: "order", Icon: "receipt", Group: "Sales", DefaultSort: "-placed_at", Search: []string{"number"}}
}

func (Orders) Table() []column.Column {
	return []column.Column{
		column.Text("number").Label("Order").Sortable().Searchable(),
		column.BelongsTo("customer_id", "customers").Label("Customer"),
		column.Badge("status").Label("Status").Map(labels(orderStatuses)).Tones(orderTones),
		column.Money("total").Label("Total").Currency(currency).Sortable().Sum().Avg(),
		column.Badge("payment_method").Label("Payment").Map(labels(paymentMethods)).HiddenByDefault(),
		column.Text("coupon").Label("Coupon").HiddenByDefault(),
		column.Date("placed_at").Label("Placed").Since().Sortable(),
	}
}

func (Orders) Detail() []column.Column {
	return []column.Column{
		column.Section("Order").Columns(3),
		column.Text("number").Label("Order"),
		column.BelongsTo("customer_id", "customers").Label("Customer"),
		column.Badge("status").Label("Status").Map(labels(orderStatuses)).Tones(orderTones),
		column.Money("total").Label("Total").Currency(currency),
		column.Badge("payment_method").Label("Payment").Map(labels(paymentMethods)),
		column.Text("coupon").Label("Coupon"),
		column.Date("placed_at").Label("Placed"),
		column.Date("shipped_at").Label("Shipped"),
		column.Section("Delivery"),
		column.KeyValue("address").Label("Address"),
		column.Text("notes").Label("Notes"),
	}
}

// Form edits what staff change after checkout: the status, the address
// and notes. Totals and lines come from the checkout and stay as placed.
func (Orders) Form() []field.Field {
	return []field.Field{
		field.Select("status").Label("Status").Options(orderStatuses).Required(),
		field.KeyValue("address").Label("Delivery address").Keys("Street", "City", "Postcode").Labels("Line", "Value").MaxItems(6),
		field.Textarea("notes").Label("Notes").Max(1000).Help("Only staff see these."),
	}
}

func (Orders) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("to_ship", "To ship").Where("status", models.OrderPaid),
		admin.NewTab("pending", "Awaiting payment").Where("status", models.OrderPending),
		admin.NewTab("shipped", "Shipped").Where("status", models.OrderShipped),
		admin.NewTab("refunded", "Refunded").Where("status", models.OrderRefunded),
	}
}

func (Orders) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status").Label("Status").Options(orderStatuses),
		filter.Select("payment_method").Label("Payment").Options(paymentMethods),
		filter.DateRange("placed_at").Label("Placed"),
		filter.BelongsTo("customer_id", "customers").Label("Customer"),
	}
}

func (Orders) Actions() []action.Action {
	return []action.Action{
		action.Bulk("ship", "Mark as shipped").AlsoRow().Confirm("Mark the selected orders as shipped?").Handle(shipOrders),
		action.Row("refund", "Refund").Destructive().Confirm("Refund this order and put its items back in stock?").Handle(refundOrders),
	}
}

func (Orders) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("order_items", "order_id").Label("Items")}
}

// Can keeps orders to what a shop allows: they come from the checkout and
// are cancelled or refunded, never deleted; only paid orders ship, and
// only managers refund.
func (Orders) Can(r *web.Request, op admin.Op, o *models.Order) error {
	switch op {
	case admin.OpView, admin.OpUpdate, admin.OpExport:
		return nil
	case admin.OpCreate:
		return auth.Deny("Orders come from the shop's checkout.")
	case admin.OpAction:
		if o == nil {
			return nil
		}
		switch admin.ActionName(r) {
		case "ship":
			if o.Status != models.OrderPaid {
				return auth.Deny(fmt.Sprintf("Order %s is not paid, or already shipped.", o.Number))
			}
			return nil
		case "refund":
			if !models.IsManager(r) {
				return auth.Deny("Only managers refund orders.")
			}
			if o.Status != models.OrderPaid && o.Status != models.OrderShipped && o.Status != models.OrderDelivered {
				return auth.Deny(fmt.Sprintf("Order %s has not been paid.", o.Number))
			}
			return nil
		}
	}
	return auth.Deny("Cancel or refund an order instead.")
}

func shipOrders(r *web.Request, in action.Input) (action.Result, error) {
	n, err := model.Query[models.Order]().WhereIn("id", in.IDs).WhereEq("status", models.OrderPaid).
		Update(r, db.Values{"status": models.OrderShipped, "shipped_at": time.Now()})
	return action.Message("%d %s marked as shipped.", n, plural(n, "order", "orders")), err
}

// refundOrders marks the orders refunded and puts their items back on the
// shelf, all or nothing.
func refundOrders(r *web.Request, in action.Input) (action.Result, error) {
	err := db.Transaction(r, func(ctx context.Context) error {
		items, err := model.Query[models.OrderItem]().WhereIn("order_id", in.IDs).Get(ctx)
		if err != nil {
			return err
		}
		for _, it := range items {
			p, err := model.Find[models.Product](ctx, it.ProductID)
			if err != nil {
				return err
			}
			if _, err := model.Query[models.Product]().WhereEq("id", p.ID).Update(ctx, db.Values{"stock": p.Stock + it.Quantity}); err != nil {
				return err
			}
		}
		_, err = model.Query[models.Order]().WhereIn("id", in.IDs).Update(ctx, db.Values{"status": models.OrderRefunded})
		return err
	})
	if err != nil {
		return action.Result{}, err
	}
	return action.Message("Refunded; the items are back in stock."), nil
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// OrderItems are the lines of every order; an order's page lists its own.
type OrderItems struct{ admin.Base[models.OrderItem] }

func (OrderItems) Meta() admin.Meta {
	return admin.Meta{Slug: "order_items", Label: "Order lines", Singular: "order line", Icon: "list", Group: "Sales", DefaultSort: "-id"}
}

func (OrderItems) Table() []column.Column {
	return []column.Column{
		column.BelongsTo("order_id", "orders").Label("Order"),
		column.BelongsTo("product_id", "products").Label("Product"),
		column.Number("quantity").Label("Qty").Sum(),
		column.Money("unit_price").Label("Unit price").Currency(currency).VisibleTo(managers),
	}
}

func (OrderItems) Filters() []filter.Filter {
	return []filter.Filter{filter.BelongsTo("product_id", "products").Label("Product")}
}

// Listeners are the shop's reactions to writes made in the panel.
var Listeners = []laravel.Listener{laravel.Listen(tellManagersOfRefunds)}

// tellManagersOfRefunds puts every refund under the managers' bell, with
// who made it: admin.RecordChanged arrives after the refund commits.
func tellManagersOfRefunds(ctx context.Context, e admin.RecordChanged) error {
	if e.Resource != "orders" || e.Action != "refund" {
		return nil
	}
	o, err := model.Find[models.Order](ctx, e.RecordID)
	if err != nil {
		return err
	}
	managers, err := model.Query[models.User]().WhereEq("role", models.RoleManager).Get(ctx)
	if err != nil {
		return err
	}
	for _, m := range managers {
		n := admin.Notification{
			Title: fmt.Sprintf("Order %s was refunded", o.Number),
			Body:  fmt.Sprintf("%s refunded; its items are back in stock.", formatEUR(o.Total)),
			URL:   fmt.Sprintf("/admin/r/orders/%d", o.ID),
			Level: "warning",
		}
		if err := admin.Notify(ctx, m.ID, n); err != nil {
			return err
		}
	}
	return nil
}

// formatEUR writes cents as "€12.50" for notifications.
func formatEUR(cents int64) string {
	return fmt.Sprintf("€%d.%02d", cents/100, cents%100)
}
