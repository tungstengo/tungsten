package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

func newActivityApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.ActivityLog = true
			c.User = func(*web.Request) admin.UserInfo { return admin.UserInfo{Name: "Ayşe"} }
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), laraveltest.RefreshDatabase)
}

func TestActivityLog(t *testing.T) {
	client := newActivityApp(t)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Mavi", "city": "Bursa", "owner_password": "s3cret"}).AssertCreated()
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Mavi Kahve", "city": "Bursa"}).AssertOK()
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"city": "Bursa"}).AssertOK() // no change, no entry
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{1}}).AssertOK()
	client.DeleteJSON("/admin/api/r/companies/1").AssertSuccessful()

	client.GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("total", 4).
		AssertJSONPath("data.0.action", "deleted").
		AssertJSONPath("data.0.title", "Mavi Kahve").
		AssertJSONPath("data.1.action", "publish").
		AssertJSONPath("data.2.action", "updated").
		AssertJSONPath("data.2.changes.name.from", "Mavi").
		AssertJSONPath("data.2.changes.name.to", "Mavi Kahve").
		AssertJSONPath("data.3.action", "created").
		AssertJSONPath("data.3.user_name", "Ayşe").
		AssertJSONPath("data.3.changes.owner_password", "••••••")
}

func TestActivityForOneRecord(t *testing.T) {
	client := newActivityApp(t)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "A", "city": "Bursa"}).AssertCreated()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "B", "city": "Bursa"}).AssertCreated()

	client.GetJSON("/admin/api/activity?resource=companies&record=2").AssertOK().
		AssertJSONPath("total", 1).AssertJSONPath("data.0.title", "B")
	client.GetJSON("/admin/api/activity?resource=companies&record=99").AssertNotFound()
	client.GetJSON("/admin/api/activity?resource=nope").AssertNotFound()
}

func TestActivityOffByDefault(t *testing.T) {
	newApp(t, allow).GetJSON("/admin/api/activity").AssertNotFound()
}
