package admin_test

import (
	"fmt"
	"maps"
	"net/url"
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
			c.ContentLocales = []string{"en", "tr"}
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

func TestTranslatableSearchMatchesTextNotJSON(t *testing.T) {
	client := newWorldApp(t)
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": map[string]any{"en": "Tea", "tr": "Çay"}}).AssertCreated()
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": map[string]any{"en": "Biscotti", "tr": "Bisküvi"}}).AssertCreated()
	// Plain string becomes the default language only.
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug"}).AssertCreated()

	// Language keys and JSON punctuation are not searchable text.
	for _, q := range []string{"en", "tr", "{", "}"} {
		client.GetJSON("/admin/api/r/gifts?search="+url.QueryEscape(q)).AssertOK().AssertJSONPath("total", 0)
		client.GetJSON("/admin/api/search?q="+url.QueryEscape(q)).AssertOK().AssertJSONCount("groups", 0)
	}

	// Real text in any language still matches; hits show the default language.
	client.GetJSON("/admin/api/r/gifts?search=tea").AssertOK().AssertJSONPath("total", 1)
	client.GetJSON("/admin/api/r/gifts?search="+url.QueryEscape("Çay")).AssertOK().AssertJSONPath("total", 1)
	if db.From(client.Context()).Dialect() == db.SQLite {
		client.GetJSON("/admin/api/r/gifts?search="+url.QueryEscape("çay")).AssertOK().AssertJSONPath("total", 1)
	}
	client.GetJSON("/admin/api/r/gifts?search=biscotti").AssertOK().AssertJSONPath("total", 1)
	client.GetJSON("/admin/api/r/gifts?search=mug").AssertOK().
		AssertJSONPath("total", 1).
		AssertJSONPath("data.0.name.en", "Mug")
	client.GetJSON("/admin/api/search?q=biscotti").AssertOK().
		AssertJSONPath("groups.0.hits.0.title", "Biscotti")

	// Legacy plain text (stored before the field was Translatable) still matches.
	now := time.Now()
	if err := db.Table("gifts").Insert(client.Context(), db.Values{"name": "PlainBox", "created_at": now, "updated_at": now}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/r/gifts?search=plainbox").AssertOK().AssertJSONPath("total", 1)

	// Plain text that starts with "{" but is not JSON must not 500 on search
	// (PostgreSQL would throw on ::jsonb without a guarded check).
	if err := db.Table("gifts").Insert(client.Context(), db.Values{"name": "{draft} notes", "created_at": now, "updated_at": now}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/r/gifts?search=draft").AssertOK().AssertJSONPath("total", 1)
	client.GetJSON("/admin/api/r/gifts?search=notes").AssertOK().AssertJSONPath("total", 1)
}

// Label keeps its translations in JSON columns instead of text ones.
type Label struct {
	ID        int64
	Name      string
	Note      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Labels struct{ admin.Base[Label] }

func (Labels) Meta() admin.Meta {
	return admin.Meta{Slug: "labels", Search: []string{"name", "note"}}
}
func (Labels) Table() []column.Column { return []column.Column{column.Text("name")} }
func (Labels) Form() []field.Field {
	return []field.Field{field.Text("name").Translatable().Required(), field.Text("note").Translatable().Required()}
}

// Translations may be kept in a JSON column too: they are saved, listed and
// searched as in a text one.
func TestTranslatableSearchInJSONColumns(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Labels{}}
			c.ContentLocales = []string{"en", "tr"}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	client.PostJSON("/admin/api/r/labels", map[string]any{
		"name": map[string]any{"en": "Tea", "tr": "Çay"},
		"note": map[string]any{"en": "Served hot", "tr": "Sıcak"},
	}).AssertCreated()

	for q, total := range map[string]int{"tea": 1, "Çay": 1, "served": 1, "Sıcak": 1, "en": 0, "{": 0} {
		t.Run(q, func(t *testing.T) {
			client.GetJSON("/admin/api/r/labels?search="+url.QueryEscape(q)).AssertOK().AssertJSONPath("total", total)
		})
	}
	client.GetJSON("/admin/api/search?q=tea").AssertOK().AssertJSONPath("groups.0.hits.0.title", "Tea")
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

// What an app asks to know whether a text is translated: Translation falls
// back, so it cannot say.
func TestTranslations(t *testing.T) {
	stored := `{"en":"Tea","tr":"Çay"}`
	for name, c := range map[string]struct {
		value any
		want  map[string]string
	}{
		"both languages":            {stored, map[string]string{"en": "Tea", "tr": "Çay"}},
		"a nullable column":         {&stored, map[string]string{"en": "Tea", "tr": "Çay"}},
		"one language":              {`{"en":"Tea"}`, map[string]string{"en": "Tea"}},
		"not the default":           {`{"tr":"Çay"}`, map[string]string{"tr": "Çay"}},
		"left empty":                {`{"en":"Tea","tr":""}`, map[string]string{"en": "Tea"}},
		"only spaces":               {`{"en":" Tea ","tr":" \n"}`, map[string]string{"en": " Tea "}},
		"plain text":                {"Tea", map[string]string{"en": "Tea"}},
		"plain text with a brace":   {"{Tea}", map[string]string{"en": "{Tea}"}},
		"empty":                     {"", map[string]string{}},
		"nil":                       {nil, map[string]string{}},
		"a nullable column's nil":   {(*string)(nil), map[string]string{}},
		"something that is no text": {7, map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			got := admin.Translations(c.value, "en")
			if got == nil || !maps.Equal(got, c.want) {
				t.Errorf("Translations(%v) = %#v, want %v", c.value, got, c.want)
			}
		})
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
			c.ContentLocales = []string{"en", "tr"}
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

// The settings and the profile open a Translatable field as a record's form
// does: as its languages. Given the stored JSON instead, their form showed it
// as the text, and the next save kept it inside itself.
func TestSettingsAndProfileOpenTranslations(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.ContentLocales = []string{"en", "tr"}
		c.Settings = []field.Field{
			field.Text("slogan").Translatable(), field.RichText("about").Translatable(),
			field.Text("greeting").Translatable().Default("Hello"), field.Text("plain"),
		}
		c.Profile = admin.Profile[User](field.Text("name").Translatable())
	})
	signIn(t, client, "admin@example.com")
	for page, text := range map[string]string{"settings": "slogan", "profile": "name"} {
		url := "/admin/api/" + page
		client.PatchJSON(url, map[string]any{text: map[string]any{"en": "Tea", "tr": "Çay"}}).AssertOK()
		client.GetJSON(url).AssertOK().AssertJSONPath("data."+text, map[string]any{"en": "Tea", "tr": "Çay"})
		// What the form got and sends back is what was there.
		client.PatchJSON(url, map[string]any{text: map[string]any{"en": "Tea today", "tr": "Çay"}}).AssertOK()
		client.GetJSON(url).AssertJSONPath("data."+text, map[string]any{"en": "Tea today", "tr": "Çay"})
		// Plain text is the default language's; the other stays.
		client.PatchJSON(url, map[string]any{text: "Mug"}).AssertOK()
		client.GetJSON(url).AssertJSONPath("data."+text, map[string]any{"en": "Mug", "tr": "Çay"})
	}
	client.PatchJSON("/admin/api/settings", map[string]any{"about": map[string]any{"en": "<p>Us</p>"}, "plain": "{}"}).AssertOK()
	client.GetJSON("/admin/api/settings").
		AssertJSONPath("data.about", map[string]any{"en": "<p>Us</p>"}).
		AssertJSONPath("data.greeting", map[string]any{"en": "Hello"}).
		AssertJSONPath("data.plain", "{}")
}
