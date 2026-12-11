package admin_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
)

func TestNotifications(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Notifications = true })
	ctx := client.Context()
	for _, n := range []admin.Notification{
		{Title: "First", Level: "success"},
		{Title: "Second", Body: "With a body", URL: "/admin/r/companies/1"},
	} {
		if err := admin.Notify(ctx, 1, n); err != nil {
			t.Fatal(err)
		}
	}
	if err := admin.Notify(ctx, 2, admin.Notification{Title: "For someone else"}); err != nil {
		t.Fatal(err)
	}
	if err := admin.Notify(ctx, 1, admin.Notification{Title: "x", Level: "loud"}); err == nil {
		t.Error("Notify accepted an unknown level")
	}

	client.GetJSON("/admin/api/notifications").AssertUnauthorized()
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()

	client.GetJSON("/admin/api/schema").AssertJSONPath("notifications", true)
	client.GetJSON("/admin/api/notifications").AssertOK().
		AssertJSONPath("unread", 2).
		AssertJSONPath("data.0.title", "Second"). // newest first
		AssertJSONPath("data.0.url", "/admin/r/companies/1").
		AssertJSONPath("data.1.level", "success")

	// Someone else's notification (id 3) is not marked.
	client.PostJSON("/admin/api/notifications/read", map[string]any{"ids": []any{2, 3}}).AssertOK().AssertJSONPath("read", 1)
	client.GetJSON("/admin/api/notifications").AssertJSONPath("unread", 1)
	client.PostJSON("/admin/api/notifications/read", map[string]any{"all": true}).AssertOK().AssertJSONPath("read", 1)
	client.GetJSON("/admin/api/notifications").AssertJSONPath("unread", 0).AssertJSONMissingPath("data.2")
}

func TestSavedViews(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.SavedViews = true })
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()

	view := map[string]any{"resource": "companies", "name": " Ankara cafés ", "query": "?page=3&filter[city]=Ankara&sort=-name&evil=1"}
	client.PostJSON("/admin/api/views", view).AssertCreated().
		AssertJSONPath("name", "Ankara cafés").
		AssertJSONPath("query", "filter%5Bcity%5D=Ankara&sort=-name")

	// The same name replaces the view.
	view["query"] = "filter[city]=İzmir"
	client.PostJSON("/admin/api/views", view).AssertCreated()
	client.GetJSON("/admin/api/views?resource=companies").AssertOK().
		AssertJSONPath("data.0.query", "filter%5Bcity%5D=%C4%B0zmir").
		AssertJSONMissingPath("data.1")

	client.PostJSON("/admin/api/views", map[string]any{"resource": "companies", "name": "", "query": "page=2"}).AssertUnprocessable().
		AssertJSONPath("errors.name.0.rule", "required").
		AssertJSONPath("errors.query.0.rule", "view_query")
	client.PostJSON("/admin/api/views", map[string]any{"resource": "nope", "name": "x", "query": "sort=name"}).AssertNotFound()

	client.DeleteJSON("/admin/api/views/1").AssertSuccessful()
	client.DeleteJSON("/admin/api/views/1").AssertNotFound()
	client.GetJSON("/admin/api/views?resource=companies").AssertJSONMissingPath("data.0")
}

// The bell opens a notification's link on a click, so only a path on this
// site or an http(s) address is taken.
func TestNotificationLinks(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Notifications = true })
	ctx := client.Context()
	for _, ok := range []string{"", "/admin/r/orders/9", "https://status.example.com/incident/1"} {
		if err := admin.Notify(ctx, 1, admin.Notification{Title: "x", URL: ok}); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"javascript:alert(1)", "data:text/html,<p>x", "//evil.example/x", "/\\evil.example", "ftp://example.com/x", "evil.example"} {
		if err := admin.Notify(ctx, 1, admin.Notification{Title: "x", URL: bad}); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}

// A link written straight to the table, past Notify, is dropped on the way
// to the bell; the notification itself stays.
func TestStoredUnsafeLinksAreDropped(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Notifications = true })
	signIn(t, client, "admin@example.com")
	u, err := model.Query[User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("admin_notifications").Insert(client.Context(), db.Values{
		"user_id": strconv.FormatInt(u.ID, 10), "title": "Old", "url": "javascript:alert(1)", "level": "info", "created_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/notifications").AssertOK().
		AssertJSONPath("data.0.title", "Old").AssertJSONPath("data.0.url", nil)
}
