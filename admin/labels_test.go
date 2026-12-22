package admin_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// Every text below starts with "en " and is written once: said in Turkish it
// starts with "tr ".

// One field and one column that every request shares, as an app may write
// them: translating one user's answer must not change the next one's.
var (
	sharedTier = field.Select("tier").Label("en tier").Options([]field.Option{{Value: "a", Label: "en option"}})
	sharedMap  = column.Badge("published").Label("en published").Map(map[any]string{true: "en live"})
)

type spokenCompanies struct{ admin.Base[Company] }

func (spokenCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Label: "en companies", Singular: "en company", Group: "en group"}
}

func (spokenCompanies) Table() []column.Column {
	return []column.Column{column.Text("name").Label("en name"), sharedMap}
}

func (spokenCompanies) Form() []field.Field {
	return []field.Field{
		field.Section("en section").Help("en section help"),
		field.Text("name").Label("en name field").Help("en help").Placeholder("en placeholder"),
		sharedTier,
		field.KeyValue("notes").Label("en pairs").Labels("en key", "en value"),
		field.Repeater("tags").Label("en branches").AddLabel("en add").ItemLabel("city").Schema(
			field.Text("city").Label("en sub-field"),
			field.Radio("size").Label("en size").Options([]string{"en small"}),
		),
	}
}

func (spokenCompanies) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Boolean("published").Label("en filter").Labels("en yes", "en no"),
		filter.Select("tier").Label("en tier filter").Options(map[string]string{"a": "en filter option"}),
	}
}

func (spokenCompanies) Tabs() []admin.Tab {
	return []admin.Tab{admin.NewTab("live", "en tab").Where("published", true)}
}

func (spokenCompanies) Actions() []action.Action {
	run := func(*web.Request, action.Input) (action.Result, error) { return action.Result{}, nil }
	return []action.Action{
		action.Row("send", "en action").Confirm("en really?").Form(field.Text("reason").Label("en reason")).Handle(run),
		action.Row("touch", "en touch").Confirm().Handle(run),
	}
}

func (spokenCompanies) Detail() []column.Column {
	return []column.Column{column.Section("en detail section").Help("en detail help"), column.Text("city").Label("en city")}
}

func (spokenCompanies) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("companies", "category_id").Label("en relation")}
}

// spokenApp is an app whose every text has a Turkish one.
func spokenApp(t *testing.T, texts ...string) *laraveltest.Client {
	t.Helper()
	return spokenAppIn(t, ".", texts...)
}

// spokenAppIn is spokenApp with its files under base.
func spokenAppIn(t *testing.T, base string, texts ...string) *laraveltest.Client {
	t.Helper()
	// "default" and "city" are words the panel itself uses in the schema:
	// having a translation must not change them.
	words := map[string]string{"default": "WRONG", "city": "WRONG", "name": "WRONG", "send": "WRONG"}
	for _, text := range texts {
		words[text] = "tr " + strings.TrimPrefix(text, "en ")
	}
	tr, err := json.Marshal(words)
	if err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers:      testDrivers,
		Migrations:   testMigrations,
		Middleware:   func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Translations: fstest.MapFS{"tr.json": {Data: tr}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{spokenCompanies{}}
			c.DemoAccounts = []admin.DemoAccount{{Label: "en account", Email: "a@example.com", Password: "x"}}
			c.Settings = []field.Field{field.Text("site_name").Label("en setting")}
			c.Profile = admin.Profile[User](field.Text("name").Label("en your name"), field.Email("email"))
			c.Themes = []admin.Theme{{Name: "ours", Label: "en theme", Description: "en theme text", Stylesheet: "/ours.css"}}
			c.Roles = &admin.Roles{
				Of: func(*web.Request) []string { return []string{"owner"} }, Super: "owner", SuperLabel: "en owner",
				List: []admin.Role{{Name: "clerk", Label: "en clerk"}},
			}
			c.Widgets = []widget.Widget{widget.TableCount("en widget", "companies").Description("en widget text")}
			c.Pages = []page.Page{page.New("reports", "en page").Group("en page group").Description("en page text").Blocks(
				page.Table("en table", func(*web.Request) ([]map[string]any, error) { return nil, nil }).
					With(column.Text("a").Label("en page column")).EmptyText("en empty").Description("en table text"),
				page.Form("ask", "en form", func(*web.Request, action.Input) (action.Result, error) { return action.Result{}, nil }).
					With(field.Text("a").Label("en page field")).Submit("en submit").Confirm("en sure?"),
				page.Widgets(widget.TableCount("en page widget", "companies")),
				page.Markdown("en **note**"),
			)}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "APP_BASE_PATH": base}), resetIDs, laraveltest.RefreshDatabase)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "tier": "a"}).AssertCreated()
	return client
}

