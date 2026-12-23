package panel

import (
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"app/models"
)

// Roles is the panel's permission matrix. Admins may do everything and edit
// the matrix under Roles; editors start without deleting, viewers only
// look. Both may connect an AI assistant that reads what they see. Users stays admin-only through its own Can, whatever the matrix says.
func Roles() *admin.Roles {
	directory := []string{"companies", "categories", "amenities"}
	grant := func(ops ...string) []string {
		var out []string
		for _, res := range directory {
			for _, op := range ops {
				out = append(out, res+":"+op)
			}
		}
		return out
	}
	assistants := []string{"ai-access:view", "ai-access:action"}
	return &admin.Roles{
		Of:         func(r *web.Request) []string { return []string{models.CurrentUser(r).RoleOf()} },
		Super:      models.RoleAdmin,
		SuperLabel: "Admin",
		List: []admin.Role{
			{Name: models.RoleEditor, Label: "Editor", Grant: append(grant("view", "create", "update", "action"), assistants...)},
			{Name: models.RoleViewer, Label: "Viewer", Grant: append(grant("view"), assistants...)},
		},
	}
}

// isAdmin shows staff numbers to admins only, as an example of a column and
// field other roles never see.
func isAdmin(r *web.Request) bool { return models.CurrentUser(r).RoleOf() == models.RoleAdmin }
