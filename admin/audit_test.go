package admin_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// The tests of what the review before 0.1 found, each named for what must
// not happen again.

// auditCompanies is a resource put together by each test.
type auditCompanies struct {
	admin.Base[Company]
	meta    admin.Meta
	form    []field.Field
	shared  bool // Form hands out form itself, as an app with a package variable does
	table   []column.Column
	actions []action.Action
	filters []filter.Filter
}

func (a auditCompanies) Meta() admin.Meta { a.meta.Slug = "companies"; return a.meta }
func (a auditCompanies) Form() []field.Field {
	if a.shared {
		return a.form
	}
	return slices.Clone(a.form)
}
func (a auditCompanies) Table() []column.Column   { return a.table }
func (a auditCompanies) Actions() []action.Action { return a.actions }
func (a auditCompanies) Filters() []filter.Filter { return a.filters }

// as is who asks: the ?as= of the request stands in for a user.
func as(who string) func(*web.Request) bool {
	return func(r *web.Request) bool { return r.URL.Query().Get("as") == who }
}

func newAuditApp(t *testing.T, resources ...admin.Resource) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.ActivityLog = true
			c.Resources = resources
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
}

// orCompanies shows published companies and one by name, written the way
// anyone would write it.
type orCompanies struct {
	admin.Base[Company]
	soft bool
}

func (o orCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", SoftDeletes: o.soft}
}
func (orCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (orCompanies) Form() []field.Field    { return []field.Field{field.Text("name")} }
func (orCompanies) Query(_ *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	return q.WhereEq("published", true).OrWhere("name", "=", "Company 02")
}

// An OR in Query stays inside Query: the record asked for is the one that is
// opened, saved and deleted, and no other.
func TestAnORInQueryNeverReachesAnotherRecord(t *testing.T) {
	for _, soft := range []bool{false, true} {
		// A subtest each: a client's transaction ends with its test, and two
		// that add the same users would wait for each other.
		t.Run(fmt.Sprintf("soft deletes %v", soft), func(t *testing.T) {
			client := newAuthApp(t, func(c *admin.Config) {
				c.Resources = []admin.Resource{orCompanies{soft: soft}, Categories{}}
			})
			ids := seed(t, client, 5) // the 1st, 3rd and 5th are published
			signIn(t, client, "admin@example.com")

			client.GetJSON("/admin/api/r/companies").AssertJSONPath("total", 4.0)
			client.GetJSON(recordURL("companies", ids[3])).AssertNotFound()
			client.GetJSON(recordURL("companies", ids[4])).AssertOK().AssertJSONPath("data.name", "Company 05")
			client.PatchJSON(recordURL("companies", ids[4]), map[string]any{"name": "Renamed"}).AssertOK()
			client.PatchJSON(recordURL("companies", ids[3]), map[string]any{"name": "Not mine"}).AssertNotFound()
			client.DeleteJSON(recordURL("companies", ids[2])).AssertNoContent()
			client.DeleteJSON(recordURL("companies", ids[3])).AssertNotFound()

			rows, err := model.Query[Company]().OrderBy("id").Get(client.Context())
			if err != nil {
				t.Fatal(err)
			}
			var left []string
			for _, c := range rows {
				if c.DeletedAt == nil {
					left = append(left, c.Name)
				}
			}
			if want := []string{"Company 01", "Company 02", "Company 04", "Renamed"}; !slices.Equal(left, want) {
				t.Errorf("soft deletes %v: left %v, want %v", soft, left, want)
			}
			if soft {
				client.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": []any{ids[2]}}).AssertOK()
				client.AssertDatabaseHas("companies", db.Values{"id": ids[2], "deleted_at": nil})
			}
		})
	}
}

// strayCompanies forgets the query it is given.
type strayCompanies struct{ orCompanies }

func (strayCompanies) Query(*web.Request, *model.Builder[Company]) *model.Builder[Company] {
	return model.Query[Company]()
}

func TestNoQueryLeavesTheTenant(t *testing.T) {
	for _, res := range []admin.Resource{orCompanies{}, strayCompanies{}} {
		// A subtest each: a client's transaction ends with its test, and two
		// that add the same users would wait for each other.
		t.Run(fmt.Sprintf("%T", res), func(t *testing.T) {
			client := newAuthApp(t, withCityTenants, func(c *admin.Config) { c.Resources = []admin.Resource{res, Categories{}} })
			ids := seed(t, client, 5)
			signIn(t, client, "admin@example.com") // in Ankara: the 1st and the 4th
			if body := client.GetJSON("/admin/api/r/companies").AssertOK().Body; strings.Contains(body, "Company 02") || strings.Contains(body, "Company 03") {
				t.Errorf("%T lists another tenant's company: %s", res, body)
			}
			client.GetJSON(recordURL("companies", ids[1])).AssertNotFound()
		})
	}
}

// An app may keep its fields in a variable: one user's view of them leaves
// the list whole for the next.
func TestAHiddenFieldStaysForThoseWhoSeeIt(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		shared: true,
		form:   []field.Field{field.Text("tier").VisibleTo(as("boss")), field.Text("name")},
		table:  []column.Column{column.Text("name")},
	})
	for _, who := range []string{"boss", "", "boss"} {
		sees := strings.Contains(client.GetJSON("/admin/api/schema?as="+who).AssertOK().Body, `"name":"tier"`)
		if sees != (who == "boss") {
			t.Errorf("%q sees the tier: %v", who, sees)
		}
	}
}

