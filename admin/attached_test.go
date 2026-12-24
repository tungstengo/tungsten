package admin_test

import (
	"encoding/json"
	"fmt"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
)

// pictured has a photo library and shared tags; featured has links to other
// records. What each holds outside its own row is all these tests change.
type pictured struct{ TaggedGifts }

func (pictured) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Media("photos").Image().Multiple(3).Disk("public"), field.Tags("topics").Shared()}
}

// featured drops a company out of the user's sight once it is archived.
type featured struct{ ManyCompanies }

func (featured) Query(_ *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	return q.Where("city", "!=", "Archived")
}

func newAttachedApp(t *testing.T, heard *changes) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Listeners:  []laravel.Listener{laravel.Listen(heard.hear)},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{pictured{}, featured{}, Features{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
	for _, f := range []Feature{{Name: "Wi-Fi"}, {Name: "Parking"}} {
		if err := model.Create(client.Context(), &f); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func versionAt(t *testing.T, client *laraveltest.Client, url string) string {
	t.Helper()
	var record struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(client.GetJSON(url).AssertOK().Body), &record); err != nil {
		t.Fatal(err)
	}
	return record.Version
}

// Someone who adds only a photo, a tag or a link changes the record too: the
// next save made on the version before it is told, instead of taking the
// photo off the disk, and listeners hear of it with the activity log off.
func TestAChangeOutsideTheRowIsAChange(t *testing.T) {
	heard := &changes{}
	client := newAttachedApp(t, heard)
	photo := func() string { return uploadPhoto(t, client, 20, 10) }

	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug", "topics": "Vegan", "photos": []any{
		map[string]any{"path": photo(), "name": "front.png", "alt": "The front"},
	}}).AssertCreated()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "Ankara", "features": []any{1}}).AssertCreated()

	const gift, company = "/admin/api/r/gifts/1", "/admin/api/r/companies/1"
	steps := []struct {
		field, url string
		body       any
		from, to   any
	}{
		{"topics", gift, "Vegan, Summer", "Vegan", "Vegan, Summer"},
		{"topics", gift, "Summer, Vegan", "Vegan, Summer", "Summer, Vegan"},
		{"topics", gift, "", "Summer, Vegan", nil},
		{"photos", gift, []any{map[string]any{"id": 1, "alt": "The front"}, map[string]any{"path": photo(), "name": "back.png"}}, "front.png (The front)", "front.png (The front), back.png"},
		{"photos", gift, []any{map[string]any{"id": 2}, map[string]any{"id": 1, "alt": "The front"}}, "front.png (The front), back.png", "back.png, front.png (The front)"},
		{"photos", gift, []any{map[string]any{"id": 2, "alt": "The back"}}, "back.png, front.png (The front)", "back.png (The back)"},
		{"features", company, []any{1, 2}, "Wi-Fi", "Parking, Wi-Fi"},
		{"features", company, []any{}, "Parking, Wi-Fi", nil},
	}
	for _, s := range steps {
		opened, before := versionAt(t, client, s.url), len(heard.actions())
		client.PatchJSON(s.url, map[string]any{s.field: s.body, "_version": opened}).AssertOK()

		if versionAt(t, client, s.url) == opened {
			t.Errorf("%s to %v: the version is the one before", s.field, s.to)
		}
		client.PatchJSON(s.url, map[string]any{"name": "Mine", "_version": opened}).AssertStatus(409)
		if len(heard.got) != before+1 {
			t.Fatalf("%s to %v: heard %v", s.field, s.to, heard.actions()[before:])
		}
		if c := heard.got[before].Changes; len(c) != 1 || fmt.Sprint(c[s.field]) != fmt.Sprint(admin.Change{From: s.from, To: s.to}) {
			t.Errorf("%s: heard %v, want from %v to %v", s.field, c, s.from, s.to)
		}

		// The same again changes nothing.
		opened = versionAt(t, client, s.url)
		if s.field != "photos" {
			client.PatchJSON(s.url, map[string]any{s.field: s.body, "_version": opened}).AssertOK()
			if versionAt(t, client, s.url) != opened || len(heard.got) != before+1 {
				t.Errorf("%s saved as it was: heard %v", s.field, heard.actions()[before:])
			}
		}
	}

	// What a new record began with is told as well.
	created := heard.got[0].Values
	if created["topics"] != "Vegan" || created["photos"] != "front.png (The front)" || heard.got[1].Values["features"] != "Wi-Fi" {
		t.Errorf("created: %v, %v", created, heard.got[1].Values)
	}
}

// A save that changes the row as well moves the version once, and one that
// takes the record out of the user's own sight still goes through.
func TestAChangeInsideAndOutsideTheRow(t *testing.T) {
	heard := &changes{}
	client := newAttachedApp(t, heard)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "Ankara"}).AssertCreated()

	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"city": "Archived", "features": []any{2}}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "city": "Archived"})
	client.AssertDatabaseHas("company_feature", db.Values{"company_id": 1, "feature_id": 2})
	c := heard.got[1].Changes
	if len(c) != 2 || c["features"].To != "Parking" || c["city"].To != "Archived" {
		t.Errorf("heard %v", c)
	}
}
