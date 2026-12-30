package admin_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// These hold what the panel did and no test would have noticed it stop doing:
// each fails when the check it is named after is taken out.

// A record whose related record is gone can still be opened and mended.
func TestARecordOutlivesWhatItBelongsTo(t *testing.T) {
	client := newApp(t, allow)
	id := seed(t, client, 1)[0]
	if _, err := model.Query[Company]().WhereEq("id", id).Update(client.Context(), db.Values{"category_id": 99}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON(recordURL("companies", int64(id))).AssertOK().AssertJSONPath("data.category_id", 99).AssertJSONMissingPath("labels.category_id")
}

// Only the files of a record have addresses.
func TestOnlyFilesHaveAddresses(t *testing.T) {
	client := newApp(t, allow)
	id := seed(t, client, 1)[0]
	if _, err := model.Query[Company]().WhereEq("id", id).Update(client.Context(), db.Values{"logo": "logos/a.png"}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON(recordURL("companies", int64(id))).AssertOK().AssertJSONCount("urls", 1).AssertJSONPathWhere("urls.logo", func(s string) bool { return strings.HasSuffix(s, "logos/a.png") })
	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONMissingPath("labels.name")
}

// A change made past the panel is in no log: the conflict names nobody.
func TestAConflictWithAChangeNobodyLogged(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.ActivityLog = true })
	signIn(t, client, "admin@example.com")
	id := seed(t, client, 1)[0]
	client.PatchJSON(recordURL("companies", int64(id)), map[string]any{"name": "Mine", "_version": "2020-01-01T00:00:00Z"}).
		AssertStatus(http.StatusConflict).AssertJSONMissingPath("changed_by")
}

func TestThePasswordPagesNeedNoSignIn(t *testing.T) {
	client := newAuthApp(t, withResets)
	for _, page := range []string{"/admin/forgot-password", "/admin/reset-password/abc?email=a@example.com"} {
		if at := client.Get(page).AssertOK().Request.URL.Path; at != strings.Split(page, "?")[0] {
			t.Errorf("%s leads to %s", page, at)
		}
	}
	// Who is signed in has no use for them.
	signIn(t, client, "admin@example.com")
	client.Get("/admin/forgot-password").AssertRedirect("/admin")
}

// What a panel does without has no address either.
func TestWhatIsOffIsNotFound(t *testing.T) {
	client := newAuthApp(t)
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/roles").AssertNotFound()
	for _, step := range []string{"enable", "confirm", "disable", "recovery-codes"} {
		client.PostJSON("/admin/api/two-factor/"+step, map[string]any{"password": "password", "code": "000000"}).AssertNotFound()
	}
}

// Who is signed in but may not use the panel gets a refusal and none of the
// panel's own page.
func TestARefusalIsNotThePanel(t *testing.T) {
	client := newAuthApp(t)
	client.PostJSON("/app-login", map[string]any{"email": "user@example.com", "password": "password"}).AssertOK()
	client.Get("/admin").AssertForbidden().AssertDontSee("data-boot").AssertDontSee("_assets")
	client.GetJSON("/admin/api/me").AssertForbidden().AssertJSONMissingPath("banners")
}

func TestTheLogSaysThatAPasswordChanged(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	signIn(t, client, "admin@example.com")
	client.PatchJSON("/admin/api/profile", map[string]any{"password": "brand-new-1", "current_password": "password"}).AssertOK()
	client.PatchJSON("/admin/api/profile", map[string]any{"name": "Ada"}).AssertOK()
	changes, err := db.Table("admin_activity").WhereEq("action", "profile").OrderBy("id").Pluck[string](client.Context(), "changes")
	if err != nil || len(changes) != 2 || !strings.Contains(changes[0], `"password"`) || strings.Contains(changes[1], `"password"`) {
		t.Errorf("the log says %q, %v", changes, err)
	}
}

// An authenticator app lists the account under its email.
func TestTheAuthenticatorNamesTheAccount(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	var setup struct{ URI string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
		t.Fatal(err)
	}
	uri, err := url.Parse(setup.URI)
	if err != nil || !strings.HasSuffix(uri.Path, ":admin@example.com") {
		t.Errorf("the code is for %q, %v", setup.URI, err)
	}
}

