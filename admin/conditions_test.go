package admin_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type conditionalCompanies struct{ admin.Base[Company] }

func (conditionalCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (conditionalCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (conditionalCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.Select("tier").Options([]string{"free", "pro"}),
		field.Text("city").Required().VisibleWhen("tier", ""),
		field.CheckboxList("tags").Options([]string{"wifi", "heated"}),
		field.Text("slug").VisibleWhen("tags", "heated"),
		field.Toggle("published"),
		field.Text("color").VisibleWhen("published", false),
		field.Text("notes").VisibleWhen("tier", "pro"),
	}
}

// The form showed a field that waits for an empty one, or for one box of
// several, and the server threw what was typed there away.
func TestAConditionOnNothingAndOnOneOfAList(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{conditionalCompanies{}} })
	signIn(t, client, "admin@example.com")

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Walk-in"}).
		AssertUnprocessable().AssertJSONPath("errors.city.0.rule", "required")
	client.PostJSON("/admin/api/r/companies", map[string]any{
		"name": "Walk-in", "city": "Ada", "tags": []any{"wifi", "heated"}, "slug": "pool", "color": "red",
	}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "city": "Ada", "slug": "pool", "color": "red"})
	client.PostJSON("/admin/api/r/companies", map[string]any{
		"name": "Member", "tier": "pro", "city": "Ada", "tags": []any{"wifi"}, "slug": "pool", "published": true, "color": "red",
	}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "city": "", "slug": nil, "color": nil})

	// An edit that leaves the other field out goes by what is stored.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"city": "Bora", "slug": "spa", "color": "blue"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "city": "Bora", "slug": "spa", "color": "blue"})
	client.PatchJSON("/admin/api/r/companies/2", map[string]any{"city": "Bora", "slug": "spa", "color": "blue"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "city": "", "slug": nil, "color": nil})
}

// A field opens by the value the record will have: one that the request
// sends but does not change opened it, and was then left out.
func TestAConditionGoesByWhatIsWritten(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Resources = []admin.Resource{conditionalCompanies{}}
		c.Settings = []field.Field{field.Toggle("maintenance"), field.Text("message").VisibleWhen("maintenance", true)}
		c.Profile = admin.Profile[User](field.Text("name"), field.Email("email").VisibleWhen("name", "open"))
	})
	signIn(t, client, "admin@example.com")
	id := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{"name": "A", "tier": "free"}).AssertCreated())
	send := func(path, by string, value any, waits, text string, changed ...string) {
		t.Helper()
		client.PatchJSON(path, map[string]any{by: value, waits: text, "current_password": "password", "_changed": changed}).AssertOK()
	}
	company := recordURL("companies", id)
	send(company, "tier", "pro", "notes", "x", "notes")
	client.AssertDatabaseHas("companies", db.Values{"id": id, "tier": "free", "notes": nil})
	send(company, "tier", "pro", "notes", "x", "tier", "notes")
	client.AssertDatabaseHas("companies", db.Values{"id": id, "tier": "pro", "notes": "x"})
	// And the other way: what is stored opens it, whatever is sent beside.
	send(company, "tier", "free", "notes", "y", "notes")
	client.AssertDatabaseHas("companies", db.Values{"id": id, "tier": "pro", "notes": "y"})

	setting := func(name string) string {
		v, _, err := admin.Setting(client.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(v)
	}
	client.PatchJSON("/admin/api/settings", map[string]any{"maintenance": false}).AssertOK()
	send("/admin/api/settings", "maintenance", true, "message", "x", "message")
	if got := setting("maintenance") + " " + setting("message"); got != "false <nil>" {
		t.Errorf("settings: %s", got)
	}
	client.PatchJSON("/admin/api/settings", map[string]any{"maintenance": true}).AssertOK()
	client.PatchJSON("/admin/api/settings", map[string]any{"message": "Back at 9"}).AssertOK()
	if got := setting("message"); got != "Back at 9" {
		t.Errorf("message: %s", got)
	}

	send("/admin/api/profile", "name", "open", "email", "new@example.com", "email")
	client.AssertDatabaseHas("users", db.Values{"email": "admin@example.com"})
}

type waitingCompanies struct{ conditionalCompanies }

func (waitingCompanies) Detail() []column.Column {
	return []column.Column{column.Text("name"), column.Text("tier"), column.Text("city"), column.Text("slug"), column.Text("notes")}
}

// The record's page put a pencil on a field that its form does not show: what
// was typed there was answered with 200 and thrown away.
func TestTheRecordPageSaysWhichFieldsWait(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{waitingCompanies{}} })
	signIn(t, client, "admin@example.com")
	view := func(id int64) string { return fmt.Sprintf("/admin/api/view/companies/%d", id) }

	pro := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Pro", "tier": "pro", "tags": []any{"heated"}, "slug": "pool", "notes": "x"}).AssertCreated())
	client.GetJSON(view(pro)).AssertOK().AssertJSONPath("waiting", []string{"city"})
	free := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Free", "tier": "free", "published": true}).AssertCreated())
	client.GetJSON(view(free)).AssertOK().AssertJSONPath("waiting", []string{"city", "slug", "notes"}) // color waits too, and is not on the page
}