// The log names a record by its first text field or not at all.
func TestTheLogNamesNoRecordByAHiddenField(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		form:  []field.Field{field.Text("name").VisibleTo(as("alice")), field.Text("notes").VisibleTo(as("bob"))},
		table: []column.Column{column.Text("city")},
	})
	id := seed(t, client, 1)[0]
	client.PatchJSON(recordURL("companies", id)+"?as=bob", map[string]any{"notes": "SECRETNOTE"}).AssertOK()
	if body := client.GetJSON("/admin/api/activity?as=alice").AssertOK().Body; strings.Contains(body, "SECRETNOTE") {
		t.Errorf("alice reads bob's field: %s", body)
	}
}

type secretCategories struct{ admin.Base[Category] }

func (secretCategories) Meta() admin.Meta { return admin.Meta{Slug: "categories"} }
func (secretCategories) Table() []column.Column {
	return []column.Column{column.Text("name").VisibleTo(as("boss"))}
}

// A column hidden in its own resource is no label in another's list, picker,
// export or import; the record can still be picked, by its number.
func TestAHiddenColumnIsNoLabel(t *testing.T) {
	client := newAuditApp(t, Companies{}, secretCategories{})
	cat := Category{Name: "HiddenCategory"}
	if err := model.Create(client.Context(), &cat); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &Company{Name: "A", City: "Bursa", CategoryID: &cat.ID}); err != nil {
		t.Fatal(err)
	}
	const picker = "/admin/api/r/companies/options/category_id"
	number := "#" + strconv.FormatInt(cat.ID, 10)
	for _, path := range []string{"/admin/api/r/companies", picker, "/admin/api/r/companies/export"} {
		if body := client.Get(path).AssertOK().Body; strings.Contains(body, "HiddenCategory") || !strings.Contains(body, number) {
			t.Errorf("%s: %s", path, body)
		}
		if body := client.Get(path + "?as=boss").AssertOK().Body; !strings.Contains(body, "HiddenCategory") {
			t.Errorf("%s hides it from the boss: %s", path, body)
		}
	}
	client.GetJSON(picker+"?q=Hidden").AssertJSONCount("data", 0)
	client.GetJSON(picker+"?q="+url.QueryEscape(number)).AssertJSONCount("data", 1)
}

// The default sort tells the order of a hidden column, and its name.
func TestAHiddenColumnDoesNotSortTheList(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		meta:  admin.Meta{DefaultSort: "tier"},
		form:  []field.Field{field.Text("name")},
		table: []column.Column{column.Text("name"), column.Text("tier").VisibleTo(as("boss"))},
	})
	for _, c := range [][2]string{{"A", "3"}, {"B", "1"}} {
		if err := model.Create(client.Context(), &Company{Name: c[0], City: "x", Tier: &c[1]}); err != nil {
			t.Fatal(err)
		}
	}
	client.GetJSON("/admin/api/r/companies").AssertJSONPath("data.0.name", "A").AssertJSONPath("sort", "")
	client.GetJSON("/admin/api/r/companies?as=boss").AssertJSONPath("data.0.name", "B").AssertJSONPath("sort", "tier")
	if strings.Contains(client.GetJSON("/admin/api/schema").Body, `"default_sort":"tier"`) {
		t.Error("the schema names the hidden column")
	}
}

