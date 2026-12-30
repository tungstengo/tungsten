package admin_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
)

// Tests of promises in SECURITY.md that were kept but tried by nothing:
// taking the line out that keeps one left every other test green.

// turnOnTwoFactor turns it on for the signed-in user.
func turnOnTwoFactor(t *testing.T, client *laraveltest.Client, at time.Time) (secret string) {
	t.Helper()
	var setup struct{ Secret string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, at)}).AssertOK()
	return setup.Secret
}

// The note that a browser is known must be the panel's own: what it holds
// is no secret, a hash of an email anyone can make.
func TestAHandmadeDeviceCookieIsNoNote(t *testing.T) {
	client := newAuthApp(t)
	for i := range 30 {
		client.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "nope"})
	}
	sum := sha256.Sum256([]byte("admin-device:admin@example.com"))
	key := hex.EncodeToString(sum[:16])
	for _, cookie := range []string{key, `["` + key + `"]`} {
		client.WithCookie("admin_device", cookie).WithIP("192.0.2.200").
			PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).
			AssertJSONPath("errors.email.0.rule", "throttled")
	}
}

// Two requests that read the same unused code at once: one signs in.
func TestACodeIsClaimedOnce(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	if err := db.Table("admin_two_factor").Insert(client.Context(), db.Values{"user_id": "7", "secret": "x", "recovery": `["a","b"]`, "last_step": 10}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		if ok, err := admin.ClaimStep(client.Context(), "7", 11); err != nil || ok != want {
			t.Errorf("claim %d of a step: %v (%v), want %v", i+1, ok, err, want)
		}
		if ok, err := admin.ClaimRecovery(client.Context(), "7", `["a","b"]`, `["b"]`); err != nil || ok != want {
			t.Errorf("claim %d of a recovery code: %v (%v), want %v", i+1, ok, err, want)
		}
		if ok, err := admin.ClaimSetup(client.Context(), "7", "x", db.Values{"confirmed_at": time.Now()}); err != nil || ok != want {
			t.Errorf("claim %d of turning it on: %v (%v), want %v", i+1, ok, err, want)
		}
	}
}

// A code shown as one user is not one shown as another, though the session
// goes on.
func TestACodeCountsForTheUserWhoShowedIt(t *testing.T) {
	client := newAuthApp(t, withTwoFactor, func(c *admin.Config) { c.CanAccess = allow })
	now := time.Now()
	for _, email := range []string{"user@example.com", "admin@example.com"} {
		signIn(t, client, email)
		turnOnTwoFactor(t, client, now)
	}
	client.GetJSON("/admin/api/schema").AssertOK() // the admin has just shown theirs
	client.PostJSON("/app-login", map[string]any{"email": "user@example.com", "password": "password"}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertUnauthorized().AssertJSONPath("two_factor", true)
}

// Each heavy read has its limit, and says when to come back. Those of one
// kind share a count, so each is tried from an address of its own.
func TestEveryHeavyReadHasALimit(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{taggedCompanies{}, Categories{}}
		c.Dashboards = true
		c.Pages = []page.Page{page.New("reports", "Reports").Blocks(page.Markdown("x"))}
	})
	client.Freeze()
	signIn(t, client, "admin@example.com")
	board := jsonID(t, client.PostJSON("/admin/api/dashboards", map[string]any{"name": "Mine"}).AssertCreated())
	for i, c := range []struct {
		path  string
		limit int
	}{
		{"/admin/api/dashboard", 60},
		{"/admin/api/totals", 60},
		{"/admin/api/widgets", 60},
		{"/admin/api/pages/reports", 60},
		{fmt.Sprintf("/admin/api/dashboards/%d/data", board), 60},
		{"/admin/api/r/companies/export", 10},
		{"/admin/api/search?q=a", 120},
		{"/admin/api/r/companies?search=a", 120},
		{"/admin/api/r/companies?filter[city]=a", 120},
		{"/admin/api/r/companies/options/category_id?q=a", 120},
		{"/admin/api/tags/companies/topics?q=a", 120},
	} {
		there := client.WithIP(fmt.Sprintf("203.0.113.%d", i+1))
		for n := range c.limit {
			if res := there.GetJSON(c.path); res.Status != http.StatusOK {
				t.Fatalf("%s: request %d answers %d: %.200s", c.path, n+1, res.Status, res.Body)
			}
		}
		res := there.GetJSON(c.path)
		if wait := res.Header.Get("Retry-After"); res.Status != http.StatusTooManyRequests || wait == "" || wait == "0" {
			t.Errorf("%s: request %d answers %d, Retry-After %q", c.path, c.limit+1, res.Status, wait)
		}
	}
}

