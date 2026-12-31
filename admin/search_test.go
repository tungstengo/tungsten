package admin_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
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

type namelessPapers struct{ Papers }

func (namelessPapers) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Text("id").Searchable()}
}

// A record whose first text is empty is named by the next: it was a line
// without a word.
func TestASearchHitHasATitle(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{namelessPapers{}, Features{}} })
	signIn(t, client, "admin@example.com")
	const id = "0190a1b2-3c4d-7e5f-8a9b-0c1d2e3f4a5b"
	if err := db.Table("papers").Insert(client.Context(), db.Values{"id": id, "name": " "}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/search?q=0190a1b2").AssertOK().
		AssertJSONPath("groups.0.hits.0.title", id).AssertJSONMissingPath("groups.0.hits.0.subtitle")
}
