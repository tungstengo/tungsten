package seeders

import (
	"context"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/hash"

	"github.com/tungstengo/tungsten/admin"

	"app/database/factories"
	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
	{Name: "directory", Run: directory},
}

func database(ctx context.Context) error {
	// _, err := factories.User.CreateMany(ctx, 10)

	// The panel's demo users all sign in with the password "password":
	// admin@, editor@ and viewer@example.com, one per role.
	for _, u := range []struct{ name, email, role string }{
		{"Alice Admin", "admin@example.com", models.RoleAdmin},
		{"Eddie Editor", "editor@example.com", models.RoleEditor},
		{"Vera Viewer", "viewer@example.com", models.RoleViewer},
	} {
		_, err := factories.User.Create(ctx, func(user *models.User) {
			user.Name, user.Email, user.Role = u.name, u.email, &u.role
		})
		if err != nil {
			return err
		}
	}

	if err := welcomeNotifications(ctx); err != nil {
		return err
	}
	if err := overviewDashboard(ctx); err != nil {
		return err
	}

	_, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Email = "test@example.com"
	})
	if err != nil {
		return err
	}
	return owner(ctx)
}

// owner makes owner@example.com, an admin that is not a demo account, for
// the browser tests: a demo account may not change a password, nor may the
// accounts it makes. Only DEMO_OWNER_PASSWORD makes it, because the public
// demo's seed is this one and anyone can read it.
func owner(ctx context.Context) error {
	password := os.Getenv("DEMO_OWNER_PASSWORD")
	if password == "" {
		return nil
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	role := models.RoleAdmin
	_, err = factories.User.Create(ctx, func(user *models.User) {
		user.Name, user.Email, user.Password, user.Role = "Olive Owner", "owner@example.com", hashed, &role
	})
	return err
}

// welcomeNotifications gives the demo admin (user 1) something under the
// bell: what the panel can do, as a colleague would announce it.
func welcomeNotifications(ctx context.Context) error {
	for _, n := range []admin.Notification{
		{Title: "Eddie Editor imported 12 companies", Body: "They are under Companies, in the Drafts tab.", URL: "/admin/r/companies?tab=drafts", Level: "success"},
		{Title: "Some companies have no logo", Body: "Find them in the No logo tab.", URL: "/admin/r/companies?tab=no_logo", Level: "warning"},
		{Title: "The Settings page is live", Body: "Change the site name and maintenance mode right from the panel.", URL: "/admin/settings"},
	} {
		if err := admin.Notify(ctx, 1, n); err != nil {
			return err
		}
	}
	return nil
}

// overviewDashboard is a dashboard the demo admin built and shared, so
// Dashboards opens on one rather than on an empty list. Everyone sees it
// with their own rights.
func overviewDashboard(ctx context.Context) error {
	_, err := admin.CreateDashboard(ctx, 1, admin.Dashboard{Name: "Directory overview", Shared: true, Widgets: []admin.DashboardWidget{
		{ID: "companies", Label: "Companies", Type: "stat", Resource: "companies", Metric: "count", Size: "half"},
		{ID: "published", Label: "Published", Type: "stat", Resource: "companies", Metric: "count", Tab: "live", Size: "half"},
		{ID: "weekly", Label: "Added per week", Type: "line", Resource: "companies", Metric: "count", Date: "created_at", Interval: "week", Days: 90, Size: "full"},
		{ID: "cities", Label: "Companies by city", Type: "bar", Resource: "companies", Metric: "count", Group: "city", Size: "half"},
		{ID: "categories", Label: "Companies by category", Type: "table", Resource: "companies", Metric: "count", Group: "category_id", Size: "half"},
	}})
	return err
}
