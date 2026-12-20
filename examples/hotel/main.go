// Selvane: a hotel's public site and back office in one Go binary. Guests
// look at the house, see what is free and book at /; staff run the stays
// in the admin panel at /admin. Both sell rooms through one package, which
// never sells a room twice for a night.
//
//	cp .env.example .env
//	go run . key:generate
//	go run . migrate:fresh --seed
//	go run .                  # http://127.0.0.1:8030 and /admin
package main

import (
	"context"
	"html/template"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/plugins/health"

	"hotel/database"
	"hotel/models"
	"hotel/panel"
	"hotel/site"
)

func main() {
	laravel.Run(Options())
}

// Options is the whole application.
func Options() laravel.Options {
	return laravel.Options{
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			if os.Getenv("TRUST_PROXY") == "true" {
				m.Proxies = []string{"*"}
			}
		},
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: database.Migrations,
		Seeders:    database.Seeders,
		Commands:   []laravel.Command{morning{}},
		Schedule:   timetable,
		Views:      site.Views,
		ViewFuncs:  func(context.Context) template.FuncMap { return site.Funcs() },
		Routes:     laravel.Routes{Web: site.Routes},
		Packages: []laravel.Package{
			admin.New(func(c *admin.Config) {
				c.Brand = "Selvane"
				c.Tenancy = panel.Tenancy()
				c.Roles = panel.Roles()
				c.Color = "#1d4a63"
				c.CanAccess = func(r *web.Request) error { return auth.Allow(models.CurrentUser(r) != nil) }
				c.User = func(r *web.Request) admin.UserInfo {
					u := models.CurrentUser(r)
					if u == nil {
						return admin.UserInfo{}
					}
					return admin.UserInfo{Name: u.Name, Email: u.Email}
				}
				c.Resources = []admin.Resource{
					panel.Reservations{}, panel.Guests{}, panel.Payments{}, panel.Invoices{}, panel.Ordered{}, panel.Cleanings{}, panel.Faults{}, panel.Reviews{}, panel.Inquiries{}, panel.Seasons{}, panel.RatePlans{}, panel.Offers{}, panel.Extras{},
					panel.RoomTypes{}, panel.Rooms{}, panel.Amenities{}, panel.Dishes{}, panel.Ways{}, panel.Hotels{},
					panel.Staff{}, panel.Houses{},
				}
				c.Widgets = panel.Widgets()
				c.Pages = []page.Page{panel.Group()}
				c.Plugins = []admin.Plugin{panel.Chart(), panel.Calendar(), health.New().Skip("queue", "scheduler")}
				c.ActivityLog = true
				c.Notifications = true
				c.SavedViews = true
				c.DemoAccounts = []admin.DemoAccount{
					{Label: "Director: every house", Email: "director@example.com", Password: "password"},
					{Label: "Manager of the Pilot Station", Email: "manager@example.com", Password: "password"},
					{Label: "Front desk of the Pilot Station", Email: "desk@example.com", Password: "password"},
					{Label: "Housekeeping of the Pilot Station", Email: "rooms@example.com", Password: "password"},
				}
			}),
		},
	}
}