type taggedCompanies struct{ Companies }

func (taggedCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.BelongsTo("category_id", "categories"), field.Tags("topics").Shared()}
}

// A reset signs the account out everywhere, the browser of whoever made it
// necessary first of all.
func TestAResetEndsOpenSessions(t *testing.T) {
	client := newAuthApp(t, withResets)
	emails := mailtest.New(client)
	intruder := client.NewBrowser()
	signIn(t, intruder, "admin@example.com")
	intruder.GetJSON("/admin/api/schema").AssertOK()

	client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "admin@example.com"}).AssertOK()
	link, err := url.Parse(emails.Queued[auth.ResetPasswordEmail]()[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/api/password/reset", map[string]any{
		"token": strings.TrimPrefix(link.Path, "/admin/reset-password/"), "email": "admin@example.com",
		"password": "new-password", "password_confirmation": "new-password",
	}).AssertOK()
	intruder.GetJSON("/admin/api/schema").AssertUnauthorized()
}

// "Remember me" signs a browser in again without a password; a user with
// two-factor on still shows a code.
func TestARememberedBrowserStillShowsACode(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	now := time.Now()
	signIn(t, client, "admin@example.com")
	secret := turnOnTwoFactor(t, client, now)

	browser := client.NewBrowser()
	browser.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password", "remember": true}).AssertJSONPath("two_factor", true)
	browser.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(secret, now.Add(30*time.Second))}).AssertOK().
		AssertCookiePresent("remember_web")
	// The browser is closed and opened again: the session is gone.
	browser.SetCookie("laravel_session", "")
	browser.GetJSON("/admin/api/schema").AssertUnauthorized().AssertJSONPath("two_factor", true)
}

// What the policy says of the rest of a page: a form or a request that a
// slipped-in script or tag would send elsewhere.
func TestThePolicyKeepsFormsAndRequestsHere(t *testing.T) {
	policy := newApp(t, allow).Get("/admin").AssertOK().Header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self';", "form-action 'self';", "connect-src 'self';", "style-src 'self' 'nonce-"} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy %q lacks %q", policy, want)
		}
	}
}

// ruledCompanies asks a rule of the test's own for every operation.
type ruledCompanies struct {
	admin.Base[Company]
	can func(op admin.Op, c *Company) error
}

func (ruledCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies", Import: true} }
func (ruledCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (ruledCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Text("city"), field.BelongsTo("category_id", "categories")}
}
func (r ruledCompanies) Can(_ *web.Request, op admin.Op, c *Company) error { return r.can(op, c) }

// Can sees the record whenever there is one: the one about to be created
// with what the form holds, and the one to open.
func TestCanSeesTheRecord(t *testing.T) {
	client := newAuditApp(t, ruledCompanies{can: func(op admin.Op, c *Company) error {
		return auth.Allow(c == nil || c.City != "Ankara")
	}}, Categories{})
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "A", "city": "Ankara"}).AssertForbidden()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "B", "city": "Bursa"}).AssertCreated()
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name,city\nC,Ankara\n")).AssertForbidden()
	client.AssertDatabaseCount("companies", 1)

	ids := seed(t, client, 3) // in Ankara, İzmir and Bursa
	view := func(id int64) string { return fmt.Sprintf("/admin/api/view/companies/%d", id) }
	client.GetJSON(view(ids[0])).AssertForbidden()
	client.GetJSON(view(ids[1])).AssertOK()
	client.PatchJSON(recordURL("companies", ids[0]), map[string]any{"city": "Bursa"}).AssertForbidden()
	client.PatchJSON(recordURL("companies", ids[1]), map[string]any{"city": "Ankara"}).AssertForbidden()
	client.DeleteJSON(recordURL("companies", ids[0])).AssertForbidden()
	client.AssertDatabaseHas("companies", db.Values{"id": ids[0], "city": "Ankara"})
	client.AssertDatabaseHas("companies", db.Values{"id": ids[1], "city": "İzmir"})
}

