package panel

import (
	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"

	"app/models"
)

// Users manages who may use the panel. Only admins see it.
type Users struct{ admin.Base[models.User] }

func (Users) Meta() admin.Meta {
	return admin.Meta{Slug: "users", Label: "Users", Singular: "user", Icon: "users", Group: "Admin", DefaultSort: "name"}
}

var roles = map[string]string{models.RoleAdmin: "Admin", models.RoleEditor: "Editor", models.RoleViewer: "Viewer"}

func (Users) Table() []column.Column {
	badge := map[any]string{}
	for k, v := range roles {
		badge[k] = v
	}
	return []column.Column{
		column.Text("name").Label("Name").Sortable().Searchable(),
		column.Text("email").Label("Email").Sortable().Searchable(),
		column.Badge("role").Label("Role").Map(badge),
		column.Date("created_at").Label("Added").Since().Sortable(),
	}
}

func (Users) Form() []field.Field {
	return []field.Field{
		field.Step("Account"),
		field.Text("name").Label("Name").Required().Max(120).Half(),
		field.Email("email").Label("Email").Required().Max(160).Unique("users", "email").Half(),
		field.Password("password").Label("Password").Required().Min(8),
		field.Step("Permissions"),
		field.Radio("role").Label("Role").Options(roles).
			Help("Users without a role can't sign in to the panel. Editors can't delete; viewers can only look."),
	}
}

func (Users) Can(r *web.Request, op admin.Op, u *models.User) error {
	me := models.CurrentUser(r)
	if me.RoleOf() != models.RoleAdmin {
		return auth.Allow(false)
	}
	if op == admin.OpDelete && u != nil && u.ID == me.ID {
		return auth.Deny(lang.Get(r, "You can't delete your own account."))
	}
	return nil
}
