package admin_test

import (
	"slices"
	"testing"

	"github.com/tungstengo/tungsten/admin"
)

// TestMigrationNamesAreFrozen guards upgrades: an app's database records
// the panel's migrations by name, so a renamed or reordered one would run
// twice or never. Once released, a name never changes; a new table or
// column comes as a new migration added at the end of this list.
func TestMigrationNamesAreFrozen(t *testing.T) {
	got := []string{
		admin.ActivityMigration,
		admin.SettingsMigration,
		admin.NotificationsMigration,
		admin.ViewsMigration,
		admin.RolesMigration,
		admin.TwoFactorMigration,
		admin.ActivityTenantMigration,
		admin.MediaMigration,
		admin.TagsMigration,
		admin.DashboardsMigration,
	}
	want := []string{
		"2026_12_05_000000_create_admin_activity_table",
		"2026_12_06_000001_create_admin_settings_table",
		"2026_12_06_000002_create_admin_notifications_table",
		"2026_12_06_000003_create_admin_views_table",
		"2026_12_06_000004_create_admin_permissions_table",
		"2026_12_06_000005_create_admin_two_factor_table",
		"2026_12_06_000006_add_tenant_to_admin_activity_table",
		"2026_12_06_000007_create_admin_media_table",
		"2026_12_06_000008_create_admin_tags_tables",
		"2026_12_06_000009_create_admin_dashboards_table",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("migration names changed:\n got %q\nwant %q", got, want)
	}
	if !slices.IsSorted(got) {
		t.Fatal("migrations must run in the order they were added: name a new one after the last")
	}
}
