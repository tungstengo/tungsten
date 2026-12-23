package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"os"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/plugins/backup"
	"github.com/tungstengo/tungsten/plugins/health"
	"github.com/tungstengo/tungsten/plugins/logs"
	queuepanel "github.com/tungstengo/tungsten/plugins/queue"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/lang"
	"app/listeners"
	"app/models"
	"app/panel"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})

			// Behind the host's load balancer (the hosted demo), trust the
			// proxy that calls the app: without it every visitor has the
			// proxy's address, and they use up each other's rate limits.
			if os.Getenv("TRUST_PROXY") == "true" {
				m.Proxies = []string{"*"}
			}
		},
		Views: resources.Views,
		// The panel's labels in Turkish: laravel admin:lang tr adds new ones.
		Translations: lang.Files,

		// SQLite by default (.env); PostgreSQL and MySQL too, which CI runs
		// the panel's tests on.
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),

		Packages: []laravel.Package{
			admin.New(func(c *admin.Config) {
				c.Brand = "Business Directory"
				c.Logo = "/brand/logo.svg"
				c.Favicon = "/brand/logo.svg"
				c.Scripts = []string{"/js/admin.js"}
				c.Color = "#0e7c66"
				c.CanAccess = func(r *web.Request) error {
					u := models.CurrentUser(r)
					return auth.Allow(u.RoleOf() != "")
				}
				c.User = func(r *web.Request) admin.UserInfo {
					u := models.CurrentUser(r)
					return admin.UserInfo{Name: u.Name, Email: u.Email}
				}
				c.Resources = []admin.Resource{panel.Companies{}, panel.Categories{}, panel.Amenities{}, panel.Users{}}
				c.Widgets = panel.Widgets()
				c.Pages = []page.Page{panel.Reports()}
				c.ActivityLog = true
				c.Notifications = true
				c.SavedViews = true
				c.Dashboards = true
				c.Profile = admin.Profile[models.User]()
				c.PasswordReset = admin.PasswordReset[models.User]()
				c.Roles = panel.Roles()
				c.TwoFactor = admin.TwoFactor[models.User]()
				c.Tenancy = panel.Tenancy()
				c.Settings = panel.Settings()
				c.CanSettings = panel.CanSettings
				c.Plugins = []admin.Plugin{queuepanel.New(), health.New(), logs.New(), backup.New(), panel.Impersonate, panel.Calendar(), panel.Assistants()}
				// A demo: the seeder's local accounts, on the sign-in page.
				c.DemoAccounts = []admin.DemoAccount{
					{Label: "Admin: every right", Email: "admin@example.com", Password: "password"},
					{Label: "Editor: no deleting", Email: "editor@example.com", Password: "password"},
					{Label: "Viewer: looks only", Email: "viewer@example.com", Password: "password"},
				}
			}),
		},
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}, nil
}