// spoken are the texts of an answer, wherever they stand in it.
func spoken(t *testing.T, client *laraveltest.Client, path string) []string {
	t.Helper()
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for key, x := range v {
				if key != "value" { // what a record stores, not a text
					walk(x)
				}
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		case string:
			if strings.HasPrefix(v, "en ") || strings.HasPrefix(v, "tr ") || v == "WRONG" {
				out = append(out, v)
			}
		}
	}
	var body any
	if err := json.Unmarshal([]byte(client.GetJSON(path).AssertOK().Body), &body); err != nil {
		t.Fatal(err)
	}
	walk(body)
	return out
}

// spokenPaths are the answers that carry an app's texts. The company's number
// is read from the list: on a server database a test's second app counts on.
func spokenPaths(t *testing.T, client *laraveltest.Client) []string {
	t.Helper()
	var list struct {
		Data []struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(client.GetJSON("/admin/api/r/companies").AssertOK().Body), &list); err != nil || len(list.Data) != 1 {
		t.Fatalf("want one company, got %d (%v)", len(list.Data), err)
	}
	return []string{"/admin/api/schema", "/admin/api/pages/reports", "/admin/api/widgets", "/admin/api/settings", "/admin/api/roles", fmt.Sprintf("/admin/api/view/companies/%d", list.Data[0].ID)}
}

// What an app calls its resources, fields, pages and the rest is said in the
// user's language, once lang/tr.json has it; without a line it stays as it is.
func TestTheAppsLabelsAreInTheUsersLanguage(t *testing.T) {
	plain := spokenApp(t)
	var texts []string
	for _, path := range spokenPaths(t, plain) {
		texts = append(texts, spoken(t, picking(plain, "tr"), path)...)
	}
	for _, want := range []string{
		"en companies", "en company", "en group", "en name", "en published", "en live",
		"en section", "en section help", "en name field", "en help", "en placeholder", "en tier", "en option",
		"en pairs", "en key", "en value", "en branches", "en add", "en sub-field", "en size", "en small",
		"en filter", "en yes", "en no", "en tier filter", "en filter option", "en tab",
		"en action", "en really?", "en reason", "en touch", "en detail section", "en detail help", "en city", "en relation",
		"en page", "en page group", "en page text", "en table", "en page column", "en empty", "en table text",
		"en form", "en page field", "en submit", "en sure?", "en page widget", "en **note**",
		"en widget", "en widget text", "en setting", "en theme", "en theme text", "en owner", "en clerk",
	} {
		if !contains(texts, want) {
			t.Errorf("no answer carries %q: the test does not cover it", want)
		}
	}

	client := spokenApp(t, append(texts, "en account")...)
	if page := picking(client, "tr").Get("/admin/login").AssertOK().Body; !strings.Contains(page, "tr account") || strings.Contains(page, "en account") {
		t.Error("the sign-in page does not name the demo account in Turkish")
	}
	for _, path := range spokenPaths(t, client) {
		for _, text := range spoken(t, picking(client, "tr"), path) {
			if !strings.HasPrefix(text, "tr ") {
				t.Errorf("%s says %q to a user who picked Turkish", path, text)
			}
		}
		// The next user reads English: nothing was translated in place.
		for _, text := range spoken(t, picking(client, "en"), path) {
			if !strings.HasPrefix(text, "en ") {
				t.Errorf("%s says %q to a user who picked English", path, text)
			}
		}
	}
}

