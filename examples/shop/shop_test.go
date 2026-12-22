package main

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"shop/models"
)

// newShop is the whole app on the seeded shop, in memory.
func newShop(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, Options(),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_KEY": "base64:MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}),
		laraveltest.FakeDisk("public"), laraveltest.RefreshDatabase, laraveltest.SeedOnce())
}

func staff(t *testing.T, client *laraveltest.Client, role string) *laraveltest.Client {
	t.Helper()
	u, err := model.Query[models.User]().WhereEq("role", role).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return client.ActingAs(&u)
}

func orderWith(t *testing.T, client *laraveltest.Client, status string) models.Order {
	t.Helper()
	o, err := model.Query[models.Order]().WhereEq("status", status).OrderBy("id").First(client.Context())
	if err != nil {
		t.Fatalf("no %s order in the seed: %v", status, err)
	}
	return o
}

func TestSignedOutStaffAreSentToSignIn(t *testing.T) {
	newShop(t).Get("/admin").AssertRedirect("/admin/login?next=%2Fadmin")
}

func TestDashboardAndReport(t *testing.T) {
	manager := staff(t, newShop(t), models.RoleManager)
	manager.GetJSON("/admin/api/widgets").AssertOK().
		AssertJSONPath("widgets.0.label", "Revenue today").
		AssertJSONPath("widgets.0.currency", "EUR").
		AssertJSONPath("widgets.0.failed", false)
	manager.GetJSON("/admin/api/p/sales").AssertOK()
	manager.GetJSON("/admin/api/r/orders?tab=to_ship").AssertOK()
}

func TestOnlyPaidOrdersShip(t *testing.T) {
	client := newShop(t)
	clerk := staff(t, client, models.RoleClerk)

	paid := orderWith(t, client, models.OrderPaid)
	clerk.PostJSON("/admin/api/r/orders/actions/ship", map[string]any{"ids": []any{paid.ID}}).AssertOK()
	client.AssertDatabaseHas("orders", db.Values{"id": paid.ID, "status": models.OrderShipped})

	// An unpaid order, made from another paid one.
	pending := orderWith(t, client, models.OrderPaid)
	if _, err := model.Query[models.Order]().WhereEq("id", pending.ID).Update(client.Context(), db.Values{"status": models.OrderPending}); err != nil {
		t.Fatal(err)
	}
	clerk.PostJSON("/admin/api/r/orders/actions/ship", map[string]any{"ids": []any{pending.ID}}).AssertForbidden()
	client.AssertDatabaseHas("orders", db.Values{"id": pending.ID, "status": models.OrderPending})
}

func TestRefundRestocksAndTellsManagers(t *testing.T) {
	client := newShop(t)
	order := orderWith(t, client, models.OrderDelivered)
	items, err := model.Query[models.OrderItem]().WhereEq("order_id", order.ID).Get(client.Context())
	if err != nil || len(items) == 0 {
		t.Fatalf("order %s has no items: %v", order.Number, err)
	}
	before, err := model.Find[models.Product](client.Context(), items[0].ProductID)
	if err != nil {
		t.Fatal(err)
	}

	// Clerks may not refund; managers may.
	staff(t, client, models.RoleClerk).PostJSON("/admin/api/r/orders/actions/refund", map[string]any{"ids": []any{order.ID}}).AssertForbidden()
	manager := staff(t, client, models.RoleManager)
	manager.PostJSON("/admin/api/r/orders/actions/refund", map[string]any{"ids": []any{order.ID}}).AssertOK()

	client.AssertDatabaseHas("orders", db.Values{"id": order.ID, "status": models.OrderRefunded})
	var back int64
	for _, it := range items {
		if it.ProductID == before.ID {
			back += it.Quantity
		}
	}
	client.AssertDatabaseHas("products", db.Values{"id": before.ID, "stock": before.Stock + back})
	manager.GetJSON("/admin/api/notifications").AssertOK().AssertJSONPath("data.0.title", "Order "+order.Number+" was refunded")
}

func TestOrdersAreNeverDeletedOrMadeHere(t *testing.T) {
	client := newShop(t)
	manager := staff(t, client, models.RoleManager)
	order := orderWith(t, client, models.OrderPaid)
	manager.DeleteJSON("/admin/api/r/orders/" + itoa(order.ID)).AssertForbidden()
	manager.PostJSON("/admin/api/r/orders", map[string]any{"status": "paid"}).AssertForbidden()
	client.AssertDatabaseHas("orders", db.Values{"id": order.ID})
}

func TestClerksKeepStockButNotPrices(t *testing.T) {
	client := newShop(t)
	clerk := staff(t, client, models.RoleClerk)
	p, err := model.Query[models.Product]().OrderBy("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// The price is not the clerk's: not in the list, the form or the order lines.
	clerk.GetJSON("/admin/api/r/products").AssertOK().AssertJSONMissingPath("data.0.price")
	clerk.GetJSON("/admin/api/r/products/" + itoa(p.ID)).AssertOK().AssertJSONMissingPath("data.price")
	clerk.GetJSON("/admin/api/r/order_items").AssertOK().AssertJSONMissingPath("data.0.unit_price")
	clerk.PatchJSON("/admin/api/r/products/"+itoa(p.ID), map[string]any{"stock": 42, "price": 1}).AssertOK()
	client.AssertDatabaseHas("products", db.Values{"id": p.ID, "stock": 42, "price": p.Price})

	manager := staff(t, client, models.RoleManager)
	manager.GetJSON("/admin/api/r/products/"+itoa(p.ID)).AssertOK().AssertJSONPath("data.price", p.Price)
	manager.PatchJSON("/admin/api/r/products/"+itoa(p.ID), map[string]any{"price": "19,90"}).AssertOK()
	client.AssertDatabaseHas("products", db.Values{"id": p.ID, "price": 1990})
}

func TestLowStockTab(t *testing.T) {
	client := newShop(t)
	manager := staff(t, client, models.RoleManager)
	want, err := model.Query[models.Product]().WhereNull("deleted_at").WhereEq("status", models.ProductActive).WhereLt("stock", 5).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	manager.GetJSON("/admin/api/r/products?tab=low_stock").AssertOK().AssertJSONPath("total", want)
}

func itoa(n int64) string {
	b := []byte{}
	for {
		b = append([]byte{byte('0' + n%10)}, b...)
		if n /= 10; n == 0 {
			return string(b)
		}
	}
}
