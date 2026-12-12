package admin_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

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
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{RichCompanies{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
}

// brochure uploads a picture for the brochure field and returns its path.
func brochure(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	res := client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, webtest.FakeImage("file", "page.png", 8, 8)).AssertCreated()
	return jsonField(t, res, "path")
}

func TestGallery(t *testing.T) {
	client := newRichApp(t)
	one, two, three := brochure(t, client), brochure(t, client), brochure(t, client)

	id := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "brochure": []any{one, two, one, ""}}).AssertCreated())
	client.AssertDatabaseHas("companies", db.Values{"id": id, "brochure": `["` + one + `","` + two + `"]`})
	// A gallery's files are claimed by the save; the one left out is not.
	for path, want := range map[string]int{one: 1, two: 1, three: 0} {
		if n, err := db.Table("admin_uploads").WhereEq("path", path).WhereNotNull("claimed_at").Count(client.Context()); err != nil || n != want {
			t.Errorf("%s claimed %d (%v), want %d", path, n, err, want)
		}
	}

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bad", "brochure": []any{one, two, three}}).
		AssertUnprocessable().AssertJSONPath("errors.brochure.0.rule", "max_items")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bad", "brochure": []any{"../.env"}}).
		AssertUnprocessable().AssertJSONPath("errors.brochure.0.rule", "file_path")

	url := func(p string) string { return "http://example.com/storage/" + p }
	client.GetJSON(recordURL("companies", id)).AssertOK().AssertJSONPath("urls", map[string]any{
		"brochure|" + one: url(one), "brochure|" + two: url(two),
	})
	client.GetJSON("/admin/api/r/companies").AssertJSONPath("labels.brochure", map[string]any{one: url(one), two: url(two)})
}

// A save may put in a File field only the record's own files and uploads
// this user made for that field: never another path on the disk.
func TestFileFieldsTakeOnlyOwnUploads(t *testing.T) {
	client := newRichApp(t)
	mine := brochure(t, client)
	id := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "brochure": []any{mine}}).AssertCreated())

	for name, path := range map[string]string{
		"a path on the disk":         "private/contracts/2026.pdf",
		"an upload's name, unsigned": "admin/companies/0123456789abcdef0123456789abcdef-0123456789abcdef0123456789abcdef.png",
		"another field's upload":     strings.Replace(mine, "admin/companies/", "admin/products/", 1),
	} {
		t.Run(name, func(t *testing.T) {
			client.PatchJSON(recordURL("companies", id), map[string]any{"brochure": []any{mine, path}}).
				AssertUnprocessable().AssertJSONPath("errors.brochure.0.rule", "file_path")
		})
	}
	// The record's own files stay valid in later saves.
	client.PatchJSON(recordURL("companies", id), map[string]any{"name": "Ada Lovelace", "brochure": []any{mine}}).AssertOK()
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
