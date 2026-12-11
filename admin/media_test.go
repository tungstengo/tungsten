package admin_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// Gift has photos in the media library and no column for them.
type Gift struct {
	ID        int64
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Gifts struct{ admin.Base[Gift] }

func (Gifts) Meta() admin.Meta { return admin.Meta{Slug: "gifts", Import: true} }
func (Gifts) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Media("photos")}
}
func (Gifts) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Media("photos").Image().Multiple(3).Disk("public")}
}

func newGiftApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Gifts{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
}

func uploadPhoto(t *testing.T, client *laraveltest.Client, w, h int) string {
	t.Helper()
	res := client.Upload("/admin/api/upload?resource=gifts&field=photos", nil, webtest.FakeImage("file", "photo.png", w, h)).AssertCreated()
	return jsonField(t, res, "path")
}

func TestMediaLibrary(t *testing.T) {
	client := newGiftApp(t)
	big, small := uploadPhoto(t, client, 2000, 1000), uploadPhoto(t, client, 200, 100)

	// Files this session uploaded attach in the order sent, with alt text;
	// a picture gets a thumbnail (and a preview when it is large).
	mug := jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug", "photos": []any{
		map[string]any{"path": big, "name": "mug.png", "alt": "A blue mug"},
		map[string]any{"path": small, "name": "box.png"},
	}}).AssertCreated())
	client.AssertDatabaseHas("admin_media", db.Values{"resource": "gifts", "record_id": strconv.FormatInt(mug, 10), "collection": "photos", "path": big,
		"name": "mug.png", "alt": "A blue mug", "position": 0, "width": 2000, "height": 1000, "mime": "image/png"})
	client.AssertDatabaseHas("admin_media", db.Values{"path": small, "position": 1, "alt": nil})

	items, err := admin.MediaOf(client.Context(), "gifts", mug, "photos")
	if err != nil || len(items) != 2 {
		t.Fatalf("MediaOf = %v, %v", items, err)
	}
	if items[0].Thumb == "" || items[0].Preview == "" || items[1].Thumb == "" || items[1].Preview != "" {
		t.Fatalf("conversions: %+v", items)
	}

	// The edit form, the list and the detail page read them.
	client.GetJSON(recordURL("gifts", mug)).AssertOK().
		AssertJSONPath("data.photos.0.name", "mug.png").
		AssertJSONPath("data.photos.0.alt", "A blue mug").
		AssertJSONPath("data.photos.1.width", 200)
	client.GetJSON("/admin/api/r/gifts").AssertOK().AssertJSONCount("data.0.photos", 2)
	view := client.GetJSON(fmt.Sprintf("/admin/api/view/gifts/%d", mug)).AssertOK().Body
	if !strings.Contains(view, "/storage/admin/gifts/conversions/") || !strings.Contains(view, "-thumb.") {
		t.Fatalf("the detail page has no thumbnails: %s", view)
	}

	// Reorder, retitle and drop one: the dropped file and its copies go.
	client.PatchJSON(recordURL("gifts", mug), map[string]any{"photos": []any{
		map[string]any{"id": items[1].ID, "alt": "The box"},
	}}).AssertOK()
	client.AssertDatabaseHas("admin_media", db.Values{"id": items[1].ID, "position": 0, "alt": "The box"})
	client.AssertDatabaseMissing("admin_media", db.Values{"id": items[0].ID})
	client.Disk("public").AssertMissing(big)

	// Deleting the record for good takes its files along.
	client.DeleteJSON(recordURL("gifts", mug)).AssertSuccessful()
	client.AssertDatabaseCount("admin_media", 0)
	client.Disk("public").AssertMissing(small)
}

func TestMediaRefusesFilesNotItsOwn(t *testing.T) {
	client := newGiftApp(t)
	mine := uploadPhoto(t, client, 50, 50)
	mug := jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug", "photos": []any{map[string]any{"path": mine}}}).AssertCreated())
	pen := jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Pen"}).AssertCreated())
	items, _ := admin.MediaOf(client.Context(), "gifts", mug, "photos")
	twice := uploadPhoto(t, client, 20, 20)

	for _, photos := range map[string]any{
		"a path this session did not upload": []any{map[string]any{"path": "admin/gifts/someone-elses.png"}},
		"an upload another record has":       []any{map[string]any{"path": mine}},
		"one upload twice":                   []any{map[string]any{"path": twice}, map[string]any{"path": twice}},
		"a name with a forged signature":     []any{map[string]any{"path": twice[:len(twice)-5] + map[bool]string{true: "1", false: "0"}[twice[len(twice)-5] == '0'] + ".png"}},
		"an upload moved to another folder":  []any{map[string]any{"path": strings.Replace(twice, "admin/gifts/", "admin/pens/", 1)}},
		"another record's file":              []any{map[string]any{"id": items[0].ID}},
		"a path out of the disk":             []any{map[string]any{"path": "../.env"}},
		"both an id and a path":              []any{map[string]any{"id": items[0].ID, "path": mine}},
		"not a list":                         "photo.png",
	} {
		client.PatchJSON(recordURL("gifts", pen), map[string]any{"photos": photos}).
			AssertUnprocessable().AssertJSONPath("errors.photos.0.rule", "file_path")
	}

	four := []any{}
	for range 4 {
		four = append(four, map[string]any{"path": uploadPhoto(t, client, 10, 10)})
	}
	client.PatchJSON(recordURL("gifts", pen), map[string]any{"photos": four}).
		AssertUnprocessable().AssertJSONPath("errors.photos.0.rule", "max_items")
	client.AssertDatabaseCount("admin_media", 1)

	// A non-picture is refused at upload by Image().
	client.Upload("/admin/api/upload?resource=gifts&field=photos", nil, webtest.File{Field: "file", Name: "a.pdf", Content: []byte("%PDF-1.4\n%%EOF\n")}).
		AssertUnprocessable()
}

func TestAddMediaFromCode(t *testing.T) {
	client := newGiftApp(t)
	mug := jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug"}).AssertCreated())
	ctx := client.Context()
	img := webtest.FakeImage("file", "seed.png", 640, 480)
	if err := storage.Use("public").Put(ctx, "seed/mug.png", img.Content); err != nil {
		t.Fatal(err)
	}
	for _, alt := range []string{"Front", "Back"} {
		if _, err := admin.AddMedia(ctx, admin.NewMedia{Resource: "gifts", RecordID: mug, Collection: "photos", Disk: "public", Path: "seed/mug.png", Alt: alt}); err != nil {
			t.Fatal(err)
		}
	}
	items, err := admin.MediaOf(ctx, "gifts", mug, "photos")
	if err != nil || len(items) != 2 || items[1].Alt != "Back" || items[0].Name != "mug.png" || items[0].Width != 640 || items[0].Thumb == "" {
		t.Fatalf("AddMedia: %+v, %v", items, err)
	}
	// A page of records reads every record's files in one call.
	pen := jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Pen"}).AssertCreated())
	all, err := admin.MediaOfMany(ctx, "gifts", []int64{mug, pen}, "photos")
	if err != nil || len(all[strconv.FormatInt(mug, 10)]) != 2 || len(all) != 1 {
		t.Fatalf("MediaOfMany: %+v, %v", all, err)
	}
}

func TestMediaFieldsAreLeftOutOfImports(t *testing.T) {
	client := newGiftApp(t)
	client.Upload("/admin/api/r/gifts/import", nil, csvFile("name\nMug\n")).AssertOK().AssertJSONPath("imported", 1)
	client.AssertDatabaseCount("admin_media", 0)
}
