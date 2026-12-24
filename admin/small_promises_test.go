package admin_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
	"github.com/tungstengo/tungsten/admin/page"
)

// appWith is a panel with these resources that anyone may open.
func appWith(t *testing.T, env map[string]string, resources ...admin.Resource) *laraveltest.Client {
	t.Helper()
	if env == nil {
		env = map[string]string{}
	}
	env["DATABASE_URL"] = testDatabaseURL()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = resources
		})},
	}, laraveltest.Env(env), resetIDs, laraveltest.RefreshDatabase)
}

type pricedProducts struct{ Products }

func (pricedProducts) Filters() []filter.Filter {
	return []filter.Filter{filter.NumberRange("price"), filter.NumberRange("id")}
}

// A number range over a Money column is in amounts, as the list shows them,
// not in the cents the column keeps.
func TestARangeOverAmounts(t *testing.T) {
	client := appWith(t, nil, pricedProducts{})
	for name, cents := range map[string]int64{"Tea": 350, "Pot": 1250, "Set": 125000} {
		if err := model.Create(client.Context(), &Product{Name: name, Price: cents}); err != nil {
			t.Fatal(err)
		}
	}
	client.GetJSON("/admin/api/schema").AssertJSONPath("resources.0.filters.0.currency", "EUR").AssertJSONMissingPath("resources.0.filters.1.currency")
	for query, want := range map[string]int{
		"filter[price][min]=12.50":                          2,
		"filter[price][min]=12.51":                          1,
		"filter[price][max]=12.50":                          2,
		"filter[price][min]=3.50&filter[price][max]=3.5":    1,
		"filter[price][min]=1250.00":                        1,
		"filter[price][min]=twelve":                         3,
		"filter[price][min]=1&filter[price][max]=1%2C250.0": 3,
	} {
		client.GetJSON("/admin/api/r/products?"+query).AssertOK().AssertJSONPath("total", want)
	}
}

type countedGifts struct{ admin.Base[Product] }

func (countedGifts) Meta() admin.Meta       { return admin.Meta{Slug: "products"} }
func (countedGifts) Table() []column.Column { return []column.Column{column.Text("name")} }
func (countedGifts) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.Tags("opens").MinItems(2).MaxItems(3),
		field.CheckboxList("features").Options(features).MinItems(1),
		field.Tags("topics").Shared().MinItems(1).MaxItems(2),
	}
}

// MinItems and MaxItems hold for every field that keeps a list.
func TestEveryListHasItsBounds(t *testing.T) {
	client := appWith(t, nil, countedGifts{})
	fine := map[string]any{"name": "Tea", "opens": "a, b", "features": []any{"wifi"}, "topics": "Vegan"}
	client.PostJSON("/admin/api/r/products", fine).AssertCreated()
	for _, bad := range []struct {
		field, rule string
		value       any
		n           float64
	}{
		{"opens", "min_items", "a", 2},
		{"opens", "max_items", "a, b, c, d", 3},
		{"opens", "min_items", "", 2},
		{"features", "min_items", []any{}, 1},
		{"topics", "min_items", "", 1},
		{"topics", "max_items", "a, b, c", 2},
	} {
		body := map[string]any{}
		for k, v := range fine {
			body[k] = v
		}
		body[bad.field] = bad.value
		client.PostJSON("/admin/api/r/products", body).AssertUnprocessable().
			AssertJSONPath("errors."+bad.field+".0.rule", bad.rule).AssertJSONPath("errors."+bad.field+".0.value", bad.n)
	}
	// Repeated values count once, as they are kept.
	repeated := map[string]any{"name": "Tea", "opens": "a, a", "features": []any{"wifi"}, "topics": "Vegan"}
	client.PostJSON("/admin/api/r/products", repeated).AssertUnprocessable().AssertJSONPath("errors.opens.0.rule", "min_items")
}

type boundCompanies struct{ ManyCompanies }

func (boundCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.BelongsToMany("features", "features").Through("company_feature", "company_id", "feature_id").MinItems(1).MaxItems(2),
	}
}

