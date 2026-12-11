package admin_test

import (
	"strconv"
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
	ids := seed(t, client, 6) // the 1st, 3rd and 5th are published, the others drafts

	// An ID may come as a number or as a string...
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{ids[1], strconv.FormatInt(ids[3], 10)}}).AssertOK().
		AssertJSONPath("message", "2 published").
		AssertJSONPath("count", 2)

	client.AssertDatabaseHas("companies", db.Values{"id": ids[1], "published": true})
	client.AssertDatabaseHas("companies", db.Values{"id": ids[3], "published": true})
	client.AssertDatabaseHas("companies", db.Values{"id": ids[5], "published": false})
}

func TestBulkDelete(t *testing.T) {
	client := newApp(t, allow)
	ids := seed(t, client, 3)

	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{ids[0], ids[2]}}).AssertOK().
		AssertJSONPath("count", 2)
	client.AssertDatabaseCount("companies", 1)
	client.AssertDatabaseHas("companies", db.Values{"id": ids[1]})

	// Deleting a record that is already gone is a 404, not a silent success...
	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{ids[0]}}).AssertNotFound()
}

func TestActionErrors(t *testing.T) {
	client := newApp(t, allow)
	id := seed(t, client, 1)[0]

	client.PostJSON("/admin/api/r/companies/actions/nope", map[string]any{"ids": []any{id}}).AssertNotFound()
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{}}).AssertUnprocessable()
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{}).AssertUnprocessable()
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{"abc"}}).AssertUnprocessable()
	client.PostJSON("/admin/api/r/companies/actions/fail", map[string]any{"ids": []any{id}}).AssertInternalServerError()
	client.PostJSON("/admin/api/r/categories/actions/delete", map[string]any{"ids": []any{id}}).AssertNotFound()
}

func TestActionsAreGuarded(t *testing.T) {
	client := newApp(t, nil)

	client.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{1}}).AssertUnauthorized()
}