func contains(list []string, want string) bool {
	for _, x := range list {
		if x == want {
			return true
		}
	}
	return false
}

// Choices given as a map stand in the order of their labels, and that order
// is the shown language's: in Turkish Ç follows C, and I comes before İ.
func TestMapOptionsAreSortedInTheUsersLanguage(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:      testDrivers,
		Migrations:   testMigrations,
		Translations: fstest.MapFS{"tr.json": {Data: []byte(`{"Fig": "İncir", "Spinach": "Ispanak", "Strawberry": "Çilek"}`)}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{fruit{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	for locale, want := range map[string][]string{"en": {"Fig", "Spinach", "Strawberry"}, "tr": {"Çilek", "Ispanak", "İncir"}} {
		res := picking(client, locale).GetJSON("/admin/api/schema").AssertOK()
		for i, label := range want {
			res.AssertJSONPath(fmt.Sprintf("resources.0.form.0.options.%d.label", i), label).
				AssertJSONPath(fmt.Sprintf("resources.0.filters.0.options.%d.label", i), label)
		}
		// A list written in an order of its own keeps it.
		res.AssertJSONPath("resources.0.form.1.options.0.value", "pear")
	}
}

type fruit struct{ admin.Base[Company] }

func (fruit) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }

func (fruit) Table() []column.Column { return []column.Column{column.Text("name")} }

func (fruit) Form() []field.Field {
	return []field.Field{
		field.Select("city").Options(map[string]string{"fig": "Fig", "spinach": "Spinach", "strawberry": "Strawberry"}),
		field.Select("tier").Options([]field.Option{{Value: "pear", Label: "Pear"}, {Value: "apple", Label: "Apple"}}),
	}
}

func (fruit) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("city").Options(map[string]string{"fig": "Fig", "spinach": "Spinach", "strawberry": "Strawberry"})}
}

type traded struct{ admin.Base[Company] }

func (traded) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Label: "Companies", Import: true}
}

func (traded) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Company"),
		column.Badge("city").Label("City").Map(map[any]string{"ank": "Capital", "izm": "Harbour"}),
		column.Tags("tags").Label("Extras").Map(map[any]string{"wifi": "Free wifi", "bar": "Bar"}),
	}
}

func (traded) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Company").Required(),
		field.Select("city").Label("City").Options(map[string]string{"ank": "Capital", "izm": "Harbour"}),
		field.CheckboxList("tags").Label("Extras").Options(map[string]string{"wifi": "Free wifi", "bar": "Bar"}),
		field.Text("slug").Label("Short name"),
	}
}

func newTradedApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		// "Short name" in Turkish is what another field is called in English.
		Translations: fstest.MapFS{"tr.json": {Data: []byte(`{"Companies": "Şirketler", "Company": "Şirket", "City": "Şehir", "Short name": "City",
			"Capital": "Başkent", "Harbour": "Liman", "Extras": "Olanaklar", "Free wifi": "Ücretsiz wifi"}`)}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{traded{}}
			c.Dashboards = true
			c.Widgets = []widget.Widget{widget.Custom("About", "about", func(r *web.Request) (any, error) {
				about, _ := admin.AboutResource(r, "companies") // as a plugin asks
				return about.Label, nil
			})}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
}