// An import makes records: it needs the right to, as well as its own, and
// so does its template.
func TestAnImportNeedsTheRightToCreate(t *testing.T) {
	for _, refused := range []admin.Op{admin.OpCreate, admin.OpImport} {
		client := newAuditApp(t, ruledCompanies{can: func(op admin.Op, _ *Company) error { return auth.Allow(op != refused) }}, Categories{})
		client.Upload("/admin/api/r/companies/import?dry_run=1", nil, csvFile("name,city\nC,Ankara\n")).AssertForbidden()
		client.Get("/admin/api/r/companies/import/template").AssertForbidden()
	}
}

// closedCategories may be seen only where shown says, and by no one when
// closed.
type closedCategories struct {
	Categories
	closed bool
}

func (c closedCategories) Can(*web.Request, admin.Op, *Category) error { return auth.Allow(!c.closed) }
func (closedCategories) Query(_ *web.Request, q *model.Builder[Category]) *model.Builder[Category] {
	return q.WhereNe("name", "Hidden")
}

// A relation points only at what its user may see, whether the form names it
// by id or an import by its label.
func TestARelationPointsOnlyAtWhatIsSeen(t *testing.T) {
	for _, closed := range []bool{false, true} {
		client := newAuditApp(t, ruledCompanies{can: func(admin.Op, *Company) error { return nil }}, closedCategories{closed: closed})
		shown, hidden := Category{Name: "Shown"}, Category{Name: "Hidden"}
		for _, c := range []*Category{&shown, &hidden} {
			if err := model.Create(client.Context(), c); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []Category{shown, hidden} {
			may := !closed && c.Name == "Shown"
			res := client.PostJSON("/admin/api/r/companies", map[string]any{"name": c.Name, "city": "x", "category_id": c.ID})
			if got := res.Status == http.StatusCreated; got != may {
				t.Errorf("closed %v: a form points at %s: %d %s", closed, c.Name, res.Status, res.Body)
			}
			body := client.Upload("/admin/api/r/companies/import?dry_run=1", nil, csvFile("name,city,category_id\nA,x,"+c.Name+"\n")).Body
			if got := strings.Contains(body, `"errors":[]`); got != may {
				t.Errorf("closed %v: an import points at %s: %s", closed, c.Name, body)
			}
		}
	}
}

// A record is named in the log by a field its reader may see.
func TestTheLogKeepsAHiddenNameFromItsReader(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		form:  []field.Field{field.Text("name").VisibleTo(as("boss")), field.Text("notes")},
		table: []column.Column{column.Text("city")},
	})
	id := seed(t, client, 1)[0]
	client.PatchJSON(recordURL("companies", id)+"?as=boss", map[string]any{"name": "SECRETNAME"}).AssertOK()
	client.GetJSON("/admin/api/activity?as=boss").AssertJSONPath("data.0.title", "SECRETNAME")
	if body := client.GetJSON("/admin/api/activity").AssertOK().Body; strings.Contains(body, "SECRETNAME") {
		t.Errorf("the log tells the hidden name: %s", body)
	}
}

