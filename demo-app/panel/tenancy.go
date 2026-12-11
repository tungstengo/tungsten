package panel

import (
	"os"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"app/models"
)

// Tenancy splits the directory by city when DEMO_TENANCY=1: each city is a
// workspace, admins work in all of them, the editor in London and Berlin,
// the viewer in Paris. Off by default, so the demo shows every city.
func Tenancy() *admin.Tenancy {
	if os.Getenv("DEMO_TENANCY") != "1" {
		return nil
	}
	return &admin.Tenancy{
		Column: "city",
		Of: func(r *web.Request) []admin.Tenant {
			var mine []string
			switch models.CurrentUser(r).RoleOf() {
			case models.RoleAdmin:
				mine = cities
			case models.RoleEditor:
				mine = []string{"London", "Berlin"}
			case models.RoleViewer:
				mine = []string{"Paris"}
			}
			out := make([]admin.Tenant, len(mine))
			for i, c := range mine {
				out[i] = admin.Tenant{ID: c, Name: c + " directory"}
			}
			return out
		},
	}
}