// An account deleted between the password and the code is not signed in.
func TestTheCodeOfADeletedAccount(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	secret := turnOnTwoFactor(t, client, time.Now())
	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
	if _, err := model.Query[User]().WhereEq("email", "admin@example.com").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	res := client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(secret, time.Now().Add(30*time.Second))})
	if res.Status < 400 || res.Status >= 500 {
		t.Errorf("it answers %d", res.Status)
	}
	client.GetJSON("/admin/api/me").AssertUnauthorized()
}

func TestTheFirstTenantCanBeAskedFor(t *testing.T) {
	client := newAuthApp(t, withCityTenants, withAsker(keyed))
	client.WithToken("admin@example.com").WithHeader("X-Tenant", "Ankara").GetJSON("/admin/plugins/asker/whoami").
		AssertOK().AssertJSONPath("tenant", "Ankara")
}

// trashedCompanies' trash is for managers.
type trashedCompanies struct{ auditCompanies }

func (trashedCompanies) Can(r *web.Request, op admin.Op, _ *Company) error {
	return auth.Allow(op != admin.OpRestore && op != admin.OpForceDelete || as("boss")(r))
}

func TestTheTrashIsCountedForWhoMayOpenIt(t *testing.T) {
	client := newAuditApp(t, trashedCompanies{auditCompanies{
		meta: admin.Meta{SoftDeletes: true}, form: []field.Field{field.Text("name")}, table: []column.Column{column.Text("name")},
	}})
	id := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada"}).AssertCreated())
	client.DeleteJSON(recordURL("companies", id)).AssertSuccessful()
	client.GetJSON("/admin/api/r/companies/counts").AssertOK().AssertJSONPath("all", 0).AssertJSONMissingPath("trash")
	client.GetJSON("/admin/api/r/companies/counts?as=boss").AssertOK().AssertJSONPath("trash", 1)
}

// A filter may stand on a pool under a name that no field has.
func TestAFilterSuggestsItsPoolsTags(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		form: []field.Field{field.Text("name"), field.Tags("topics").Shared()}, table: []column.Column{column.Text("name")},
		filters: []filter.Filter{filter.Tags("subjects", "topics"), filter.Text("city")},
	})
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "topics": "urgent"}).AssertCreated()
	client.GetJSON("/admin/api/tags/companies/subjects").AssertOK().AssertJSONPath("data.0.name", "urgent")
	client.GetJSON("/admin/api/tags/companies/city").AssertNotFound()
}

func TestADashboardIsChecked(t *testing.T) {
	client, owner, _ := newDashboardApp(t)
	ada := client.ActingAs(&owner)
	stat := func(change map[string]any) map[string]any {
		w := map[string]any{"id": "all", "title": "Products", "type": "stat", "resource": "products", "metric": "count"}
		for k, v := range change {
			w[k] = v
		}
		return map[string]any{"name": "Mine", "widgets": []any{w}}
	}
	long := strings.Repeat("ş", 81)
	for name, c := range map[string]struct {
		body map[string]any
		rule string
	}{
		"no name":       {map[string]any{"name": "  "}, "required"},
		"a long name":   {map[string]any{"name": long}, "max_length"},
		"no such type":  {stat(map[string]any{"type": "pie"}), "widget_type"},
		"no such count": {stat(map[string]any{"metric": "median"}), "widget_type"},
		"a long label":  {stat(map[string]any{"title": long}), "max_length"},
		"a long id":     {stat(map[string]any{"id": long[:82]}), "max_length"},
	} {
		if body := ada.PostJSON("/admin/api/dashboards", c.body).AssertUnprocessable().Body; !strings.Contains(body, `"`+c.rule+`"`) {
			t.Errorf("%s: %s, want the rule %s", name, body, c.rule)
		}
	}
	ada.PostJSON("/admin/api/dashboards", stat(map[string]any{"title": long[:160], "id": long[:80]})).AssertCreated()
}

type undeletable struct{ admin.Base[Category] }

