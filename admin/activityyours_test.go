package admin_test

import (
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// newFeedApp is a panel with an activity log that names its users.
func newFeedApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.ActivityLog = true
			c.User = func(r *web.Request) admin.UserInfo { return admin.UserInfo{Name: auth.User[User](r).Name} }
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
}

// The feed marks what the reader did themselves, and nothing else: not
// another user's change, and not one made while someone was signed in as
// the reader.
func TestTheFeedMarksYourOwnChanges(t *testing.T) {
	client := newFeedApp(t)

	ctx := client.Context()
	ada := User{Name: "Ada", Email: "ada@example.com", Password: "x"}
	bo := User{Name: "Bo", Email: "bo@example.com", Password: "x"}
	for _, u := range []*User{&ada, &bo} {
		if err := model.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	client.ActingAs(&ada).PostJSON("/admin/api/r/companies", map[string]any{"name": "A", "city": "Bursa"}).AssertCreated()
	client.ActingAs(&bo).PostJSON("/admin/api/r/companies", map[string]any{"name": "B", "city": "Bursa"}).AssertCreated()
	// What the impersonation plugin writes: someone else, signed in as Ada.
	if err := db.Table("admin_activity").Insert(ctx, db.Values{
		"resource": "companies", "record_id": "1", "action": "updated",
		"user_id": strconv.FormatInt(ada.ID, 10), "user_name": "Bo → Ada", "created_at": ada.CreatedAt,
	}); err != nil {
		t.Fatal(err)
	}

	feed := client.ActingAs(&ada).GetJSON("/admin/api/activity").AssertOK()
	feed.AssertJSONPath("data.0.user_name", "Bo → Ada").AssertJSONPath("data.0.yours", false)
	feed.AssertJSONPath("data.1.user_name", "Bo").AssertJSONPath("data.1.yours", false)
	feed.AssertJSONPath("data.2.user_name", "Ada").AssertJSONPath("data.2.yours", true)

	client.ActingAs(&bo).GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("data.1.yours", true).
		AssertJSONPath("data.2.yours", false)
}

// The arrow in the log says that someone was signed in as another user, and
// only the panel writes it: a user who calls themselves "Bo → Ada" does not
// make their own change look like Bo's.
func TestANameCannotPassForSomeoneElsesChange(t *testing.T) {
	client := newFeedApp(t)
	ada := User{Name: "Bo → Ada", Email: "ada@example.com", Password: "x"}
	if err := model.Create(client.Context(), &ada); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&ada).PostJSON("/admin/api/r/companies", map[string]any{"name": "A", "city": "Bursa"}).AssertCreated()
	client.ActingAs(&ada).GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("data.0.user_name", "Bo - Ada").AssertJSONPath("data.0.yours", true)
}