// The log gives a reader their own entries, one page after another, and no
// count of the rest.
func TestTheLogCountsNothingItHides(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{BursaOnly{}}
		c.ActivityLog = true
	})
	signIn(t, client, "admin@example.com")
	for i := range 60 {
		city := "Ankara"
		if i%2 == 0 {
			city = "Bursa"
		}
		client.PostJSON("/admin/api/r/companies", map[string]any{"name": fmt.Sprint("N", i), "city": city}).AssertCreated()
	}
	signIn(t, client, "user@example.com")
	seen, before := 0, ""
	for page := 1; ; page++ {
		var got struct {
			Data  []struct{ Title string }
			Next  *int64
			Total *int64
		}
		if err := json.Unmarshal([]byte(client.GetJSON("/admin/api/activity?before="+before).AssertOK().Body), &got); err != nil {
			t.Fatal(err)
		}
		if got.Total != nil {
			t.Error("the log tells how many entries there are")
		}
		if page == 1 && len(got.Data) != 25 {
			t.Errorf("the first page holds %d entries, want 25", len(got.Data))
		}
		seen += len(got.Data)
		if got.Next == nil {
			break
		}
		before = strconv.FormatInt(*got.Next, 10)
	}
	if seen != 30 {
		t.Errorf("%d entries over all pages, want Bursa's 30", seen)
	}
}

func TestTheRoleMatrixHistoryOpens(t *testing.T) {
	client := newAuthApp(t, withRoles)
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/activity?resource=roles&record=1").AssertOK().AssertJSONCount("data", 0)
}

// A field behind a hidden field is hidden with it.
func TestAHiddenFieldUnlocksNoOther(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		form: []field.Field{
			field.Text("name"), field.Text("city"),
			field.Select("tier").Options([]string{"free", "pro"}),
			field.Text("notes").VisibleWhen("tier", "pro"),
			field.Text("color").VisibleWhen("notes", "open"),
		},
		table: []column.Column{column.Text("name")},
	})
	for tier, want := range map[string]any{"free": nil, "pro": "red"} {
		client.PostJSON("/admin/api/r/companies", map[string]any{"name": tier, "city": "x", "tier": tier, "notes": "open", "color": "red"}).AssertCreated()
		client.AssertDatabaseHas("companies", db.Values{"name": tier, "color": want})
	}
}

// The viewer of a shared dashboard learns nothing of a widget on what they
// may not see.
func TestASharedDashboardKeepsItsHiddenWidgets(t *testing.T) {
	client, owner, guest := newDashboardApp(t)
	id := jsonID(t, client.ActingAs(&owner).PostJSON("/admin/api/dashboards", map[string]any{"name": "S", "shared": true, "widgets": []any{
		map[string]any{"id": "w", "title": "Takings", "type": "stat", "resource": "products", "metric": "sum", "column": "price"},
	}}).AssertCreated())
	dashboard := fmt.Sprintf("/admin/api/dashboards/%d", id)
	client.ActingAs(&owner).GetJSON(dashboard).AssertJSONPath("widgets.0.column", "price")
	client.ActingAs(&owner).GetJSON(dashboard+"/data").AssertJSONPath("data.0.currency", "EUR")
	for _, path := range []string{dashboard, dashboard + "/data"} {
		body := client.ActingAs(&guest).GetJSON(path).AssertOK().Body
		for _, secret := range []string{"products", "price", "EUR", "sum"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s tells the guest %q: %s", path, secret, body)
			}
		}
	}
}

// One run takes all that is due, however much piled up.
func TestThePruneLeavesNoBacklog(t *testing.T) {
	client := newApp(t, allow)
	rows := make([]db.Values, 1100)
	for i := range rows {
		rows[i] = db.Values{"path": fmt.Sprintf("admin/companies/%d.png", i), "user_id": "1", "size": 1, "created_at": time.Now().UTC().Add(-48 * time.Hour)}
	}
	if err := db.Table("admin_uploads").Insert(client.Context(), rows...); err != nil {
		t.Fatal(err)
	}
	client.Command("admin:prune-uploads").AssertSuccessful().AssertErrorOutputContains("Deleted 1100 unused uploads.")
	client.AssertDatabaseCount("admin_uploads", 0)
}