func TestLinksHaveTheirBounds(t *testing.T) {
	client := appWith(t, nil, boundCompanies{}, Features{})
	ids := make([]any, 3)
	for i := range ids {
		f := Feature{Name: fmt.Sprint("F", i)}
		if err := model.Create(client.Context(), &f); err != nil {
			t.Fatal(err)
		}
		ids[i] = f.ID
	}
	send := func(links []any) *webtest.Response {
		return client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "features": links})
	}
	send([]any{}).AssertUnprocessable().AssertJSONPath("errors.features.0.rule", "min_items").AssertJSONPath("errors.features.0.value", 1.0)
	send(ids).AssertUnprocessable().AssertJSONPath("errors.features.0.rule", "max_items").AssertJSONPath("errors.features.0.value", 2.0)
	send(ids[:2]).AssertCreated()
}

type pooledCompanies struct{ admin.Base[Company] }

func (pooledCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (pooledCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (pooledCompanies) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Text("city"), field.Tags("topics").Shared("company")}
}

// TagsOf reads a record's tags outside the panel too, where no tenant is
// chosen: a public page, a job.
func TestTagsOfOutsideThePanelInATenant(t *testing.T) {
	client := newAuthApp(t, withCityTenants, func(c *admin.Config) { c.Resources = []admin.Resource{pooledCompanies{}} })
	signIn(t, client, "user@example.com") // in Bursa
	id := jsonID(t, client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Old Mill", "topics": "Bread, Organic"}).AssertCreated())
	got, err := admin.TagsOf(client.Context(), "companies", id, "company")
	if err != nil || !slices.Equal(got, []string{"Bread", "Organic"}) {
		t.Errorf("TagsOf by the pool's name = %v, %v", got, err)
	}
	if got, _ := admin.TagsOf(client.Context(), "companies", id, "topics"); len(got) != 0 {
		t.Errorf("another pool gave %v", got)
	}
}

// ownRecords refuses the record named Closed, which its list still shows.
type ownRecords struct{ admin.Base[Company] }

func (ownRecords) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (ownRecords) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Text("city").Sortable()}
}
func (ownRecords) Can(_ *web.Request, op admin.Op, c *Company) error {
	return auth.Allow(op != admin.OpView || c == nil || c.Name != "Closed")
}

// pathed is a plugin that reads a record and says where the panel is.
type pathed struct{ path *string }

func (pathed) Name() string { return "pathed" }
func (p pathed) Register(r *admin.Registry) error {
	*p.path = r.Path()
	r.Routes(func(route *routing.Router) {
		route.Get("/{slug}/{id}", func(r *web.Request) *web.Response {
			_, err := admin.Record(r, r.PathValue("slug"), r.PathValue("id"))
			return web.JSON(map[string]bool{"gone": errors.Is(err, admin.ErrNoRecord), "fine": err == nil})
		})
	})
	return nil
}

// A record its resource's Can refuses is no record to Record, as its doc
// says; and Path is what addresses start with, "" at the root of a site.
func TestWhatAPluginIsTold(t *testing.T) {
	for at, want := range map[string]string{"/": "", "/admin": "/admin", "back/office/": "/back/office"} {
		t.Run("at "+at, func(t *testing.T) {
			var path string
			client := newAuthApp(t, func(c *admin.Config) {
				c.Path = at
				c.Resources = []admin.Resource{ownRecords{}}
				c.Plugins = []admin.Plugin{pathed{&path}}
			})
			if path != want {
				t.Errorf("Path() = %q, want %q", path, want)
			}
			open, closed := Company{Name: "Open"}, Company{Name: "Closed"}
			for _, c := range []*Company{&open, &closed} {
				if err := model.Create(client.Context(), c); err != nil {
					t.Fatal(err)
				}
			}
			client.PostJSON(want+"/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
			client.GetJSON(fmt.Sprintf("%s/plugins/pathed/companies/%d", want, open.ID)).AssertJSONPath("fine", true)
			client.GetJSON(fmt.Sprintf("%s/plugins/pathed/companies/%d", want, closed.ID)).AssertJSONPath("gone", true)
		})
	}
}

// With the cache down the panel still opens: only what the limits protect
// most, exports and imports, waits for it.
func TestPagesOpenWithoutTheCache(t *testing.T) {
	client := appWith(t, map[string]string{"CACHE_STORE": "database"}, ownRecords{})
	client.GetJSON("/admin/api/dashboard").AssertOK()
	client.GetJSON("/admin/api/widgets").AssertOK()
	if res := client.Get("/admin/api/r/companies/export"); res.Status != http.StatusInternalServerError {
		t.Errorf("an export without its limit answered %d", res.Status)
	}
}

type tabbedCompanies struct{ admin.Base[Company] }

func (tabbedCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies", DefaultSort: "-name"} }
func (tabbedCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Text("tier"), column.Text("city").Sortable().VisibleTo(boss)}
}
func (tabbedCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Text("tier").VisibleTo(boss)}
}
func (tabbedCompanies) Filters() []filter.Filter { return []filter.Filter{filter.Text("tier")} }
func (tabbedCompanies) Tabs() []admin.Tab {
	return []admin.Tab{admin.NewTab("others", "Not gold").WhereNot("tier", "gold"), admin.NewTab("any", "Any").WhereNot("name", "")}
}

