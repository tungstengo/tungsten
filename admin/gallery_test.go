package admin_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// RichCompanies keeps a gallery in brochure and rich text in notes.
type RichCompanies struct{ admin.Base[Company] }

func (RichCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (RichCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Image("brochure"), column.RichText("notes")}
}
func (RichCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.File("brochure").Image().Multiple(2), field.RichText("notes")}
}

func newRichApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{RichCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), laraveltest.RefreshDatabase)
}

func TestGallery(t *testing.T) {
	client := newRichApp(t)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "brochure": []any{"a/1.png", "a/2.png", "a/1.png", ""}}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "brochure": `["a/1.png","a/2.png"]`})

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bad", "brochure": []any{"a/1.png", "a/2.png", "a/3.png"}}).
		AssertUnprocessable().AssertJSONPath("errors.brochure.0.rule", "max_items")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bad", "brochure": []any{"../.env"}}).
		AssertUnprocessable().AssertJSONPath("errors.brochure.0.rule", "file_path")

	client.GetJSON("/admin/api/r/companies/1").AssertOK().AssertJSONPath("urls", map[string]any{
		"brochure|a/1.png": "http://example.com/storage/a/1.png", "brochure|a/2.png": "http://example.com/storage/a/2.png",
	})
	client.GetJSON("/admin/api/r/companies").AssertJSONPath("labels.brochure", map[string]any{
		"a/1.png": "http://example.com/storage/a/1.png", "a/2.png": "http://example.com/storage/a/2.png",
	})
}

func TestRichTextIsCleaned(t *testing.T) {
	client := newRichApp(t)
	dirty := `<h2 onclick="x()">Hello</h2><p>Hi <b>there</b> <a href="javascript:alert(1)">bad</a> <a href="https://example.com">ok</a></p>` +
		`<script>alert(1)</script><img src=x onerror=alert(1)><p>&lt;tag&gt;</p>`
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "notes": dirty}).AssertCreated()
	want := `<h2>Hello</h2><p>Hi <b>there</b> <a>bad</a> <a href="https://example.com" rel="noopener noreferrer">ok</a></p><p>&lt;tag&gt;</p>`
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "notes": want})

	// Only tags, no text: stored empty.
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bora", "notes": "<p><br></p><script>x</script>"}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "notes": nil})

	// HTML written around the panel is cleaned on display too.
	if _, err := db.Table("companies").WhereEq("id", 2).Update(client.Context(), db.Values{"notes": `<p>x</p><script>evil()</script>`}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/view/companies/2").AssertOK().AssertJSONPath("data.notes", "<p>x</p>")

	csv := client.Get("/admin/api/r/companies/export").AssertOK().Body
	if !strings.Contains(csv, "Hello Hi there bad ok <tag>") {
		t.Errorf("export = %q, want rich text as plain text", csv)
	}
}
