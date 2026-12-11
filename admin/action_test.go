package admin_test

import (
	"testing"

	"go.laravel.com/db"
)

func TestSchemaHasActions(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONCount("resources.0.actions", 3).
		AssertJSONPath("resources.0.actions.0.name", "delete").
		AssertJSONPath("resources.0.actions.0.destructive", true).
		AssertJSONPath("resources.0.actions.1.name", "publish").
		AssertJSONPath("resources.0.actions.1.row", true).
		AssertJSONPath("resources.0.actions.1.confirm", "default").
		AssertJSONPath("resources.0.actions.2.bulk", false).
		// Categories is read-only, so it gets no bulk delete...
		AssertJSONCount("resources.1.actions", 0)
}

func TestBulkPublish(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 6) // odd ids are published, even ids (2, 4, 6) are drafts

	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{2, "4"}}).AssertOK().
		AssertJSONPath("message", "2 published").
		AssertJSONPath("count", 2)

	client.AssertDatabaseHas("companies", db.Values{"id": 2, "published": true})
	client.AssertDatabaseHas("companies", db.Values{"id": 4, "published": true})
	client.AssertDatabaseHas("companies", db.Values{"id": 6, "published": false})
}

func TestBulkDelete(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 3)

	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{1, 3}}).AssertOK().
		AssertJSONPath("count", 2)
	client.AssertDatabaseCount("companies", 1)
	client.AssertDatabaseHas("companies", db.Values{"id": 2})

	// Deleting a record that is already gone is a 404, not a silent success...
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{1}}).AssertNotFound()
}

func TestActionErrors(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 1)

	client.PostJSON("/admin/api/r/companies/actions/nope", map[string]any{"ids": []any{1}}).AssertNotFound()
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{}}).AssertUnprocessable()
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{}).AssertUnprocessable()
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{"abc"}}).AssertUnprocessable()
	client.PostJSON("/admin/api/r/companies/actions/fail", map[string]any{"ids": []any{1}}).AssertInternalServerError()
	client.PostJSON("/admin/api/r/categories/actions/delete", map[string]any{"ids": []any{1}}).AssertNotFound()
}

func TestActionsAreGuarded(t *testing.T) {
	client := newApp(t, nil)

	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{1}}).AssertUnauthorized()
}
