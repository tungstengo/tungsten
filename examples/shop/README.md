# Corner Shop: an online shop's back office

A complete back office for a small online shop, built from nothing but the [admin panel](../../admin) and Go. There is no frontend of its own: no Node, no Vite, no templates. The panel's interface is embedded in the package, so `go build` gives one binary that serves it.

| Screen | What it shows |
| --- | --- |
| Dashboard | Revenue today (against yesterday at the same hour) and over 30 days, orders waiting to ship, products running low, revenue per day, orders per day, revenue by category |
| Orders | Tabs with counts (to ship, awaiting payment, shipped, refunded), filters by status, payment, date and customer, totals under the list, "Mark as shipped" and "Refund", each order's lines, CSV and Excel export |
| Products | Price and stock edited right in the table, a Low stock tab, restock and archive in bulk, CSV import, a trash |
| Customers, Categories, Coupons | Each customer's orders, each category's products; coupons with a minimum order in euros and an expiry date |
| Sales report | The month's figures, best sellers and revenue by city |

The rules a shop needs live in each resource's `Can`, not in the interface:

- Orders come from the checkout, so they are never created or deleted in the panel. They are cancelled or refunded instead.
- Only paid orders ship.
- Only managers refund. A refund puts the items back in stock, in one transaction, and tells every manager under the bell (an `admin.RecordChanged` listener).
- Clerks keep stock up to date but do not see what a product costs. The price is the manager's (`VisibleTo`) in the product list, its form and the order lines, and the API ignores a price a clerk sends. An order's total stays in sight: they ship it.
- Coupons give money away, so only managers change them.

Amounts are stored as integer cents (`field.Money`, `column.Money`), so no price is ever rounded.

## Run it

```powershell
scripts/shop-demo.ps1          # from the repository root; -Fresh reseeds
```

or by hand:

```sh
cd examples/shop
cp .env.example .env
go run . key:generate
go run . migrate:fresh --seed
go run .                       # http://127.0.0.1:8010/admin
```

Sign in as `manager@example.com` or `clerk@example.com` with the password `password`. These are local test accounts made by the seeder.

## Read it

| File | |
| --- | --- |
| [main.go](main.go) | The whole application: the session guard, the database, the panel's configuration |
| [models/models.go](models/models.go) | The tables as Go structs |
| [database/](database) | Migrations and a seeder for 120 days of trade |
| [panel/orders.go](panel/orders.go) | Orders, their lines, the ship and refund actions, the refund listener |
| [panel/catalogue.go](panel/catalogue.go) | Products and categories |
| [panel/customers.go](panel/customers.go) | Customers and coupons |
| [panel/dashboard.go](panel/dashboard.go) | The dashboard's widgets and the sales report |
| [shop_test.go](shop_test.go) | The shop's rules, tested through the panel's API |
