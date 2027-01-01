package admin_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// withRoles lets every signed-in user into the panel and leaves what they
// may do to the matrix: admins are the super role, everyone else an editor
// who starts with viewing and updating companies.
func withRoles(c *admin.Config) {
	c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
	c.ActivityLog = true
	c.Roles = &admin.Roles{
		Of: func(r *web.Request) []string {
			if auth.User[User](r).IsAdmin {
				return []string{"admin"}
			}
			return []string{"editor"}
		},
		Super: "admin",
		List:  []admin.Role{{Name: "editor", Label: "Editor", Grant: []string{"companies:view", "companies:update"}}},
	}
}

func signIn(t *testing.T, client *laraveltest.Client, email string) {
	t.Helper()
	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/login", map[string]any{"email": email, "password": "password"}).AssertOK()
}

type schemaCan struct {
	Roles     bool `json:"roles"`
	Resources []struct {
		Slug string `json:"slug"`
		Can  struct {
			Create, Update, Delete bool
		} `json:"can"`
	} `json:"resources"`
}

func schemaOf(t *testing.T, client *laraveltest.Client) schemaCan {
	t.Helper()
	var s schemaCan
	if err := json.Unmarshal([]byte(client.GetJSON("/admin/api/schema").AssertOK().Body), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRoleMatrix(t *testing.T) {
	client := newAuthApp(t, withRoles)
	seed(t, client, 1)

	// The editor's starting grants: companies, view and update only.
	signIn(t, client, "user@example.com")
	s := schemaOf(t, client)
	if s.Roles || len(s.Resources) != 1 || s.Resources[0].Slug != "companies" || s.Resources[0].Can.Create || !s.Resources[0].Can.Update || s.Resources[0].Can.Delete {
		t.Fatalf("editor schema = %+v", s)
	}
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Acme", "city": "Rize"}).AssertForbidden()
	client.GetJSON("/admin/api/r/categories").AssertForbidden()
	client.GetJSON("/admin/api/roles").AssertForbidden()
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"companies": []any{"view", "create", "update", "delete"}}}).AssertForbidden()

	// The super role sees and edits the matrix.
	signIn(t, client, "admin@example.com")
	if s := schemaOf(t, client); !s.Roles || len(s.Resources) != 2 {
		t.Fatalf("super schema = %+v", s)
	}
	var m struct {
		Roles []struct {
			Name   string              `json:"name"`
			Grants map[string][]string `json:"grants"`
		} `json:"roles"`
	}
	if err := json.Unmarshal([]byte(client.GetJSON("/admin/api/roles").AssertOK().Body), &m); err != nil {
		t.Fatal(err)
	}
	if g := m.Roles[0].Grants["companies"]; m.Roles[0].Name != "editor" || len(g) != 2 || !slices.Contains(g, "view") || !slices.Contains(g, "update") {
		t.Fatalf("matrix = %+v", m)
	}
	client.PutJSON("/admin/api/roles", map[string]any{"ghost": map[string]any{}}).AssertUnprocessable()
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"nope": []any{"view"}}}).AssertUnprocessable()
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"companies": []any{"fly"}}}).AssertUnprocessable()
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{
		"companies":  []any{"view", "create"},
		"categories": []any{"view"},
	}}).AssertOK()
	client.GetJSON("/admin/api/activity").AssertJSONPath("data.0.action", "roles")

	// The change applies on the editor's next request.
	signIn(t, client, "user@example.com")
	s = schemaOf(t, client)
	slugs := []string{}
	for _, r := range s.Resources {
		slugs = append(slugs, r.Slug)
	}
	if !slices.Equal(slugs, []string{"companies", "categories"}) || s.Resources[0].Can.Update || !s.Resources[0].Can.Create {
		t.Fatalf("editor schema after the change = %+v", s)
	}
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Renamed"}).AssertForbidden()
	// Nor may they read the edit form's values; the detail page is theirs.
	client.GetJSON("/admin/api/r/companies/1").AssertForbidden()
	client.GetJSON("/admin/api/view/companies/1").AssertOK()
}

// noticesPlugin brings a list of its own, as the log viewer does.
type noticesPlugin struct{}

func (noticesPlugin) Name() string                     { return "notices" }
func (noticesPlugin) Register(r *admin.Registry) error { r.Resources(Notices{}); return nil }

type Notices struct{ admin.Base[Category] }

func (Notices) Meta() admin.Meta       { return admin.Meta{Slug: "notices"} }
func (Notices) Table() []column.Column { return []column.Column{column.Text("name")} }

