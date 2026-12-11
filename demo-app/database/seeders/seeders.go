package seeders

import (
	"context"

	laravel "go.laravel.com"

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
	// admin@, editor@ and viewer@example.com, one per role...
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

	_, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Email = "test@example.com"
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
