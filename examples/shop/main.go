// Corner Shop: an online shop's back office, built only from the admin
// panel package. There is no frontend of its own: no Node, no Vite, no
// templates. Products, orders, customers and coupons, with a sales
// dashboard and report.
//
//	cp .env.example .env
//	go run . key:generate
//	go run . migrate:fresh --seed
//	go run . serve            # http://127.0.0.1:8010/admin
package main

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/page"

	"shop/database"
	"shop/models"
	"shop/panel"
)

func main() {
	laravel.Run(Options())
}

// Options is the whole application.
func Options() laravel.Options {
	return laravel.Options{
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
		},
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: database.Migrations,
		Seeders:    database.Seeders,
		Listeners:  panel.Listeners,
		Packages: []laravel.Package{
			admin.New(func(c *admin.Config) {
				c.Brand = "Corner Shop"
				c.Color = "#b4532a"
				c.CanAccess = func(r *web.Request) error {
					return auth.Allow(models.CurrentUser(r) != nil)
				}
				c.User = func(r *web.Request) admin.UserInfo {
					u := models.CurrentUser(r)
					return admin.UserInfo{Name: u.Name, Email: u.Email}
				}
				c.Resources = []admin.Resource{
					panel.Orders{}, panel.OrderItems{}, panel.Customers{},
					panel.Products{}, panel.Categories{}, panel.Coupons{},
				}
				c.Widgets = panel.Widgets()
				c.Pages = []page.Page{panel.SalesReport()}
				c.ActivityLog = true
				c.Notifications = true
				c.SavedViews = true
				// Product names and descriptions in English and Turkish.
				c.ContentLocales = []string{"en", "tr"}
				// Each member of staff may build and share dashboards.
				c.Dashboards = true
				// A demo: the seeder's local accounts, on the sign-in page.
				c.DemoAccounts = []admin.DemoAccount{
					{Label: "Manager: every right", Email: "manager@example.com", Password: "password"},
					{Label: "Clerk: stock and orders, no prices or refunds", Email: "clerk@example.com", Password: "password"},
				}
			}),
		},
	}
}
