package admin_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type RichNotes struct{ admin.Base[Company] }

func (RichNotes) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (RichNotes) Table() []column.Column { return []column.Column{column.Text("name")} }
func (RichNotes) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.RichText("notes")}
}

// Rich text another app or a job wrote straight into the database is
// cleaned before the edit form's editor gets it, as on the detail page.
func TestFormValuesOfRichTextAreCleaned(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{RichNotes{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	evil := `<p>Hi</p><img src=x onerror=alert(1)><script>alert(2)</script><iframe srcdoc="<script>alert(3)</script>"></iframe><a href="javascript:alert(4)">x</a>`
	c := Company{Name: "Acme", City: "Bursa", Notes: &evil}
	if err := model.Create(client.Context(), &c); err != nil {
		t.Fatal(err)
	}
	body := client.GetJSON("/admin/api/r/companies/1").AssertOK().Body
	for _, bad := range []string{"onerror", "<script", "iframe", "javascript:"} {
		if strings.Contains(strings.ToLower(body), bad) {
			t.Errorf("the form gets %q: %s", bad, body)
		}
	}
	if !strings.Contains(body, "Hi") {
		t.Errorf("the clean text is gone: %s", body)
	}
}
