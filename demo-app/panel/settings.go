package panel

import (
	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"

	"app/models"
)

// Settings are the directory's app-wide values; the app reads them with
// admin.Setting / admin.SettingString.
func Settings() []field.Field {
	return []field.Field{
		field.Section("General"),
		field.Text("site_name").Label("Site name").Required().Max(60).Default("Business Directory"),
		field.Email("contact_email").Label("Contact email").Placeholder("support@example.com"),
		field.Tags("featured_cities").Label("Featured cities").Placeholder("London, Paris…"),
		field.Section("Maintenance"),
		field.Toggle("maintenance").Label("Maintenance mode").Help("While on, public pages show a notice."),
		field.Textarea("maintenance_notice").Label("Notice text").Required().Max(300).VisibleWhen("maintenance", true),
	}
}

// CanSettings lets only admins change the settings.
func CanSettings(r *web.Request) error {
	if models.CurrentUser(r).RoleOf() != models.RoleAdmin {
		return auth.Deny(lang.Get(r, "Only admins can change the settings."))
	}
	return nil
}
