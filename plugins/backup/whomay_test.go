package backup_test

import (
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/backup"
)

// Who may take the database home. With roles off the panel cannot tell its
// users apart, so nobody does until the app has said who, and nobody makes
// one there either, for each new one deletes the oldest. The page opens and
// says what is missing; the daily backup and the command go on.
func TestWhoMayDownload(t *testing.T) {
	yes, no := func(*web.Request) error { return nil }, func(*web.Request) error { return auth.Deny("Not you.") }
	roles := func(role string) *admin.Roles {
		return &admin.Roles{Super: "super", List: []admin.Role{{Name: "clerk"}}, Of: func(*web.Request) []string { return []string{role} }}
	}
	for name, c := range map[string]struct {
		plugin         *backup.Plugin
		roles          *admin.Roles
		page, download int
		says           string
	}{
		"roles off, nothing said":      {backup.New(), nil, http.StatusOK, http.StatusForbidden, "backup.New().Can("},
		"roles off, everyone allowed":  {backup.New().Can(admin.Super), nil, http.StatusOK, http.StatusOK, ""},
		"roles off, this user allowed": {backup.New().Can(yes), nil, http.StatusOK, http.StatusOK, ""},
		"roles off, this user refused": {backup.New().Can(no), nil, http.StatusForbidden, http.StatusForbidden, ""},
		"the super role":               {backup.New(), roles("super"), http.StatusOK, http.StatusOK, ""},
		"another role":                 {backup.New(), roles("clerk"), http.StatusForbidden, http.StatusForbidden, ""},
		"another role the app lets in": {backup.New().Can(yes), roles("clerk"), http.StatusOK, http.StatusOK, ""},
		"the super role, refused":      {backup.New().Can(no), roles("super"), http.StatusForbidden, http.StatusForbidden, ""},
	} {
		t.Run(name, func(t *testing.T) {
			client := laraveltest.New(t, laravel.Options{
				Drivers: []db.Driver{sqlite.Driver},
				Packages: []laravel.Package{admin.New(func(a *admin.Config) {
					a.CanAccess = func(*web.Request) error { return nil }
					a.Roles = c.roles
					a.Plugins = []admin.Plugin{c.plugin}
				})},
			}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.FakeDisk("local"))
			client.Command("migrate").AssertSuccessful()
			client.Command("backup:run").AssertSuccessful()
			user := client.ActingAs(&visitor{ID: "7"})

			res := user.GetJSON("/admin/api/pages/backups").AssertStatus(c.page)
			if links := strings.Contains(res.Body, "/plugins/backup/download?file="); links != (c.download == http.StatusOK) {
				t.Errorf("links to download: %v, on %s", links, res.Body)
			}
			if c.says != "" && !strings.Contains(res.Body, c.says) {
				t.Errorf("the page does not say %q: %s", c.says, res.Body)
			}
			for f, err := range client.Disk("local").Files(client.Context(), "backups") {
				if err != nil {
					t.Fatal(err)
				}
				user.Get("/admin/plugins/backup/download?file=" + f[len("backups/"):]).AssertStatus(c.download)
			}
			user.PostJSON("/admin/api/pages/backups/forms/run", map[string]any{}).AssertStatus(c.download)
		})
	}
}
