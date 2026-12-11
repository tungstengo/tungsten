package admin_test

import (
	"testing"

	"go.laravel.com/db"
)

func TestSchemaHasLayout(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.form.9.type", "section").
		AssertJSONPath("resources.0.form.9.label", "Details").
		AssertJSONPath("resources.0.form.10.width", "half").
		AssertJSONPath("resources.0.form.11.from", "name")
}

func TestNewFieldTypes(t *testing.T) {
	client := newApp(t, allow)

	client.PostJSON("/admin/api/r/companies", map[string]any{
		"name": "Mavi", "city": "Bursa",
		"tags":  []any{" wifi", "terrace", "", "wifi"},
		"slug":  "mavi-kahve",
		"color": "#1A2b3c",
		"tier":  "pro",
		"notes": "**Open** late",
	}).AssertCreated()

	client.AssertDatabaseHas("companies", db.Values{
		"tags": "wifi, terrace", "slug": "mavi-kahve", "color": "#1A2b3c", "tier": "pro", "notes": "**Open** late",
	})
}

func TestNewFieldTypesValidation(t *testing.T) {
	client := newApp(t, allow)

	client.PostJSON("/admin/api/r/companies", map[string]any{
		"name": "Mavi", "city": "Bursa",
		"tags":  []any{1, 2},
		"slug":  "Mavi Kahve",
		"color": "blue",
		"tier":  "gold",
	}).AssertUnprocessable().
		AssertJSONPath("errors.tags.0.rule", "string").
		AssertJSONPath("errors.slug.0.rule", "regex").
		AssertJSONPath("errors.color.0.rule", "regex").
		AssertJSONPath("errors.tier.0.rule", "in")
}

func TestEmptyTagsClearTheColumn(t *testing.T) {
	client := newApp(t, allow)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Mavi", "city": "Bursa", "tags": []any{" "}}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"name": "Mavi", "tags": nil})
}
