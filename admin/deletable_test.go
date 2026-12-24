package admin_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
)

// letters are records a site's visitors write: read and deleted in the
// panel, never edited, so there is no Form.
type letters struct {
	admin.Base[Company]
	deletable, trash bool
	can              func(admin.Op) error
}

func (l letters) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Deletable: l.deletable, SoftDeletes: l.trash}
}
func (letters) Table() []column.Column { return []column.Column{column.Text("name")} }
func (l letters) Can(_ *web.Request, op admin.Op, _ *Company) error {
	if l.can == nil {
		return nil
	}
	return l.can(op)
}

func lettersApp(t *testing.T, l letters) (*laraveltest.Client, []int64) {
	t.Helper()
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{l} })
	signIn(t, client, "admin@example.com")
	return client, seed(t, client, 3)
}

func TestDeletableWithoutAForm(t *testing.T) {
	const bulk = "/admin/api/r/companies/actions/delete"
	one := func(ids []int64) string { return fmt.Sprintf("/admin/api/r/companies/%d", ids[0]) }
	t.Run("not marked", func(t *testing.T) {
		client, ids := lettersApp(t, letters{})
		client.DeleteJSON(one(ids)).AssertStatus(405)
		client.PostJSON(bulk, map[string]any{"ids": ids[:1]}).AssertNotFound()
		client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.can.delete", false)
		client.AssertDatabaseCount("companies", 3)
	})
	t.Run("marked", func(t *testing.T) {
		client, ids := lettersApp(t, letters{deletable: true})
		client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.can.delete", true).
			AssertJSONPath("resources.0.can.update", false).AssertJSONPath("resources.0.can.create", false).
			AssertJSONPath("resources.0.actions.0.name", "delete")
		client.DeleteJSON(one(ids)).AssertSuccessful()
		client.PostJSON(bulk, map[string]any{"ids": ids[1:]}).AssertOK()
		client.AssertDatabaseCount("companies", 0)
		// It is still read-only for the rest.
		client.PostJSON("/admin/api/r/companies", map[string]any{"name": "New"}).AssertStatus(405)
		client.PatchJSON(one(ids), map[string]any{"name": "New"}).AssertStatus(405)
	})
	t.Run("refused by Can", func(t *testing.T) {
		client, ids := lettersApp(t, letters{deletable: true, can: func(op admin.Op) error {
			if op == admin.OpDelete {
				return auth.Deny("Letters are kept.")
			}
			return nil
		}})
		client.DeleteJSON(one(ids)).AssertForbidden()
		client.PostJSON(bulk, map[string]any{"ids": ids[1:]}).AssertForbidden()
		client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.can.delete", false)
		client.AssertDatabaseCount("companies", 3)
	})
	t.Run("with a trash", func(t *testing.T) {
		client, ids := lettersApp(t, letters{deletable: true, trash: true})
		client.DeleteJSON(one(ids)).AssertSuccessful()
		client.AssertDatabaseMissing("companies", db.Values{"id": ids[0], "deleted_at": nil})
		if body := client.GetJSON("/admin/api/r/companies?trashed=1").AssertOK().Body; !strings.Contains(body, fmt.Sprintf(`"id":%d`, ids[0])) {
			t.Errorf("the trash holds %s", body)
		}
		client.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": ids[:1]}).AssertOK()
		client.AssertDatabaseHas("companies", db.Values{"id": ids[0], "deleted_at": nil})
	})
}
