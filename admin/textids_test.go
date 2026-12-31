package admin_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// Paper has a UUID for an id, and features through paper_feature.
type Paper struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func createPapers(ctx context.Context) error {
	err := schema.Create(ctx, "papers", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("name")
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "paper_feature", func(table *schema.Blueprint) {
		table.UUID("paper_id")
		table.ForeignID("feature_id")
	})
}

type Papers struct{ admin.Base[Paper] }

func (Papers) Meta() admin.Meta { return admin.Meta{Slug: "papers", DefaultSort: "name"} }
func (Papers) Table() []column.Column {
	return []column.Column{
		column.Text("name").Searchable(),
		column.BelongsToMany("features", "features").Through("paper_feature", "paper_id", "feature_id"),
	}
}
func (Papers) Form() []field.Field {
	return []field.Field{
		field.Text("name"),
		field.BelongsToMany("features", "features").Through("paper_feature", "paper_id", "feature_id"),
	}
}

// Records whose id is a text are listed, found and exported as others are.
// MySQL gives such an id as bytes: the list said "1 record" and showed none.
func TestRecordsWithATextIDAreListed(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{Papers{}, Features{}} })
	signIn(t, client, "admin@example.com")
	for id, name := range map[string]string{
		"0190a1b2-3c4d-7e5f-8a9b-0c1d2e3f4a5b": "Atlas",
		"0190a1b2-3c4d-7e5f-8a9b-0c1d2e3f4a5c": "Bulletin",
	} {
		if err := db.Table("papers").Insert(client.Context(), db.Values{"id": id, "name": name}); err != nil {
			t.Fatal(err)
		}
	}
	client.GetJSON("/admin/api/r/papers").AssertOK().AssertJSONCount("data", 2).
		AssertJSONPath("data.0.id", "0190a1b2-3c4d-7e5f-8a9b-0c1d2e3f4a5b").AssertJSONPath("data.1.name", "Bulletin")
	client.GetJSON("/admin/api/r/papers?search=bull").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.name", "Bulletin")
	if csv := client.Get("/admin/api/r/papers/export").AssertOK().Body; !strings.Contains(csv, "Atlas") || !strings.Contains(csv, "Bulletin") {
		t.Errorf("the export has not both: %q", csv)
	}
}

// Their links are shown, and saving the form keeps them. On MySQL none was
// shown, and each save linked the picked records once more.
func TestLinksOfARecordWithATextID(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{Papers{}, Features{}} })
	signIn(t, client, "admin@example.com")
	ctx := client.Context()
	wifi := &Feature{Name: "Wi-Fi"}
	if err := model.Create(ctx, wifi); err != nil {
		t.Fatal(err)
	}
	const id = "0190a1b2-3c4d-7e5f-8a9b-0c1d2e3f4a5b"
	if err := db.Table("papers").Insert(ctx, db.Values{"id": id, "name": "Atlas"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("paper_feature").Insert(ctx, db.Values{"paper_id": id, "feature_id": wifi.ID}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/r/papers").AssertOK().AssertSee("Wi-Fi")
	client.GetJSON("/admin/api/r/papers/" + id).AssertOK().AssertSee("Wi-Fi")
	client.PatchJSON("/admin/api/r/papers/"+id, map[string]any{"name": "Atlas 2", "features": []any{wifi.ID}}).AssertOK()
	client.AssertDatabaseCount("paper_feature", 1)
	client.PatchJSON("/admin/api/r/papers/"+id, map[string]any{"features": []any{}}).AssertOK()
	client.AssertDatabaseCount("paper_feature", 0)
}
