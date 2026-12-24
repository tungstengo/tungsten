package admin_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// heldCompany has rules of its own: a sent one stays, a locked one does not
// change, and what lies below one goes with it.
type heldCompany struct{ Company }

func (heldCompany) TableName() string { return "companies" }

// trashingSeen is what admin.Trashing told the last Deleting hook that ran.
var trashingSeen []bool

func (c *heldCompany) Deleting(ctx context.Context) error {
	if strings.HasPrefix(c.Name, "Sent") {
		return auth.Deny("A sent one stays.")
	}
	trashingSeen = append(trashingSeen, admin.Trashing(ctx))
	c.Name = "Changed by the hook"
	_, err := db.Table("categories").Delete(ctx)
	return err
}

func (c *heldCompany) Updating(_ context.Context, values db.Values) error {
	if _, ok := values["deleted_at"]; ok && strings.HasPrefix(c.Name, "Locked") {
		return auth.Deny("A locked one stays as it is.")
	}
	return nil
}

type heldCompanies struct{ admin.Base[heldCompany] }

func (heldCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies", SoftDeletes: true} }

func (heldCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }

func (heldCompanies) Form() []field.Field { return []field.Field{field.Text("name").Required()} }

// The trash asks the model's rules as a delete does, and no more than asks:
// the record may come back, so what lies below it must still be there.
func TestTheTrashAsksTheModelsRules(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{heldCompanies{}} })
	signIn(t, client, "admin@example.com")
	if err := model.Create(client.Context(), &Category{Name: "Below"}); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, name := range []string{"Sent", "Locked", "Draft"} {
		c := Company{Name: name, City: "İzmir"}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
		ids[name] = c.ID
	}
	below := func(want int) {
		t.Helper()
		client.AssertDatabaseCount("categories", want)
	}
	trashingSeen = nil

	client.DeleteJSON(recordURL("companies", ids["Sent"])).AssertForbidden().AssertSee("A sent one stays.")
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{ids["Sent"]}}).AssertForbidden()
	client.DeleteJSON(recordURL("companies", ids["Locked"])).AssertForbidden().AssertSee("A locked one stays as it is.")
	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 3)

	client.DeleteJSON(recordURL("companies", ids["Draft"])).AssertSuccessful()
	below(1)
	client.GetJSON("/admin/api/r/companies?trashed=1").AssertOK().AssertJSONPath("total", 1).AssertSee(`"Draft"`)
	client.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": []any{ids["Draft"]}}).AssertOK()
	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 3).AssertSee(`"Draft"`)
	below(1)

	client.DeleteJSON(recordURL("companies", ids["Draft"])).AssertSuccessful()
	client.PostJSON("/admin/api/r/companies/actions/force_delete", map[string]any{"ids": []any{ids["Draft"]}}).AssertOK()
	below(0)
	client.AssertDatabaseMissing("companies", db.Values{"id": ids["Draft"]})
	if want := []bool{true, true, true, false}; len(trashingSeen) != len(want) || trashingSeen[0] != true || trashingSeen[3] != false {
		t.Errorf("Trashing told the hooks %v, want %v", trashingSeen, want)
	}
}
