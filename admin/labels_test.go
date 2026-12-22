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
	"go.laravel.com/laraveltest"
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
	return laraveltest.New(t, laravel.Options{
		Drivers:      testDrivers,
		Migrations:   testMigrations,
		Middleware:   func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Translations: fstest.MapFS{"tr.json": {Data: tr}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{spokenCompanies{}}
			c.Settings = []field.Field{field.Text("site_name").Label("en setting")}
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
			)}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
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

var spokenPaths = []string{"/admin/api/schema", "/admin/api/pages/reports", "/admin/api/widgets", "/admin/api/settings", "/admin/api/roles"}

// What an app calls its resources, fields, pages and the rest is said in the
// user's language, once lang/tr.json has it; without a line it stays as it is.
func TestTheAppsLabelsAreInTheUsersLanguage(t *testing.T) {
	plain := spokenApp(t)
	english := map[string][]string{}
	var texts []string
	for _, path := range spokenPaths {
		english[path] = spoken(t, picking(plain, "tr"), path)
		texts = append(texts, english[path]...)
	}
	for _, want := range []string{
		"en companies", "en company", "en group", "en name", "en published", "en live",
		"en section", "en section help", "en name field", "en help", "en placeholder", "en tier", "en option",
		"en pairs", "en key", "en value", "en branches", "en add", "en sub-field", "en size", "en small",
		"en filter", "en yes", "en no", "en tier filter", "en filter option", "en tab",
		"en action", "en really?", "en reason", "en touch", "en detail section", "en detail help", "en city", "en relation",
		"en page", "en page group", "en page text", "en table", "en page column", "en empty", "en table text",
		"en form", "en page field", "en submit", "en sure?", "en page widget",
		"en widget", "en widget text", "en setting", "en theme", "en theme text", "en owner", "en clerk",
	} {
		if !contains(texts, want) {
			t.Errorf("no answer carries %q: the test does not cover it", want)
		}
	}

	client := spokenApp(t, texts...)
	for _, path := range spokenPaths {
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
// is the shown language's.
func TestMapOptionsAreSortedInTheUsersLanguage(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:      testDrivers,
		Migrations:   testMigrations,
		Translations: fstest.MapFS{"tr.json": {Data: []byte(`{"Apple": "Elma", "Pear": "Armut"}`)}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{fruit{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	for locale, want := range map[string][]string{"en": {"Apple", "Pear"}, "tr": {"Armut", "Elma"}} {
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
		field.Select("city").Options(map[string]string{"apple": "Apple", "pear": "Pear"}),
		field.Select("tier").Options([]field.Option{{Value: "pear", Label: "Pear"}, {Value: "apple", Label: "Apple"}}),
	}
}

func (fruit) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("city").Options(map[string]string{"apple": "Apple", "pear": "Pear"})}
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
