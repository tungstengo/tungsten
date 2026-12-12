// Harbour Motors: a used-car dealership's public site and back office in
// one Go binary. Staff manage the lot in the admin panel at /admin; the
// public site at / lists the cars, shows each one and takes questions,
// which reach the staff under the panel's bell.
//
//	cp .env.example .env
//	go run . key:generate
//	go run . migrate:fresh --seed
//	go run .                  # http://127.0.0.1:8020 and /admin
package main

import (
	"context"
	"html/template"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"gallery/database"
	"gallery/models"
	"gallery/panel"
	"gallery/site"
)

func main() {
	laravel.Run(Options())
}

// Options is the whole application.
func Options() laravel.Options {
	return laravel.Options{
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			// Behind a platform's load balancer (the hosted demo), trust the
			// proxy that calls the app, so visitors' addresses and https
			// links come through.
			if os.Getenv("TRUST_PROXY") == "true" {
				m.Proxies = []string{"*"}
			}
		},
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: database.Migrations,
		Seeders:    database.Seeders,
		Views:      site.Views,
		// demo is true on the hosted demo, where a strip above every page
		// says that visitors share the content.
		ViewFuncs: func(context.Context) template.FuncMap {
			return template.FuncMap{"demo": func() bool { return os.Getenv("DEMO") == "true" }}
		},
		Routes: laravel.Routes{Web: site.Routes},
		Packages: []laravel.Package{
			admin.New(func(c *admin.Config) {
				c.Brand = "Harbour Motors"
				c.Color = "#1f4e79"
				c.CanAccess = func(r *web.Request) error {
					return auth.Allow(models.CurrentUser(r) != nil)
				}
				c.User = func(r *web.Request) admin.UserInfo {
					u := models.CurrentUser(r)
					return admin.UserInfo{Name: u.Name, Email: u.Email}
				}
				c.Resources = []admin.Resource{panel.Cars{}, panel.Makes{}, panel.Inquiries{}}
				c.Widgets = panel.Widgets()
				c.ActivityLog = true
				c.Notifications = true
				c.SavedViews = true
				// A demo: the seeder's local accounts, on the sign-in page.
				c.DemoAccounts = []admin.DemoAccount{
					{Label: "Dealer", Email: "dealer@example.com", Password: "password"},
				}
			}),
		},
	}
}