// Files sent at the same moment share one quota.
func TestUploadsTogetherKeepToTheQuota(t *testing.T) {
	client := newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_UPLOAD_QUOTA_MB": "1"}))
	file := webtest.FakeImage("file", "l.png", 8, 8)
	file.Content = append(file.Content, make([]byte, 200<<10)...)
	var mu sync.Mutex
	stored := 0
	together(12, func(int) *webtest.Response {
		res := client.Upload("/admin/api/upload?resource=companies&field=logo", nil, file)
		mu.Lock()
		defer mu.Unlock()
		if res.Status == 201 {
			stored++
		}
		return res
	})
	if stored != 5 {
		t.Errorf("%d files of 200 KB stored under 1 MB, want 5", stored)
	}
	client.AssertDatabaseCount("admin_uploads", 5)
}

type auditUsers struct{ admin.Base[User] }

func (auditUsers) Meta() admin.Meta       { return admin.Meta{Slug: "users"} }
func (auditUsers) Table() []column.Column { return []column.Column{column.Text("name")} }
func (auditUsers) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Email("email"), field.Password("password")}
}

// A demo visitor changes no demo account through the app's own users
// resource; everyone else stays theirs to try, and the owner's to change.
func TestADemoVisitorKeepsTheDemoAccount(t *testing.T) {
	client := newAuthApp(t, withDemo, func(c *admin.Config) { c.Resources = append(c.Resources, auditUsers{}) })
	ids := map[string]int64{}
	for _, email := range []string{"admin@example.com", "user@example.com"} {
		u, err := model.Query[User]().WhereEq("email", email).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		ids[email] = u.ID
	}
	demo, other := recordURL("users", ids["admin@example.com"]), recordURL("users", ids["user@example.com"])

	signIn(t, client, "admin@example.com")
	client.PatchJSON(demo, map[string]any{"password": "hijacked1"}).AssertForbidden()
	client.PatchJSON(demo, map[string]any{"email": "mine@example.com"}).AssertForbidden()
	client.DeleteJSON(demo).AssertForbidden()
	client.PatchJSON(other, map[string]any{"name": "Renamed"}).AssertOK()
	signIn(t, client, "admin@example.com")
}

// The browser is known as the owner's only after the code as well.
func TestTheDeviceIsRememberedAfterTheCode(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, now)}).AssertOK()
	client.PostJSON("/admin/api/logout", nil)

	sets := func(res *webtest.Response) bool {
		return slices.ContainsFunc(res.Header["Set-Cookie"], func(c string) bool { return strings.HasPrefix(c, "admin_device=") })
	}
	if sets(client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)) {
		t.Error("the password alone makes the browser a known one")
	}
	if !sets(client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(setup.Secret, now.Add(30*time.Second))}).AssertOK()) {
		t.Error("a browser that showed the code is not remembered")
	}
}

// Spellings MySQL takes for the same address are one account's guesses.
func TestSpellingsOfAnEmailShareOneCount(t *testing.T) {
	client := newAuthApp(t)
	guess := func(i int, email string) *webtest.Response {
		return client.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", map[string]any{"email": email, "password": "nope"})
	}
	for i := range 30 {
		guess(i, "\u00e1dmin"+strings.Repeat("\u0301", i)+"@example.com").AssertJSONPath("errors.email.0.rule", "credentials")
	}
	guess(99, "adm\u00edn@example.com").AssertJSONPath("errors.email.0.rule", "throttled")
	guess(99, "ad\u0001min@example.com").AssertJSONPath("errors.email.0.rule", "throttled")
	guess(99, "user@example.com").AssertJSONPath("errors.email.0.rule", "credentials")
}

func TestAPasswordSentAsANumberIsItsDigits(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/profile", map[string]any{"password": 12345678, "current_password": "password"}).AssertOK()
	for password, want := range map[string]bool{"": false, "12345678": true} {
		if got := client.PostJSON("/app-login", map[string]any{"email": "admin@example.com", "password": password}).Status == 200; got != want {
			t.Errorf("signing in with %q: %v, want %v", password, got, want)
		}
	}
}