// A file is written in the user's language, and comes back in as it is.
func TestExportAndImportInTheUsersLanguage(t *testing.T) {
	client := newTradedApp(t)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "izm", "tags": []any{"wifi", "bar"}}).AssertCreated()

	if got := client.Get("/admin/api/r/companies/export").AssertOK().Body; !strings.Contains(got, "Company,City,Extras\n") || !strings.Contains(got, `Ada,Harbour,"Free wifi, Bar"`) {
		t.Errorf("the English file is %q", got)
	}
	turkish := picking(client, "tr")
	file := turkish.Get("/admin/api/r/companies/export").AssertOK().Body
	if !strings.Contains(file, "Şirket,Şehir,Olanaklar\n") || !strings.Contains(file, `Ada,Liman,"Ücretsiz wifi, Bar"`) {
		t.Errorf("the Turkish file is %q", file)
	}
	if got := turkish.Get("/admin/api/r/companies/import/template").AssertOK().Body; !strings.Contains(got, "Şirket,Şehir,Olanaklar,City") {
		t.Errorf("the Turkish template is %q", got)
	}

	// The Turkish user may also bring a file with English names in it.
	english := "Company,City,Extras\nBora,Capital,Free wifi\n"
	turkish.Upload("/admin/api/r/companies/import", nil, csvFile(file)).AssertOK().AssertJSONPath("imported", 1)
	turkish.Upload("/admin/api/r/companies/import", nil, csvFile(english)).AssertOK().
		AssertJSONPath("columns", []any{"name", "city", "tags"}).AssertJSONPath("imported", 1)
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "name": "Ada", "city": "izm", "tags": `["wifi","bar"]`})
	client.AssertDatabaseHas("companies", db.Values{"id": 3, "name": "Bora", "city": "ank", "tags": `["wifi"]`})

	// A cell that is neither a value nor a label is refused, as before.
	client.Upload("/admin/api/r/companies/import", nil, csvFile("Company,City\nCan,Liman\n")).AssertUnprocessable()
}

// A dashboard's pickers and charts name resources, columns and badges in the
// language of who looks at it, though someone else built it.
func TestADashboardIsReadInTheUsersLanguage(t *testing.T) {
	client := newTradedApp(t)
	ada := User{Name: "Ada", Email: "ada@example.com", Password: "x"}
	if err := model.Create(client.Context(), &ada); err != nil {
		t.Fatal(err)
	}
	client = client.ActingAs(&ada)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "izm"}).AssertCreated()
	id := jsonID(t, client.PostJSON("/admin/api/dashboards", map[string]any{"name": "Cities", "widgets": []any{
		map[string]any{"id": "a", "type": "bar", "resource": "companies", "metric": "count", "group": "city"},
	}}).AssertCreated())

	for locale, want := range map[string]struct{ resource, column, badge string }{
		"en": {"Companies", "City", "Harbour"},
		"tr": {"Şirketler", "Şehir", "Liman"},
	} {
		user := picking(client, locale)
		user.GetJSON("/admin/api/dashboards").AssertOK().
			AssertJSONPath("sources.0.label", want.resource).
			AssertJSONPath("sources.0.groups.1.label", want.column)
		user.GetJSON(fmt.Sprintf("/admin/api/dashboards/%d/data", id)).AssertOK().
			AssertJSONPath("data.0.data.labels", []any{want.badge})
		user.GetJSON("/admin/api/widgets").AssertOK().AssertJSONPath("widgets.0.data", want.resource)
	}
}

// Two users in two languages at the same time: run with -race in CI.
func TestTwoLanguagesAtOnce(t *testing.T) {
	client := spokenApp(t, "en option", "en live", "en tier", "en companies")
	var wg sync.WaitGroup
	for i := range 20 {
		locale := []string{"tr", "en"}[i%2]
		wg.Go(func() {
			for _, text := range spoken(t, picking(client, locale), "/admin/api/schema") {
				for _, word := range []string{"option", "live", "tier", "companies"} {
					if strings.TrimPrefix(strings.TrimPrefix(text, "tr "), "en ") == word && !strings.HasPrefix(text, locale) {
						t.Errorf("a user in %s reads %q", locale, text)
					}
				}
			}
		})
	}
	wg.Wait()
}