// A tenant taken from a user is gone from the session that had picked it.
func TestALostTenantIsLeftAtOnce(t *testing.T) {
	tenants := []admin.Tenant{{ID: "Ankara", Name: "Ankara"}, {ID: "Bursa", Name: "Bursa"}}
	client := newAuthApp(t, withCityTenants, func(c *admin.Config) {
		c.Tenancy.Of = func(*web.Request) []admin.Tenant { return tenants }
	})
	seed(t, client, 3)
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/tenant", map[string]any{"id": "Bursa"}).AssertOK()
	client.GetJSON("/admin/api/r/companies").AssertJSONPath("data.0.name", "Company 03")
	tenants = tenants[:1]
	client.GetJSON("/admin/api/r/companies").AssertJSONPath("data.0.name", "Company 01").AssertJSONPath("total", 1.0)
}

// Shared means shared within the tenant: in the list, to open and to read.
func TestDashboardsStayInTheirTenant(t *testing.T) {
	client := newAuthApp(t, withCityTenants, func(c *admin.Config) { c.Dashboards = true })
	signIn(t, client, "admin@example.com") // in Ankara
	id := jsonID(t, client.PostJSON("/admin/api/dashboards", map[string]any{"name": "Ankara's", "shared": true}).AssertCreated())
	board := fmt.Sprintf("/admin/api/dashboards/%d", id)
	client.GetJSON("/admin/api/dashboards").AssertJSONCount("data", 1)
	client.GetJSON(board).AssertOK()
	signIn(t, client, "user@example.com") // in Bursa
	client.GetJSON("/admin/api/dashboards").AssertJSONCount("data", 0)
	client.GetJSON(board).AssertNotFound()
	client.GetJSON(board + "/data").AssertNotFound()
}

// hiddenPrice is a product list whose price only Ada sees.
type hiddenPrice struct{ DashProducts }

func (hiddenPrice) Can(*web.Request, admin.Op, *Product) error { return nil }
func (hiddenPrice) Table() []column.Column {
	ada := func(r *web.Request) bool { u := auth.User[User](r); return u != nil && u.Name == "Ayşe Admin" }
	return []column.Column{column.Text("name"), column.Money("price").Currency("EUR").VisibleTo(ada)}
}

// A shared dashboard adds nothing up from a column its viewer may not see,
// though they may see the resource.
func TestASharedWidgetKeepsToTheViewersColumns(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{hiddenPrice{}}
		c.Dashboards = true
	})
	if err := model.Create(client.Context(), &Product{Name: "P", Price: 4242}); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "admin@example.com")
	id := jsonID(t, client.PostJSON("/admin/api/dashboards", map[string]any{"name": "S", "shared": true, "widgets": []any{
		map[string]any{"id": "w", "type": "stat", "resource": "products", "metric": "sum", "column": "price"},
	}}).AssertCreated())
	data := fmt.Sprintf("/admin/api/dashboards/%d/data", id)
	client.GetJSON(data).AssertJSONPath("data.0.data.value", 4242.0)
	signIn(t, client, "user@example.com")
	if body := client.GetJSON(data).AssertJSONPath("data.0.failed", true).Body; strings.Contains(body, "4242") {
		t.Errorf("the viewer reads the hidden price: %s", body)
	}
}

// An upload goes in a record only by the hand that made it, in the field it
// was made for.
func TestAnUploadIsItsUsersAndItsFields(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.CanAccess = allow })
	signIn(t, client, "admin@example.com")
	upload := func(field string) string {
		return jsonField(t, client.Upload("/admin/api/upload?resource=companies&field="+field, nil, webtest.FakeImage("file", "l.png", 8, 8)).AssertCreated(), "path")
	}
	save := func(name, field, path string) *webtest.Response {
		return client.PostJSON("/admin/api/r/companies", map[string]any{"name": name, "city": "Bursa", field: path})
	}
	save("Its own", "logo", upload("logo")).AssertCreated()
	save("Another field's", "logo", upload("brochure")).AssertUnprocessable().AssertJSONPath("errors.logo.0.rule", "file_path")
	mine := upload("logo")
	signIn(t, client, "user@example.com")
	save("Another user's", "logo", mine).AssertUnprocessable().AssertJSONPath("errors.logo.0.rule", "file_path")
	save("The app's own", "logo", "admin/companies/secret.png").AssertUnprocessable().AssertJSONPath("errors.logo.0.rule", "file_path")
}

