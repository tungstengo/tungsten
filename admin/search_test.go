package admin_test

import (
	"testing"

	"go.laravel.com/model"
)

func TestGlobalSearch(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 12)
	cat := category(t, client, "Cafe")
	if _, err := model.Query[Company]().WhereEq("name", "Company 11").Update(client.Context(), map[string]any{"category_id": cat}); err != nil {
		t.Fatal(err)
	}

	// "Company 1" matches 10–12; categories have no searchable column.
	client.GetJSON("/admin/api/search?q=Company%201").AssertOK().
		AssertJSONCount("groups", 1).
		AssertJSONPath("groups.0.slug", "companies").
		AssertJSONPath("groups.0.total", 3).
		AssertJSONPath("groups.0.hits.0.title", "Company 10").
		AssertJSONPath("groups.0.hits.0.subtitle", "Ankara").      // second text column
		AssertJSONPath("groups.0.hits.1.subtitle", "Cafe · İzmir") // the relation, then the second text
}

func TestGlobalSearchNeedsTwoCharacters(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 3)
	client.GetJSON("/admin/api/search?q=C").AssertOK().AssertJSONCount("groups", 0)
}