func (undeletable) Meta() admin.Meta {
	return admin.Meta{Slug: "categories", SoftDeletes: true}
}
func (undeletable) Table() []column.Column { return []column.Column{column.Text("name")} }

func TestATrashNeedsItsColumn(t *testing.T) {
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{admin.New(func(c *admin.Config) {
		c.Resources = []admin.Resource{undeletable{}}
	})}})
	if err == nil || !strings.Contains(err.Error(), "has no deleted_at field") {
		t.Fatalf("the panel starts with a trash that Category has no column for: %v", err)
	}
}

// One column names no separator: the file is read with commas, as the
// export writes it, and a semicolon stays in the name.
func TestAFileOfOneColumn(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		meta: admin.Meta{Import: true}, form: []field.Field{field.Text("name")}, table: []column.Column{column.Text("name")},
	})
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name\nSmith; Sons\n")).AssertOK().AssertJSONPath("imported", 1)
	client.AssertDatabaseHas("companies", db.Values{"name": "Smith; Sons"})
}

func TestAnEmptySignInAsksForBoth(t *testing.T) {
	client := newAuthApp(t)
	client.PostJSON("/admin/api/login", map[string]any{"email": " "}).AssertUnprocessable().
		AssertJSONPath("errors.email.0.rule", "required").AssertJSONPath("errors.password.0.rule", "required").AssertJSONCount("errors.email", 1)
}

func TestADashboardIsRenamed(t *testing.T) {
	client, owner, guest := newDashboardApp(t)
	ada := client.ActingAs(&owner)
	id := jsonID(t, ada.PostJSON("/admin/api/dashboards", map[string]any{"name": "Mine"}).AssertCreated())
	one := fmt.Sprintf("/admin/api/dashboards/%d", id)
	ada.PatchJSON(one, map[string]any{"name": " Sales "}).AssertSuccessful()
	ada.GetJSON("/admin/api/dashboards").AssertJSONPath("data.0.name", "Sales")
	client.ActingAs(&guest).PatchJSON(one, map[string]any{"name": "Theirs"}).AssertClientError()
	ada.PatchJSON(one, map[string]any{"shared": true}).AssertSuccessful()
	ada.GetJSON("/admin/api/dashboards").AssertJSONPath("data.0.name", "Sales")
}

// A file two records show outlives the first of them.
func TestAFileInUseIsKept(t *testing.T) {
	client := newGiftApp(t)
	path := uploadPhoto(t, client, 50, 50)
	gift := func(name string) int64 {
		return jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": name}).AssertCreated())
	}
	first, second := gift("Mug"), gift("Pen")
	for _, id := range []int64{first, second} {
		if _, err := admin.AddMedia(client.Context(), admin.NewMedia{Resource: "gifts", RecordID: id, Collection: "photos", Disk: "public", Path: path}); err != nil {
			t.Fatal(err)
		}
	}
	client.DeleteJSON(recordURL("gifts", first)).AssertSuccessful()
	client.Disk("public").AssertExists(path)
	client.DeleteJSON(recordURL("gifts", second)).AssertSuccessful()
	client.Disk("public").AssertMissing(path)
}

func TestRolesHaveNamesOfTheirOwn(t *testing.T) {
	of := func(*web.Request) []string { return nil }
	for name, list := range map[string][]admin.Role{
		"no name":   {{Name: ""}},
		"twice":     {{Name: "clerk"}, {Name: "clerk"}},
		"the owner": {{Name: "owner"}},
	} {
		_, err := laravel.New(laravel.Options{Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.Resources = []admin.Resource{Categories{}, Companies{}}
			c.Roles = &admin.Roles{Of: of, Super: "owner", List: list}
		})}})
		if err == nil || !strings.Contains(err.Error(), "is empty, repeated or the Super role") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Two records whose names differ in case alone are told apart by the file.
func TestAnImportTakesTheNameAsWritten(t *testing.T) {
	client := newImportApp(t)
	upper, exact := category(t, client, "BISTRO"), category(t, client, "Tea")
	client.Upload("/admin/api/r/companies/import", nil, csvFile("company;city;category\nAda;Ankara;tea\nBora;Ankara;bistro\n")).AssertOK().AssertJSONPath("imported", 2)
	client.AssertDatabaseHas("companies", db.Values{"name": "Ada", "category_id": exact})
	client.AssertDatabaseHas("companies", db.Values{"name": "Bora", "category_id": upper})
}