// WhereNot keeps the rows without a value, a refused sort leaves the
// resource's own, and a filter on a column the user sees stays though the
// form hides its field.
func TestListsKeepWhatTheySay(t *testing.T) {
	client := appWith(t, nil, tabbedCompanies{})
	gold, silver := "gold", "silver"
	for _, c := range []Company{{Name: "Ada", City: "z", Tier: &gold}, {Name: "Bora", City: "y", Tier: &silver}, {Name: "Cem", City: "x"}} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	client.GetJSON("/admin/api/r/companies?tab=others").AssertJSONPath("total", 2).
		AssertJSONPath("data.0.name", "Cem").AssertJSONPath("data.1.name", "Bora")
	client.GetJSON("/admin/api/r/companies?tab=any").AssertJSONPath("total", 3)
	for _, sort := range []string{"city", "nope", "-id"} {
		client.GetJSON("/admin/api/r/companies?sort="+sort).AssertOK().
			AssertJSONPath("sort", "-name").AssertJSONPath("data.0.name", "Cem").AssertJSONPath("data.2.name", "Ada")
	}
	client.GetJSON("/admin/api/r/companies?boss=1&sort=city").AssertJSONPath("sort", "city").AssertJSONPath("data.0.name", "Cem")
	client.GetJSON("/admin/api/schema").AssertJSONCount("resources.0.filters", 1)
	client.GetJSON("/admin/api/r/companies?filter[tier]=gold").AssertJSONPath("total", 1)
}

// An export says what it is itself: Windows calls a .csv an Excel file.
func TestAnExportNamesItsType(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 1)
	if got := client.Get("/admin/api/r/companies/export").AssertOK().Header.Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
}

// Sent together or not, no more dashboards stay than a user may have.
func TestABurstOfDashboardsIsLimited(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) { c.Dashboards = true })
	signIn(t, client, "user@example.com")
	for i := range 45 {
		client.PostJSON("/admin/api/dashboards", map[string]any{"name": fmt.Sprint("Board ", i)}).AssertCreated()
	}
	together(12, func(i int) *webtest.Response {
		return client.PostJSON("/admin/api/dashboards", map[string]any{"name": fmt.Sprint("Burst ", i)})
	})
	var kept struct{ Data []any }
	decode(t, client.GetJSON("/admin/api/dashboards").AssertOK().Body, &kept)
	if n := len(kept.Data); n < 45 || n > 50 {
		t.Errorf("%d dashboards stayed", n)
	}
}

// A new password through a reset link is told to listeners, as every other
// change to an account is.
func TestAResetIsTold(t *testing.T) {
	heard := &changes{}
	client := newAuthApp(t, withResets, func(c *admin.Config) { c.Plugins = []admin.Plugin{listening{heard.hear}} })
	emails := mailtest.New(client)
	client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "admin@example.com"}).AssertOK()
	token := resetToken(t, emails.Queued[auth.ResetPasswordEmail]()[0].Mailable.URL)
	body := map[string]any{"email": "admin@example.com", "token": token, "password": "new-password", "password_confirmation": "new-password"}
	client.PostJSON("/admin/api/password/reset", body).AssertOK()
	user, err := model.Query[User]().WhereEq("email", "admin@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(heard.got) != 1 || heard.got[0].Resource != admin.ResourceAccount || heard.got[0].Action != "password_reset" || heard.got[0].UserID != fmt.Sprint(user.ID) {
		t.Errorf("heard %+v", heard.got)
	}
}