// The * of a grant is the app's own resources. A list a plugin adds, such as
// the app's log, is closed to a role until the app names it or the Roles page
// ticks it.
func TestAStarLeavesPluginsOut(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		withRoles(c)
		c.Resources = []admin.Resource{Companies{}, Categories{}}
		c.Plugins = []admin.Plugin{noticesPlugin{}}
		c.Roles.Of = func(r *web.Request) []string { return []string{r.URL.Query().Get("as")} }
		c.Roles.List = []admin.Role{
			{Name: "viewer", Grant: []string{"*:view"}},
			{Name: "all", Grant: []string{"*:*"}},
			{Name: "support", Grant: []string{"*:view", "notices:view"}},
		}
	})
	if db.From(client.Context()).Dialect() != db.SQLite {
		t.Skip("Grant is written once per database, which the tests share here")
	}
	signIn(t, client, "user@example.com")
	for role, notices := range map[string]int{"viewer": http.StatusForbidden, "all": http.StatusForbidden, "support": http.StatusOK, "admin": http.StatusOK} {
		client.GetJSON("/admin/api/r/companies?as=" + role).AssertOK()
		if got := client.GetJSON("/admin/api/r/notices?as=" + role).Status; got != notices {
			t.Errorf("the role %s gets %d from a plugin's list, want %d", role, got, notices)
		}
	}
	client.AssertDatabaseCount("admin_permissions", 2+2*9+2+1)
}

func TestRoleOutsideTheMatrixMayDoNothing(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) {
		c.Roles.Of = func(*web.Request) []string { return []string{"intern"} }
	})
	signIn(t, client, "user@example.com")
	if s := schemaOf(t, client); len(s.Resources) != 0 {
		t.Fatalf("an unknown role sees %+v", s.Resources)
	}
	client.GetJSON("/admin/api/r/companies").AssertForbidden()
}

// Outside the matrix's resources: the profile is every user's own; settings,
// pages without Can and widgets meant for admins are the super role's.
func TestRolesCoverThePanelsOwnPages(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) {
		c.Profile = admin.Profile[User]()
		c.Settings = []field.Field{field.Toggle("maintenance")}
		c.Pages = []page.Page{page.New("tools", "Tools").Blocks(page.Markdown("hi"))}
		c.Widgets = []widget.Widget{
			widget.TableCount("Companies", "companies").VisibleTo(admin.CanView("companies")),
			widget.TableCount("Users", "users").VisibleTo(func(r *web.Request) bool { return auth.User[User](r).IsAdmin }),
			// Saying nothing about who sees it, it is the super role's.
			widget.TableCount("Sessions", "sessions"),
		}
	})
	signIn(t, client, "user@example.com") // an editor
	client.GetJSON("/admin/api/profile").AssertOK()
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Can Editor"}).AssertOK()
	client.GetJSON("/admin/api/settings").AssertForbidden()
	client.PatchJSON("/admin/api/settings", map[string]any{"maintenance": true}).AssertForbidden()
	client.GetJSON("/admin/api/pages/tools").AssertForbidden()
	client.GetJSON("/admin/api/schema").AssertJSONPath("pages", []any{})
	client.GetJSON("/admin/api/widgets").AssertJSONCount("widgets", 1).AssertJSONPath("widgets.0.label", "Companies")

	signIn(t, client, "admin@example.com") // the super role
	client.GetJSON("/admin/api/settings").AssertOK()
	client.GetJSON("/admin/api/pages/tools").AssertOK()
	client.GetJSON("/admin/api/widgets").AssertJSONCount("widgets", 3)
}

// Super lets in the super role with roles on, and anyone without them.
func TestSuper(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) {
		c.Pages = []page.Page{page.New("vault", "Vault").Can(admin.Super).Blocks(page.Markdown("x"))}
	})
	signIn(t, client, "user@example.com") // an editor
	client.GetJSON("/admin/api/pages/vault").AssertForbidden()
	signIn(t, client, "admin@example.com") // the super role
	client.GetJSON("/admin/api/pages/vault").AssertOK()
}

// Without roles, admin.Super lets in everyone the panel does. (Its own test:
// two apps in one test would wait on each other's database transaction.)
func TestSuperWithoutRoles(t *testing.T) {
	open := newAuthApp(t, func(c *admin.Config) {
		c.Pages = []page.Page{page.New("vault", "Vault").Can(admin.Super).Blocks(page.Markdown("x"))}
	})
	signIn(t, open, "admin@example.com")
	open.GetJSON("/admin/api/pages/vault").AssertOK()
}