// closedTags is a resource with shared tags that no one may view.
type closedTags struct{ taggedCompanies }

func (closedTags) Can(*web.Request, admin.Op, *Company) error { return auth.Deny("Closed.") }

func TestTagSuggestionsNeedTheRightToView(t *testing.T) {
	newAuditApp(t, closedTags{}, Categories{}).GetJSON("/admin/api/tags/companies/topics?q=a").AssertForbidden()
	newAuditApp(t, taggedCompanies{}, Categories{}).GetJSON("/admin/api/tags/companies/topics?q=a").AssertOK()
}

// Uploading writes to the disk: it is for those who may save a record.
func TestAnUploadNeedsTheRightToSave(t *testing.T) {
	file := webtest.FakeImage("file", "l.png", 8, 8)
	for op, may := range map[admin.Op]bool{admin.OpView: false, admin.OpCreate: true, admin.OpUpdate: true} {
		client := newAuditApp(t, loadedCompanies{ruledCompanies{can: func(asked admin.Op, _ *Company) error { return auth.Allow(asked == op) }}}, Categories{})
		res := client.Upload("/admin/api/upload?resource=companies&field=logo", nil, file)
		if got := res.Status == http.StatusCreated; got != may || (!may && res.Status != http.StatusForbidden) {
			t.Errorf("with %s alone: %d %s", op, res.Status, res.Body)
		}
	}
}

type loadedCompanies struct{ ruledCompanies }

func (loadedCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.File("logo")}
}

// Wrong codes are counted over a day as well: five a minute for days would
// find one in the end.
func TestWrongCodesHaveADaysLimit(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	secret := turnOnTwoFactor(t, client, time.Now())
	client.Freeze()
	var at time.Duration
	try := func(code string) *webtest.Response {
		browser := client.NewBrowser()
		browser.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
		return browser.PostJSON("/admin/api/login/two-factor", map[string]any{"code": code})
	}
	for i := range 30 {
		if i%5 == 0 {
			client.Travel(2 * time.Minute)
			at += 2 * time.Minute
		}
		try("000000").AssertJSONPath("errors.code.0.rule", "two_factor")
	}
	// The next minute's five are not there; a try comes back every 48 minutes.
	client.Travel(2 * time.Minute)
	at += 2 * time.Minute
	try(admin.TOTPCode(secret, time.Now().Add(at))).AssertJSONPath("errors.code.0.rule", "throttled")
	client.Travel(48 * time.Minute)
	at += 48 * time.Minute
	try(admin.TOTPCode(secret, time.Now().Add(at))).AssertOK()
}

func TestAnImportHoldsFiveThousandRows(t *testing.T) {
	client := newAuditApp(t, ruledCompanies{can: func(admin.Op, *Company) error { return nil }}, Categories{})
	send := func(rows int) *webtest.Response {
		return client.Upload("/admin/api/r/companies/import?dry_run=1", nil, csvFile("name,city\n"+strings.Repeat("A,x\n", rows)))
	}
	send(5001).AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "max_rows").AssertJSONPath("errors.file.0.value", 5000.0)
	send(5000).AssertOK()
}

func TestAnExportHasAnEnd(t *testing.T) {
	defer admin.SetExportLimit(3)()
	client := newAuditApp(t, Companies{}, Categories{})
	seed(t, client, 5)
	body := client.Get("/admin/api/r/companies/export").AssertOK().Body
	if n := strings.Count(body, "Company 0"); n != 3 {
		t.Errorf("%d rows past a limit of 3: %s", n, body)
	}
}