// Counts are kept for a while, but who adds a record sees it counted.
func TestAUsersOwnRecordIsCounted(t *testing.T) {
	client := newAuthApp(t)
	signIn(t, client, "admin@example.com")
	seed(t, client, 2)
	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 2)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Mine", "city": "Ankara", "owner_password": "secret-1"}).AssertCreated()
	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 3)
	client.GetJSON("/admin/api/r/companies/counts").AssertOK().AssertJSONPath("all", 3)
}

func TestARepeaterAsksForItsFewest(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		form:  []field.Field{field.Text("name"), field.Repeater("notes").MinItems(2).Schema(field.Text("day"))},
		table: []column.Column{column.Text("name")},
	})
	hours := func(days ...string) map[string]any {
		items := []any{}
		for _, d := range days {
			items = append(items, map[string]any{"day": d})
		}
		return map[string]any{"name": "Ada", "notes": items}
	}
	client.PostJSON("/admin/api/r/companies", hours("Mon")).AssertUnprocessable().
		AssertJSONPath("errors.notes.0.rule", "min_items").AssertJSONPath("errors.notes.0.value", 2)
	client.PostJSON("/admin/api/r/companies", hours("Mon", "Tue")).AssertCreated()
}

// switchTo makes the session another user's, as an impersonation does.
func switchTo[U auth.Authenticatable](r *web.Request) *web.Response {
	u, err := model.Query[U]().WhereEq("id", r.PathValue("id")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &u, false); err != nil {
		return web.Fail(err)
	}
	admin.PassedTwoFactor(r)
	return web.JSON(map[string]bool{"ok": true})
}

// owesCode turns the panel's two-factor sign-in on for a user.
func owesCode(t *testing.T, client *laraveltest.Client, id int64) {
	t.Helper()
	if err := db.Table("admin_two_factor").Insert(client.Context(), map[string]any{
		"user_id": fmt.Sprint(id), "secret": "unused", "last_step": 0, "confirmed_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
}

// A code counts for who showed it: whoever signs in after them, in the same
// browser and without a sign-out between, has shown none to pass on.
func TestACodeIsNotLeftToTheNextUser(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	if _, err := db.Table("users").WhereEq("email", "user@example.com").Update(client.Context(), db.Values{"is_admin": true}); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now())}).AssertOK()
	owesCode(t, client, 2)
	client.PostJSON("/switch/2", nil).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK() // the code shown is passed on

	if _, err := db.Table("admin_two_factor").WhereEq("user_id", "2").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "user@example.com")
	client.GetJSON("/admin/api/schema").AssertOK()
	client.PostJSON("/switch/1", nil).AssertOK()
	client.GetJSON("/admin/api/schema").AssertUnauthorized().AssertJSONPath("two_factor", true)
}

// The code of Laravel's own two-factor sign-in is one shown, too.
func TestLaravelsCodeIsPassedOn(t *testing.T) {
	client, credentials := newHolderApp(t, func(c *admin.Config) { c.TwoFactor = admin.TwoFactor[Holder]() })
	owesCode(t, client, 3)
	client.PostJSON("/admin/api/login", password("admin@example.com")).AssertOK().AssertJSONPath("two_factor", true)
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": credentials.CurrentCode(client.Context())}).AssertOK()
	client.PostJSON("/switch/3", nil).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK()
}

// Who signs in and walks away before the panel asks for anything is timed
// out from the sign-in on.
func TestTheIdleClockStartsAtTheSignIn(t *testing.T) {
	client := newAuthApp(t, withIdleTimeout)
	client.Freeze()
	signIn(t, client, "admin@example.com")
	client.Travel(14 * time.Minute)
	client.GetJSON("/admin/api/me").AssertOK()

	client.PostJSON("/admin/api/logout", nil).AssertOK()
	signIn(t, client, "admin@example.com")
	client.Travel(16 * time.Minute)
	client.GetJSON("/admin/api/me").AssertUnauthorized().AssertJSONPath("idle", true)
}
