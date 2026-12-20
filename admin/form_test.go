package admin_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
)

func category(t *testing.T, client *laraveltest.Client, name string) int64 {
	t.Helper()
	c := Category{Name: name}
	if err := model.Create(client.Context(), &c); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

func TestSchemaHasForms(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.form.0.name", "name").
		AssertJSONPath("resources.0.form.0.rules.required", true).
		AssertJSONPath("resources.0.form.0.rules.max", 40).
		AssertJSONPath("resources.0.form.1.options.1.value", "İzmir").
		AssertJSONPath("resources.0.form.3.type", "belongs_to").
		AssertJSONPath("resources.0.form.3.resource", "categories").
		AssertJSONCount("resources.1.form", 0)
}

func TestCreate(t *testing.T) {
	client := newApp(t, allow)
	cat := category(t, client, "Cafe")

	res := client.PostJSON("/admin/api/r/companies", map[string]any{
		"name":           "  Mavi Kahve  ",
		"city":           "İzmir",
		"contact_email":  "info@mavi.test",
		"category_id":    cat,
		"owner_password": "s3cret!",
		"published":      true,
		"founded_on":     "2020-05-17",
		"api_token":      "injected", // not a form field: must be ignored
	}).AssertCreated()
	id := jsonID(t, res)

	client.AssertDatabaseHas("companies", db.Values{
		"name": "Mavi Kahve", "city": "İzmir", "contact_email": "info@mavi.test",
		"category_id": cat, "published": true, "api_token": "",
	})

	saved, err := model.Find[Company](client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Password == "s3cret!" || !hash.Check("s3cret!", saved.Password) {
		t.Errorf("password was not stored as a hash: %q", saved.Password)
	}
	if saved.FoundedOn == nil || saved.FoundedOn.Format("2006-01-02") != "2020-05-17" {
		t.Errorf("founded_on = %v", saved.FoundedOn)
	}
}

func TestCreateValidation(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 1) // "Company 01"

	client.PostJSON("/admin/api/r/companies", map[string]any{
		"name":          "Company 01",
		"city":          "Paris",
		"contact_email": "not-an-email",
		"category_id":   99,
		"founded_on":    "yesterday",
	}).AssertUnprocessable().
		AssertJSONPath("errors.name.0.rule", "unique").
		AssertJSONPath("errors.city.0.rule", "in").
		AssertJSONPath("errors.contact_email.0.rule", "email").
		AssertJSONPath("errors.category_id.0.rule", "exists").
		AssertJSONPath("errors.founded_on.0.rule", "date")

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": strings.Repeat("x", 41)}).
		AssertUnprocessable().
		AssertJSONPath("errors.name.0.rule", "max_length").
		AssertJSONPath("errors.name.0.value", 40).
		AssertJSONPath("errors.city.0.rule", "required")

	// The limit counts characters, as the database does: forty emoji fit.
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": strings.Repeat("😀", 40)}).
		AssertUnprocessable().AssertJSONMissingPath("errors.name")

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "   "}).
		AssertUnprocessable().
		AssertJSONPath("errors.name.0.rule", "required")

	client.AssertDatabaseCount("companies", 1)
}

func TestShowEditValues(t *testing.T) {
	client := newApp(t, allow)
	cat := category(t, client, "Cafe")
	id := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{
		"name": "Mavi", "city": "Bursa", "category_id": cat, "owner_password": "pw",
	}).AssertCreated())

	client.GetJSON(fmt.Sprintf("/admin/api/r/companies/%d", id)).AssertOK().
		AssertJSONPath("data.name", "Mavi").
		AssertJSONPath("data.category_id", cat).
		AssertJSONPath("labels.category_id", "Cafe").
		AssertDontSee("owner_password").
		AssertDontSee("api_token")

	client.GetJSON(fmt.Sprintf("/admin/api/r/companies/%d", id+999)).AssertNotFound()
	client.GetJSON("/admin/api/r/companies/abc").AssertNotFound()
}

func TestUpdate(t *testing.T) {
	client := newApp(t, allow)
	ids := seed(t, client, 2)
	first, second := fmt.Sprintf("/admin/api/r/companies/%d", ids[0]), fmt.Sprintf("/admin/api/r/companies/%d", ids[1])

	// Keeping its own name passes the unique rule; taking another's fails.
	client.PatchJSON(first, map[string]any{"name": "Company 01", "city": "Bursa"}).AssertOK()
	client.PatchJSON(first, map[string]any{"name": "Company 02"}).
		AssertUnprocessable().AssertJSONPath("errors.name.0.rule", "unique")

	// Fields left out keep their values; an empty password keeps the old one.
	client.PatchJSON(second, map[string]any{"published": false, "owner_password": ""}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": ids[0], "name": "Company 01", "city": "Bursa"})
	client.AssertDatabaseHas("companies", db.Values{"id": ids[1], "name": "Company 02", "published": false, "api_token": "tok_secret"})

	client.PatchJSON(fmt.Sprintf("/admin/api/r/companies/%d", ids[1]+999), map[string]any{"name": "x"}).AssertNotFound()
}

func TestDelete(t *testing.T) {
	client := newApp(t, allow)
	ids := seed(t, client, 2)
	first := fmt.Sprintf("/admin/api/r/companies/%d", ids[0])

	client.DeleteJSON(first).AssertNoContent()
	client.AssertDatabaseMissing("companies", db.Values{"id": ids[0]})
	client.AssertDatabaseCount("companies", 1)
	client.DeleteJSON(first).AssertNotFound()
}

func TestReadOnlyResource(t *testing.T) {
	client := newApp(t, allow)
	category(t, client, "Cafe")

	client.PostJSON("/admin/api/r/categories", map[string]any{"name": "x"}).AssertMethodNotAllowed()
	client.DeleteJSON("/admin/api/r/categories/1").AssertMethodNotAllowed()
	client.AssertDatabaseCount("categories", 1)
}

func TestBelongsToOptions(t *testing.T) {
	client := newApp(t, allow)
	var restaurant int64
	for _, name := range []string{"Cafe", "Restaurant", "Car service"} {
		if id := category(t, client, name); name == "Restaurant" {
			restaurant = id
		}
	}

	client.GetJSON("/admin/api/r/companies/options/category_id?q=ca").AssertOK().
		AssertJSONCount("data", 2).
		AssertJSONPath("data.0.label", "Cafe").
		AssertJSONPath("data.1.label", "Car service")

	client.GetJSON(fmt.Sprintf("/admin/api/r/companies/options/category_id?ids=%d", restaurant)).AssertOK().
		AssertJSONCount("data", 1).
		AssertJSONPath("data.0.value", restaurant)

	client.GetJSON("/admin/api/r/companies/options/name").AssertNotFound()
}

func TestWritesAreGuarded(t *testing.T) {
	client := newApp(t, nil)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "x", "city": "Bursa"}).AssertUnauthorized()
	client.AssertDatabaseCount("companies", 0)
}
