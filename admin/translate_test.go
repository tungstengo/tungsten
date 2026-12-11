package admin_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// WorldGifts have names in English and Turkish.
type WorldGifts struct{ admin.Base[Gift] }

func (WorldGifts) Meta() admin.Meta { return admin.Meta{Slug: "gifts", Search: []string{"name"}} }
func (WorldGifts) Table() []column.Column {
	return []column.Column{column.Text("name")}
}
func (WorldGifts) Form() []field.Field {
	return []field.Field{field.Text("name").Translatable().Required().Max(10)}
}

func newWorldApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{WorldGifts{}}
			c.Locales = []string{"en", "tr"}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
}

func TestTranslatableFields(t *testing.T) {
	client := newWorldApp(t)
	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("locales", []any{"en", "tr"}).
		AssertJSONPath("resources.0.form.0.translatable", true)

	// One value per language, kept as JSON; empty languages are left out.
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": map[string]any{"en": "Tea", "tr": "Çay"}}).AssertCreated()
	client.AssertDatabaseHas("gifts", db.Values{"id": 1, "name": `{"en":"Tea","tr":"Çay"}`})
	// Plain text is the default language's.
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug"}).AssertCreated()
	client.AssertDatabaseHas("gifts", db.Values{"id": 2, "name": `{"en":"Mug"}`})

	// Required asks for the default language; Max applies to each.
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": map[string]any{"tr": "Kupa"}}).
		AssertUnprocessable().AssertJSONPath("errors.name.0.rule", "required")
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": map[string]any{"en": "Pen", "tr": "Dolma kalem seti"}}).
		AssertUnprocessable().AssertJSONPath("errors.name.0.rule", "max_length")

	// The form, the list and the detail page get every language.
	client.GetJSON("/admin/api/r/gifts/1").AssertOK().AssertJSONPath("data.name", map[string]any{"en": "Tea", "tr": "Çay"})
	client.GetJSON("/admin/api/r/gifts").AssertOK().AssertJSONPath("data.0.name.tr", "Çay")
	client.GetJSON("/admin/api/view/gifts/2").AssertOK().AssertJSONPath("data.name", map[string]any{"en": "Mug"})

	// An edit of one language keeps the record's other one only if sent:
	// the form sends the whole value.
	client.PatchJSON("/admin/api/r/gifts/2", map[string]any{"name": map[string]any{"en": "Mug", "tr": "Kupa"}}).AssertOK()
	client.AssertDatabaseHas("gifts", db.Values{"id": 2, "name": `{"en":"Mug","tr":"Kupa"}`})
	// A plain string, from the API or an inline edit, is the default
	// language's text; the others stay.
	client.PatchJSON("/admin/api/r/gifts/2", map[string]any{"name": "Cup"}).AssertOK()
	client.AssertDatabaseHas("gifts", db.Values{"id": 2, "name": `{"en":"Cup","tr":"Kupa"}`})
	client.PatchJSON("/admin/api/r/gifts/2", map[string]any{"name": "Mug"}).AssertOK()

	// Search finds any language; pickers and search hits read the default.
	client.GetJSON("/admin/api/r/gifts?search=kupa").AssertOK().AssertJSONPath("total", 1)
	client.GetJSON("/admin/api/search?q=kupa").AssertOK().AssertJSONPath("groups.0.hits.0.title", "Mug")

	// The export writes the default language.
	csv := client.Get("/admin/api/r/gifts/export").AssertOK().Body
	if !strings.Contains(csv, "\nTea\n") || strings.Contains(csv, "{") {
		t.Fatalf("export:\n%s", csv)
	}
}

func TestTranslation(t *testing.T) {
	for _, c := range []struct {
		value   any
		locales []string
		want    string
	}{
		{`{"en":"Tea","tr":"Çay"}`, []string{"tr"}, "Çay"},
		{`{"en":"Tea"}`, []string{"tr", "en"}, "Tea"},
		{`{"en":"Tea","tr":"Çay"}`, nil, "Tea"}, // first in name order without Locales
		{"Plain", []string{"tr"}, "Plain"},
		{nil, []string{"tr"}, ""},
	} {
		if got := admin.Translation(c.value, c.locales...); got != c.want {
			t.Errorf("Translation(%v, %v) = %q, want %q", c.value, c.locales, got, c.want)
		}
	}
}

// RichGifts describe gifts in rich text, in English and Turkish.
type RichGifts struct{ admin.Base[Gift] }

func (RichGifts) Meta() admin.Meta { return admin.Meta{Slug: "gifts"} }
func (RichGifts) Table() []column.Column {
	return []column.Column{column.Text("id"), column.RichText("name")}
}
func (RichGifts) Form() []field.Field {
	return []field.Field{field.RichText("name").Translatable()}
}
func (RichGifts) Detail() []column.Column {
	return []column.Column{column.RichText("name")}
}

// A translatable rich text written outside the panel (another app, a job,
// old data) is cleaned per language on the way to the editor and the
// record page, as plain rich text is.
func TestTranslatableRichTextIsCleanedOnTheWayOut(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{RichGifts{}}
			c.Locales = []string{"en", "tr"}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	stored := `{"en":"<p>Hi<img src=x onerror=alert(1)></p>","tr":"<p>Merhaba<script>alert(2)</script></p>"}`
	now := time.Now()
	id, err := db.Table("gifts").InsertGetID(client.Context(), db.Values{"name": stored, "created_at": now, "updated_at": now})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{recordURL("gifts", id), fmt.Sprintf("/admin/api/view/gifts/%d", id)} {
		body := client.GetJSON(path).AssertOK().
			AssertJSONPath("data.name.en", "<p>Hi</p>").
			AssertJSONPath("data.name.tr", "<p>Merhaba</p>").Body
		if strings.Contains(body, "onerror") || strings.Contains(body, "<script") {
			t.Errorf("%s returned markup it should have cleaned: %s", path, body)
		}
	}
	// The list and the dashboard's latest records send the languages too,
	// cleaned, for the browser to pick the user's, not the stored JSON.
	client.GetJSON("/admin/api/r/gifts").AssertOK().AssertJSONPath("data.0.name.tr", "<p>Merhaba</p>")
	client.GetJSON("/admin/api/dashboard").AssertOK().AssertJSONPath("resources.0.recent.0.name.tr", "<p>Merhaba</p>")
}