// listening is a plugin that hears every change.
type listening struct {
	hear func(context.Context, admin.RecordChanged) error
}

func (listening) Name() string { return "listening" }
func (l listening) Register(r *admin.Registry) error {
	r.App().Listeners(laravel.Listen(l.hear))
	return nil
}

func resetToken(t *testing.T, link string) string {
	t.Helper()
	_, rest, found := strings.Cut(link, "/reset-password/")
	if !found {
		t.Fatalf("link %q has no token", link)
	}
	token, _, _ := strings.Cut(rest, "?")
	return token
}

// The tag that was typed is offered first, then those that start with it,
// however many busier ones contain it.
func TestATypedTagIsOffered(t *testing.T) {
	client := newAttachedApp(t, &changes{})
	for i := range 25 {
		client.PostJSON("/admin/api/r/gifts", map[string]any{"name": fmt.Sprint("Busy ", i), "topics": fmt.Sprintf("Iced tea %02d, Iced tea %02d", i, (i+1)%25)}).AssertCreated()
	}
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Pot", "topics": "Teapot, Tea"}).AssertCreated()
	client.GetJSON("/admin/api/tags/gifts/topics?q=TEA").AssertOK().AssertJSONCount("data", 20).
		AssertJSONPath("data.0.name", "Tea").AssertJSONPath("data.1.name", "Teapot").AssertJSONPath("data.2.uses", 2)
}

// Rich text written past the panel is cleaned wherever the panel hands it
// to a page: the profile, the settings and a page's table too.
func TestRichTextIsCleanOnEveryPage(t *testing.T) {
	const written = `<p onclick="steal()">Hi</p><script>steal()</script>`
	client := newAuthApp(t, func(c *admin.Config) {
		c.Profile = admin.Profile[User](field.RichText("name"))
		c.Settings = []field.Field{field.RichText("notice").Default(written)}
		c.Pages = []page.Page{page.New("notes", "Notes").Can(func(*web.Request) error { return nil }).Blocks(
			page.Table("Notes", func(*web.Request) ([]map[string]any, error) { return []map[string]any{{"body": written}}, nil }).With(column.RichText("body")))}
	})
	if _, err := db.Table("users").WhereEq("email", "admin@example.com").Update(client.Context(), db.Values{"name": written}); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "admin@example.com")
	for address, path := range map[string]string{
		"/admin/api/profile":     "data.name",
		"/admin/api/settings":    "data.notice",
		"/admin/api/pages/notes": "blocks.0.rows.0.body",
	} {
		client.GetJSON(address).AssertOK().AssertJSONPath(path, "<p>Hi</p>")
	}
}

// plainCategories shows everyone the names that only the boss may change.
type plainCategories struct{ Categories }

func (plainCategories) Form() []field.Field {
	return []field.Field{field.Text("name").VisibleTo(as("boss"))}
}

// A field hidden from the form hides no more than the field: a reader who
// sees the column finds the record by its name, in pickers and in the log.
func TestAHiddenFieldLeavesTheName(t *testing.T) {
	client := newAuditApp(t, Companies{}, plainCategories{})
	id := jsonID(t, client.PostJSON("/admin/api/r/categories?as=boss", map[string]any{"name": "Bakery"}).AssertCreated())
	client.PatchJSON(recordURL("categories", id)+"?as=boss", map[string]any{"name": "Bakeries"}).AssertOK()
	client.GetJSON("/admin/api/r/companies/options/category_id").AssertOK().AssertJSONPath("data.0.label", "Bakeries")
	client.GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("data.0.title", "Bakeries").AssertJSONPath("data.0.changes.name.from", "Bakery")
	client.PatchJSON(recordURL("categories", id), map[string]any{"name": "Mine"})
	client.GetJSON("/admin/api/r/categories").AssertJSONPath("data.0.name", "Bakeries")
}
