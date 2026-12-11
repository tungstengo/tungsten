package admin_test

import (
	"context"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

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
		Drivers: testDrivers,
		Migrations: []db.Migration{{Name: "create_gifts", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "gifts", func(table *schema.Blueprint) {
				table.ID()
				table.Text("name")
				table.Timestamps()
			})
		}}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{WorldGifts{}}
			c.Locales = []string{"en", "tr"}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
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
