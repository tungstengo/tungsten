package admin_test

import (
	"testing"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
)

// albums is the media resource of media_test.go under a slug of its own.
type albums struct{ Gifts }

func (albums) Meta() admin.Meta { return admin.Meta{Slug: "albums"} }

// On PostgreSQL and MySQL a test binary migrates one copy of the database,
// once, with the first test's migrations; the panel's own tables come only
// with the features that need them. This test runs first (its file sorts
// first) and turns every feature on, so the copy has every table the other
// tests use. On SQLite each test migrates a database of its own. A -run
// that leaves this test out builds the copy without them: drop the copy
// (such as admin_test_1) before running the whole suite again.
func TestSharedDatabaseHasEveryTable(t *testing.T) {
	client := newAuthApp(t, withRoles, withCityTenants, withTwoFactor, func(c *admin.Config) {
		c.Notifications = true
		c.SavedViews = true
		c.Dashboards = true
		c.Settings = []field.Field{field.Text("site_name")}
		c.Resources = append(c.Resources, TaggedGifts{}, PensOnly{}, albums{})
		c.Plugins = []admin.Plugin{blogPlugin{name: "blog", setting: "blog_per_page"}}
	})
	for _, table := range []string{"admin_activity", "admin_settings", "admin_notifications", "admin_two_factor", "admin_media", "admin_tags", "admin_taggables", "admin_dashboards", "admin_views", "admin_uploads", "blog_posts"} {
		client.AssertDatabaseCount(table, 0)
	}
	client.AssertDatabaseCount("admin_permissions", 2) // the roles' own rows
}