// A changed password ends the reset link asked for before it.
func TestAChangedPasswordEndsTheResetLink(t *testing.T) {
	client := newAuthApp(t, withResets, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	emails := mailtest.New(client)
	client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "admin@example.com"}).AssertOK()
	link, err := url.Parse(emails.Queued[auth.ResetPasswordEmail]()[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/profile", map[string]any{"password": "brand-new-1", "current_password": "password"}).AssertOK()
	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/password/reset", map[string]any{
		"token": strings.TrimPrefix(link.Path, "/admin/reset-password/"), "email": "admin@example.com",
		"password": "attacker-1", "password_confirmation": "attacker-1",
	}).AssertUnprocessable()
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "brand-new-1"}).AssertOK()
}

// A reset link that cannot be ended leaves the password as it was: the
// change fails, and neither the new password nor the link's works.
func TestAPasswordChangeFailsWhenTheResetLinkStays(t *testing.T) {
	client := newAuthApp(t, withResets, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	signIn(t, client, "admin@example.com")
	restore := admin.FailResetLinks(errors.New("cache down"))
	res := client.PatchJSON("/admin/api/profile", map[string]any{"password": "brand-new-1", "current_password": "password"})
	restore()
	if res.Status < 500 {
		t.Fatalf("the change answered %d, want a server error", res.Status)
	}
	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "brand-new-1"}).AssertUnprocessable()
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
}

// Changes to the settings and to accounts are in the log, by name only, for
// those who may open the page or hold the super role.
func TestTheLogHoldsSettingsAndAccounts(t *testing.T) {
	client := newAuthApp(t, withRoles, withTwoFactor, func(c *admin.Config) {
		c.Profile = admin.Profile[User]()
		c.Settings = []field.Field{field.Text("site_name")}
	})
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/settings", map[string]any{"site_name": "SECRETNAME"}).AssertOK()
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ada", "password": "brand-new-1", "current_password": "password"}).AssertOK()
	body := client.GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("data.0.action", "profile").AssertJSONPath("data.1.action", "settings").Body
	if strings.Contains(body, "SECRETNAME") || strings.Contains(body, "brand-new-1") {
		t.Errorf("the log holds the values: %s", body)
	}
	signIn(t, client, "user@example.com")
	client.GetJSON("/admin/api/activity").AssertJSONCount("data", 0)
}

func TestSavedViewsHaveAnEnd(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.SavedViews = true })
	signIn(t, client, "admin@example.com")
	save := func(i int) *webtest.Response {
		return client.PostJSON("/admin/api/views", map[string]any{"resource": "companies", "name": fmt.Sprint("v", i), "query": "sort=name"})
	}
	for i := range 50 {
		save(i).AssertCreated()
	}
	save(50).AssertUnprocessable().AssertJSONPath("errors.name.0.rule", "max_views")
	save(49).AssertCreated() // its own name again
}

// An error page inside the panel is no page to frame or to slip a <base>
// into either, whoever drew it.
func TestErrorPagesHaveAPolicy(t *testing.T) {
	policy := newApp(t, nil).Get("/admin/login").AssertServerError().Header.Get("Content-Security-Policy")
	for _, want := range []string{"frame-ancestors 'self'", "base-uri 'none'", "object-src 'none'"} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy %q lacks %s", policy, want)
		}
	}
}

func TestAnActionsRedirectStaysOnTheSite(t *testing.T) {
	to := ""
	client := newAuditApp(t, auditCompanies{
		form: []field.Field{field.Text("name")}, table: []column.Column{column.Text("name")},
		actions: []action.Action{action.Row("go", "Go").Handle(func(*web.Request, action.Input) (action.Result, error) { return action.Redirect(to), nil })},
	})
	id := seed(t, client, 1)[0]
	for path, want := range map[string]string{"/orders/7": "/orders/7", "/\t/evil.example": "", "/\n/evil.example": "", "//evil.example": ""} {
		to = path
		res := client.PostJSON("/admin/api/r/companies/actions/go", map[string]any{"ids": []any{id}}).AssertOK()
		var got struct{ Redirect string }
		if err := json.Unmarshal([]byte(res.Body), &got); err != nil || got.Redirect != want {
			t.Errorf("%q redirects to %q, want %q (%v)", path, got.Redirect, want, err)
		}
		if err := admin.Notify(client.Context(), 1, admin.Notification{Title: "x", URL: path}); want == "" && (err == nil || !strings.Contains(err.Error(), "link") && !strings.Contains(err.Error(), "URL")) {
			t.Errorf("a notification may link to %q: %v", path, err)
		}
	}
}
