package admin_test

import (
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// BursaOnly lets admins see every company and everyone else only Bursa's.
type BursaOnly struct{ admin.Base[Company] }

func (BursaOnly) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (BursaOnly) Table() []column.Column { return []column.Column{column.Text("name")} }
func (BursaOnly) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Text("city").Required()}
}
func (BursaOnly) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	if u := auth.User[User](r); u == nil || !u.IsAdmin {
		return q.WhereEq("city", "Bursa")
	}
	return q
}

// The activity log follows each resource's Query scope: an entry about a
// record a user cannot open is not theirs to read either.
func TestActivityFollowsTheRecordScope(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{BursaOnly{}}
		c.ActivityLog = true
	})
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ankara Secret", "city": "Ankara"}).AssertCreated()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ankara Gone", "city": "Ankara"}).AssertCreated()
	client.DeleteJSON("/admin/api/r/companies/2").AssertNoContent()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bursa Shop", "city": "Bursa"}).AssertCreated()

	signIn(t, client, "user@example.com")
	body := client.GetJSON("/admin/api/activity").AssertOK().Body
	for _, secret := range []string{"Ankara Secret", "Ankara Gone"} {
		if strings.Contains(body, secret) {
			t.Errorf("a Bursa-only user reads %q in the log: %s", secret, body)
		}
	}
	if !strings.Contains(body, "Bursa Shop") {
		t.Errorf("the user's own scope is missing from the log: %s", body)
	}
}
