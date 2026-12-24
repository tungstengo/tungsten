package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// TaggedGifts keeps topics in the panel's tag tables.
type TaggedGifts struct{ admin.Base[Gift] }

func (TaggedGifts) Meta() admin.Meta { return admin.Meta{Slug: "gifts", Import: true} }
func (TaggedGifts) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Tags("topics").Shared()}
}
func (TaggedGifts) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Tags("topics").Shared()}
}
func (TaggedGifts) Filters() []filter.Filter { return []filter.Filter{filter.Tags("topics")} }

// PensOnly shows only pens, with labels of their own pool.
type PensOnly struct{ TaggedGifts }

func (PensOnly) Meta() admin.Meta { return admin.Meta{Slug: "pens"} }
func (PensOnly) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Tags("labels").Shared()}
}
func (PensOnly) Query(_ *web.Request, q *model.Builder[Gift]) *model.Builder[Gift] {
	return q.WhereEq("name", "Pen")
}

// JoinedGifts joins a table with an id of its own in its scope.
type JoinedGifts struct{ TaggedGifts }

func (JoinedGifts) Meta() admin.Meta { return admin.Meta{Slug: "joined"} }
func (JoinedGifts) Query(_ *web.Request, q *model.Builder[Gift]) *model.Builder[Gift] {
	return q.Join("gifts as twin", "twin.id", "=", "gifts.id")
}

// An imported row's tags are part of what listeners and the log are told.
func TestImportedTagsAreTold(t *testing.T) {
	heard := &changes{}
	client := newAttachedApp(t, heard)
	client.Upload("/admin/api/r/gifts/import", nil, csvFile("name,topics\nMug,\"Vegan, Summer\"\n")).AssertOK()
	if len(heard.got) != 1 || heard.got[0].Action != "imported" || heard.got[0].Values["topics"] != "Vegan, Summer" {
		t.Errorf("heard %+v", heard.got)
	}
}

func TestSharedTags(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{TaggedGifts{}, PensOnly{}, JoinedGifts{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	// "Vegan" and " vegan " are one tag; the first spelling names it.
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug", "topics": []any{"Vegan", " vegan ", "Gift  idea"}}).AssertCreated()
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Pen", "topics": "gift idea, Summer"}).AssertCreated()
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Cup"}).AssertCreated()
	client.AssertDatabaseCount("admin_tags", 3)

	client.GetJSON("/admin/api/r/gifts/1").AssertOK().AssertJSONPath("data.topics", "Vegan, Gift idea")
	client.GetJSON("/admin/api/r/gifts").AssertOK().
		AssertJSONPath("data.0.topics", "Vegan, Gift idea").
		AssertJSONPath("data.1.topics", "Gift idea, Summer").
		AssertJSONPath("data.2.topics", nil)

	// Suggestions: most used first, those starting with the term ahead.
	client.GetJSON("/admin/api/tags/gifts/topics").AssertOK().
		AssertJSONPath("data.0.name", "Gift idea").AssertJSONPath("data.0.uses", 2).AssertJSONCount("data", 3)
	client.GetJSON("/admin/api/tags/gifts/topics?q=s").AssertOK().
		AssertJSONPath("data.0.name", "Summer").AssertJSONCount("data", 1)
	client.GetJSON("/admin/api/tags/gifts/name").AssertNotFound()
	// Suggestions come only from rows the user may see: a label on the mug,
	// which the pens resource hides, is never suggested there.
	ctx := client.Context()
	tag, err := db.Table("admin_tags").InsertGetID(ctx, db.Values{"type": "labels", "name": "Secret", "slug": "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("admin_taggables").Insert(ctx, db.Values{"tag_id": tag, "resource": "pens", "record_id": "1", "position": 0}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/tags/pens/labels").AssertOK().AssertJSONCount("data", 0)
	client.PatchJSON("/admin/api/r/pens/2", map[string]any{"name": "Pen", "labels": "Blue"}).AssertOK()
	client.GetJSON("/admin/api/tags/pens/labels").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.name", "Blue")
	if _, err := db.Table("admin_taggables").WhereEq("resource", "pens").Delete(ctx); err != nil {
		t.Fatal(err)
	}

	// The filter finds records by tag, however it is spelled.
	client.GetJSON("/admin/api/r/gifts?filter[topics]=GIFT%20IDEA").AssertOK().AssertJSONPath("total", 2)
	client.GetJSON("/admin/api/r/gifts?filter[topics]=summer").AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Pen")
	client.GetJSON("/admin/api/r/gifts?filter[topics]=nothing").AssertOK().AssertJSONPath("total", 0)
	// Also when the resource's scope joins a table with an id of its own.
	summer, err := db.Table("admin_tags").WhereEq("slug", "summer").Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("admin_taggables").Insert(client.Context(), db.Values{"tag_id": summer, "resource": "joined", "record_id": "2", "position": 0}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/r/joined?filter[topics]=summer").AssertOK().AssertJSONPath("total", 1)
	if _, err := db.Table("admin_taggables").WhereEq("resource", "joined").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}

	// An edit replaces the record's tags; a tag no one uses is not suggested.
	client.PatchJSON("/admin/api/r/gifts/2", map[string]any{"topics": "Summer"}).AssertOK()
	if got, err := admin.TagsOf(client.Context(), "gifts", 2, "topics"); err != nil || len(got) != 1 || got[0] != "Summer" {
		t.Fatalf("TagsOf = %v, %v", got, err)
	}
	client.PatchJSON("/admin/api/r/gifts/1", map[string]any{"topics": ""}).AssertOK()
	client.GetJSON("/admin/api/tags/gifts/topics").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.name", "Summer")

	// Deleting a record for good takes its links along.
	client.DeleteJSON("/admin/api/r/gifts/2").AssertSuccessful()
	client.AssertDatabaseCount("admin_taggables", 0)

	// CSV import writes them too.
	client.Upload("/admin/api/r/gifts/import", nil, csvFile("name,topics\nBag,\"Vegan, Travel\"\n")).AssertOK().AssertJSONPath("imported", 1)
	client.GetJSON("/admin/api/r/gifts?filter[topics]=travel").AssertOK().AssertJSONPath("data.0.name", "Bag")
}