// Role changes are logged as @roles; those written as "roles" before still
// show, to the super role only.
func TestRoleEntriesOldAndNew(t *testing.T) {
	client := newAuthApp(t, withRoles)
	if err := db.Table("admin_activity").Insert(client.Context(), db.Values{
		"resource": "roles", "record_id": "", "action": "roles", "created_at": time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "admin@example.com")
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"companies": []any{"view"}}}).AssertOK()
	client.GetJSON("/admin/api/activity").AssertOK().AssertJSONCount("data", 2).
		AssertJSONPath("data.0.resource", admin.ResourceRoles).AssertJSONPath("data.1.resource", "roles")

	signIn(t, client, "user@example.com")
	client.GetJSON("/admin/api/activity").AssertOK().AssertJSONCount("data", 0)
}

// A user with several roles may do what any of them allows; one of them
// Super makes them Super; names not in List grant nothing.
func TestSeveralRolesAddUp(t *testing.T) {
	var held []string
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Roles = &admin.Roles{
			Of:    func(*web.Request) []string { return held },
			Super: "admin",
			List: []admin.Role{
				{Name: "desk", Label: "Front desk", Grant: []string{"companies:view"}},
				{Name: "billing", Label: "Billing", Grant: []string{"companies:update"}},
			},
		}
	})
	seed(t, client, 1)
	signIn(t, client, "user@example.com")
	// The matrix as the Roles page saves it: Grant only seeds a database
	// whose migration has not run yet, and a test database may have run it.
	held = []string{"admin"}
	client.PutJSON("/admin/api/roles", map[string]any{
		"desk":    map[string]any{"companies": []any{"view"}},
		"billing": map[string]any{"companies": []any{"update"}},
	}).AssertOK()
	rename := func() *webtest.Response {
		return client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Renamed"})
	}

	held = []string{"desk"}
	client.GetJSON("/admin/api/r/companies").AssertOK()
	rename().AssertForbidden()

	held = []string{"desk", "billing"}
	rename().AssertOK()

	held = []string{"desk", "admin"}
	client.GetJSON("/admin/api/roles").AssertOK()

	held = []string{"intern", ""}
	client.GetJSON("/admin/api/r/companies").AssertForbidden()
	held = nil
	client.GetJSON("/admin/api/r/companies").AssertForbidden()
}

// A page opened before someone else's change does not undo it: the save says
// which grants it began from, and is refused when a role it writes has others
// by now.
func TestAnOldRolesPageGivesNothingBack(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) {
		c.Roles.List = append(c.Roles.List, admin.Role{Name: "clerk", Label: "Clerk"})
	})
	signIn(t, client, "admin@example.com")
	seen := map[string]any{
		// In any order, and with an empty list for none.
		"editor": map[string]any{"companies": []any{"update", "view"}, "categories": []any{}},
		"clerk":  map[string]any{},
	}
	save := func(role string, grants ...any) *webtest.Response {
		t.Helper()
		return client.PutJSON("/admin/api/roles", map[string]any{role: map[string]any{"companies": grants}, "_seen": map[string]any{role: seen[role]}})
	}
	grants := func() string {
		t.Helper()
		rows, err := db.Table("admin_permissions").OrderBy("role").OrderBy("op").Get[struct{ Role, Op string }](client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(rows)
	}

	// A resource the panel no longer has is not on the page, and its rows are
	// no change. They are stored in another order than the page sends.
	if err := db.Table("admin_permissions").Insert(client.Context(),
		db.Values{"role": "editor", "resource": "gone", "op": "view"}, db.Values{"role": "editor", "resource": "categories", "op": "view"}); err != nil {
		t.Fatal(err)
	}
	seen["editor"].(map[string]any)["categories"] = []any{"view"}
	client.PutJSON("/admin/api/roles", map[string]any{"_seen": seen, "clerk": map[string]any{}, "editor": seen["editor"]}).AssertOK()

	save("editor", "view").AssertOK() // update is taken away
	save("clerk", "view").AssertOK()  // another role, from the page opened before
	if got := grants(); got != "[{clerk view} {editor view}]" {
		t.Fatalf("grants = %s", got)
	}
	save("editor", "view", "update", "create").AssertConflict().
		AssertJSONPath("message", "Someone changed the roles after you opened this page. It now shows their version: make your change again.")
	if got := grants(); got != "[{clerk view} {editor view}]" {
		t.Errorf("a refused save wrote: %s", got)
	}
	// A program that does not say what it saw is not checked.
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"companies": []any{"delete"}}}).AssertOK()
	client.PutJSON("/admin/api/roles", map[string]any{"_seen": "nonsense", "editor": map[string]any{}}).AssertConflict()
	if got := grants(); got != "[{clerk view} {editor delete}]" {
		t.Errorf("grants = %s", got)
	}
}