// A saved view is its user's: no one else lists or deletes it.
func TestSavedViewsAreTheirUsers(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.SavedViews = true; c.CanAccess = allow })
	signIn(t, client, "admin@example.com")
	id := jsonID(t, client.PostJSON("/admin/api/views", map[string]any{"resource": "companies", "name": "Mine", "query": "sort=name"}).AssertCreated())
	signIn(t, client, "user@example.com")
	client.GetJSON("/admin/api/views?resource=companies").AssertOK().AssertJSONCount("data", 0)
	client.DeleteJSON(fmt.Sprintf("/admin/api/views/%d", id)).AssertNotFound()
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/views?resource=companies").AssertJSONCount("data", 1)
}

// New recovery codes are a way in: a session left open does not make them.
func TestNewRecoveryCodesAskForThePassword(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	turnOnTwoFactor(t, client, time.Now())
	client.PostJSON("/admin/api/two-factor/recovery-codes", map[string]any{"password": "nope"}).
		AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "current_password")
	client.PostJSON("/admin/api/two-factor/recovery-codes", map[string]any{"password": "password"}).AssertOK().AssertJSONCount("recovery_codes", 8)
}

// A dashboard is its owner's until they share it.
func TestADashboardIsPrivateUntilShared(t *testing.T) {
	client, owner, guest := newDashboardApp(t)
	id := jsonID(t, client.ActingAs(&owner).PostJSON("/admin/api/dashboards", map[string]any{"name": "Mine"}).AssertCreated())
	board := fmt.Sprintf("/admin/api/dashboards/%d", id)
	client.ActingAs(&guest).GetJSON("/admin/api/dashboards").AssertJSONCount("data", 0)
	client.ActingAs(&guest).GetJSON(board).AssertNotFound()
	client.ActingAs(&owner).PatchJSON(board, map[string]any{"shared": true}).AssertOK()
	client.ActingAs(&guest).GetJSON("/admin/api/dashboards").AssertJSONCount("data", 1)
	client.ActingAs(&guest).PatchJSON(board, map[string]any{"name": "Taken"}).AssertForbidden()
	client.ActingAs(&guest).DeleteJSON(board).AssertForbidden()
}

// Someone filling an account's count is told of in the log, by its email.
func TestAFilledAccountCountIsLogged(t *testing.T) {
	client := newAuthApp(t)
	var log strings.Builder
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelWarn})))
	defer slog.SetDefault(was)
	for i := range 30 {
		if i == 29 && strings.Contains(log.String(), "held for an hour") {
			t.Error("the count is said to be full before it is")
		}
		client.WithIP(fmt.Sprintf("192.0.2.%d", i+1)).PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "nope"})
	}
	if got := log.String(); !strings.Contains(got, "level=WARN") || !strings.Contains(got, "held for an hour") || !strings.Contains(got, "admin@example.com") {
		t.Errorf("the log says %q", got)
	}
}

// A picture waits for room rather than being decoded beside a large one.
func TestAPictureWaitsForRoom(t *testing.T) {
	client := newGiftApp(t)
	path := uploadPhoto(t, client, 800, 600)
	release := admin.HoldDecoding()
	saved := make(chan int, 1)
	go func() {
		saved <- client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Box", "photos": []map[string]any{{"path": path}}}).Status
	}()
	select {
	case status := <-saved:
		release()
		t.Fatalf("the save did not wait: %d", status)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	if status := <-saved; status != http.StatusCreated {
		t.Errorf("the save answers %d once there is room", status)
	}
}

// An account the panel refuses is signed out again after its code too: the
// session must not linger, signed in, beside the refusal.
func TestARefusedAccountIsSignedOutAfterItsCode(t *testing.T) {
	open := true
	client := newAuthApp(t, withTwoFactor, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(open && auth.User[User](r) != nil) }
	})
	now := time.Now()
	signIn(t, client, "user@example.com")
	secret := turnOnTwoFactor(t, client, now)
	client.PostJSON("/admin/api/logout", nil)
	open = false
	client.PostJSON("/admin/api/login", map[string]any{"email": "user@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(secret, now.Add(30*time.Second))}).AssertForbidden()
	client.GetJSON("/admin/api/me").AssertUnauthorized() // signed in, it would be a 403
}
