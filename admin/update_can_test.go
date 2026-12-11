package admin_test

import (
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// DraftsOnly lets editors (non-admins) change unpublished companies only.
type DraftsOnly struct{ admin.Base[Company] }

func (DraftsOnly) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (DraftsOnly) Table() []column.Column { return []column.Column{column.Text("name")} }
func (DraftsOnly) Form() []field.Field {
	return []field.Field{field.Text("name").Required().Unique("companies", "name"), field.Text("city"), field.Toggle("published")}
}
func (DraftsOnly) Can(r *web.Request, op admin.Op, c *Company) error {
	if op == admin.OpUpdate && c != nil && c.Published && !auth.User[User](r).IsAdmin {
		return auth.Deny("Editors change drafts only.")
	}
	return nil
}

func TestUpdateCanSeesTheChangedRecord(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{DraftsOnly{}}
	})
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Draft", "city": "Bursa", "published": false}).AssertCreated()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Live", "city": "Bursa", "published": true}).AssertCreated()

	signIn(t, client, "user@example.com")
	// Publishing a draft is a change to a published record: refused.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Draft", "published": true}).AssertForbidden()
	client.AssertDatabaseHas("companies", map[string]any{"id": 1, "published": false})
	// Editing the draft as a draft is fine.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Draft 2", "published": false}).AssertOK()
	// A record they may not edit answers 403 before its input is checked:
	// no "this name is taken" for them.
	client.PatchJSON("/admin/api/r/companies/2", map[string]any{"name": "Draft 2"}).AssertForbidden()
}
