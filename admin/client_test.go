package admin_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// asker is a plugin whose endpoints are for programs: POST rows and totals,
// and GET record/{slug}/{id} and about/{slug}, under /admin/plugins/asker
// answer with what admin.Rows, admin.Totals, admin.Record and
// admin.AboutResource return.
type asker struct{ signIn web.Middleware }

func (asker) Name() string { return "asker" }
func (a asker) Register(r *admin.Registry) error {
	answer := func(set any, err error) *web.Response {
		switch {
		case errors.Is(err, admin.ErrNoResource), errors.Is(err, admin.ErrNoRecord):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, admin.ErrBadQuery):
			return web.JSON(map[string]string{"message": err.Error()}).WithStatus(http.StatusBadRequest)
		case err != nil:
			return web.Fail(err)
		}
		return web.JSON(set)
	}
	r.ClientRoutes(a.signIn, func(route *routing.Router) {
		route.Post("/rows/{slug}", func(r *web.Request) *web.Response {
			var q admin.RowsQuery
			if err := r.JSONInto(&q); err != nil {
				return web.Fail(err)
			}
			return answer(admin.Rows(r, r.PathValue("slug"), q))
		})
		route.Post("/totals/{slug}", func(r *web.Request) *web.Response {
			var q admin.TotalsQuery
			if err := r.JSONInto(&q); err != nil {
				return web.Fail(err)
			}
			return answer(admin.Totals(r, r.PathValue("slug"), q))
		})
		route.Get("/record/{slug}/{id}", func(r *web.Request) *web.Response {
			return answer(admin.Record(r, r.PathValue("slug"), r.PathValue("id")))
		})
		route.Get("/about/{slug}", func(r *web.Request) *web.Response {
			about, _ := admin.AboutResource(r, r.PathValue("slug"))
			return web.JSON(about)
		})
		route.Get("/whoami", func(r *web.Request) *web.Response {
			tenant, _ := admin.CurrentTenant(r)
			return web.JSON(map[string]any{"id": auth.ID(r), "session": r.HasSession(), "tenant": tenant.Name})
		})
	})
	// The app has a sign-in page of its own, where Laravel for Go sends
	// guests.
	r.Routes(func(route *routing.Router) {
		route.Get("/sign-in", func(*web.Request) *web.Response { return web.Text("sign in") }).Name("login")
	})
	return nil
}

// keyed signs a program in as the user whose email is its bearer token, in
// the tenant its X-Tenant header names.
var keyed = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	return auth.Via(func(r *web.Request) (*User, error) {
		users, err := model.Query[User]().WhereEq("email", r.BearerToken()).Limit(1).Get(r)
		if err != nil || len(users) == 0 {
			return nil, err
		}
		return &users[0], nil
	}).Handle(r, func(r *web.Request) *web.Response {
		if id := r.Header.Get("X-Tenant"); id != "" {
			r = admin.InTenant(r, id)
		}
		return next(r)
	})
})

func withAsker(signIn web.Middleware) func(*admin.Config) {
	return func(c *admin.Config) { c.Plugins = append(c.Plugins, asker{signIn}) }
}

// A program is let in by the plugin's own sign-in and by nothing else, then
// by the panel's CanAccess; it never gets a page to sign in on.
func TestClientRoutesTakeAKeyAndNoSession(t *testing.T) {
	client := newAuthApp(t, withAsker(keyed))
	const whoami = "/admin/plugins/asker/whoami"

	// Not even asking for JSON, and in an app with a page named "login".
	client.Get(whoami).AssertStatus(401).AssertHeader("Cache-Control", "no-store").AssertHeaderContains("Content-Type", "application/json")
	client.WithToken("nobody@example.com").Get(whoami).AssertStatus(401)

	// Signed in to the panel in this browser: still nobody here.
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/me").AssertOK()
	client.GetJSON(whoami).AssertStatus(401)

	admins := client.WithToken("admin@example.com")
	admins.GetJSON(whoami).AssertOK().
		AssertJSONPath("session", false).
		AssertHeader("Cache-Control", "no-store").
		AssertHeaderMissing("Set-Cookie")
	// CanAccess lets admins in, and is asked on every request.
	client.WithToken("user@example.com").GetJSON(whoami).AssertForbidden()
	if _, err := model.Query[User]().WhereEq("email", "admin@example.com").Update(client.Context(), map[string]any{"is_admin": false}); err != nil {
		t.Fatal(err)
	}
	admins.GetJSON(whoami).AssertForbidden()
}

// A sign-in that lets a request on without a user signs nobody in, even in
// a panel whose CanAccess lets everyone in, and a plugin without a sign-in
// does not start.
func TestClientRoutesNeedAUser(t *testing.T) {
	open := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response { return next(r) })
	client := newAuthApp(t, withAsker(open), func(c *admin.Config) { c.CanAccess = allow })
	client.GetJSON("/admin/plugins/asker/whoami").AssertStatus(401)

	_, err := laravel.New(laravel.Options{Drivers: testDrivers, Packages: []laravel.Package{admin.New(func(c *admin.Config) {
		c.CanAccess = allow
		c.Resources = []admin.Resource{Companies{}, Categories{}}
		c.Plugins = []admin.Plugin{asker{}}
	})}})
	if err == nil || !strings.Contains(err.Error(), "plugin asker: ClientRoutes needs a sign-in") {
		t.Errorf("a plugin without a sign-in started: %v", err)
	}
}

// The matrix of roles holds for a program as for its user.
func TestClientRoutesKeepToTheRole(t *testing.T) {
	client := newAuthApp(t, withRoles, withAsker(keyed))
	seed(t, client, 2)
	ask := func(user, slug string) int {
		return client.WithToken(user).PostJSON("/admin/plugins/asker/rows/"+slug, map[string]any{"Columns": []string{"name"}}).Status
	}
	for _, c := range []struct {
		user, slug string
		want       int
	}{
		{"admin@example.com", "companies", 200}, {"admin@example.com", "categories", 200},
		{"user@example.com", "companies", 200}, {"user@example.com", "categories", 403},
	} {
		if got := ask(c.user, c.slug); got != c.want {
			t.Errorf("%s reading %s = %d, want %d", c.user, c.slug, got, c.want)
		}
	}
}

// A program works in the tenant its key names, and in none when the user
// may not work there: never quietly in another.
func TestClientRoutesInATenant(t *testing.T) {
	client := newAuthApp(t, withCityTenants, withAsker(keyed))
	ids := seed(t, client, 6) // two companies in each of Ankara, İzmir, Bursa
	in := func(tenant string) *laraveltest.Client {
		return client.WithToken("admin@example.com").WithHeader("X-Tenant", tenant)
	}
	rows := func(c *laraveltest.Client) string {
		return c.PostJSON("/admin/plugins/asker/rows/companies", map[string]any{"Columns": []string{"name"}, "Sort": "name"}).AssertOK().
			AssertJSONPath("Total", 2.0).Body
	}
	if body := rows(in("İzmir")); !strings.Contains(body, "Company 02") || strings.Contains(body, "Company 01") {
		t.Errorf("İzmir's companies = %s", body)
	}
	in("İzmir").GetJSON("/admin/plugins/asker/whoami").AssertJSONPath("tenant", "İzmir")
	in("İzmir").GetJSON("/admin/plugins/asker/record/companies/" + idKey(ids[0])).AssertNotFound()
	in("İzmir").GetJSON("/admin/plugins/asker/record/companies/" + idKey(ids[1])).AssertOK()

	// The admin works in Ankara and İzmir, not in Bursa.
	in("Bursa").GetJSON("/admin/plugins/asker/whoami").AssertForbidden()
	// Without a tenant named, the first; what the menu picked is the session's.
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/tenant", map[string]any{"id": "İzmir"}).AssertOK()
	client.WithToken("admin@example.com").GetJSON("/admin/plugins/asker/whoami").AssertJSONPath("tenant", "Ankara")
}

// Firms is a resource read by programs: the phone is the admins' alone, and
// "Elsewhere" is out of everyone's sight.
type Firms struct{ admin.Base[Company] }

func (Firms) Meta() admin.Meta { return admin.Meta{Slug: "firms", Label: "Firms"} }
func (Firms) Table() []column.Column {
	return []column.Column{
		column.Text("name").Searchable(),
		column.Badge("published").Map(map[any]string{true: "Live", false: "Draft"}),
		column.BelongsTo("category_id", "categories").Display("name"),
		column.Date("founded_on"),
		column.Date("created_at"),
		column.Text("contact_email").Label("E-mail").VisibleTo(isAdmin),
		column.Image("logo"),
	}
}
func (Firms) Detail() []column.Column {
	return []column.Column{
		column.Section("Where"),
		column.Text("name"), column.Text("city"), column.RichText("notes"),
		column.Text("contact_email").VisibleTo(isAdmin),
		column.BelongsTo("category_id", "categories").Display("name"),
	}
}
func (Firms) Query(_ *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	return q.Where("name", "!=", "Elsewhere")
}

func isAdmin(r *web.Request) bool { u := auth.User[User](r); return u != nil && u.IsAdmin }

func firmsApp(t *testing.T) (*laraveltest.Client, map[string]Company) {
	t.Helper()
	client := newAuthApp(t, withAsker(keyed), func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{Firms{}, Categories{}, Companies{}}
	})
	bakery := Category{Name: "Bakery"}
	if err := model.Create(client.Context(), &bakery); err != nil {
		t.Fatal(err)
	}
	day := func(s string) *time.Time { d, _ := time.Parse(time.DateOnly, s); return &d }
	str := func(s string) *string { return &s }
	made := map[string]Company{}
	for i, c := range []Company{
		{Name: "Old Mill", City: "Bursa", CategoryID: &bakery.ID, FoundedOn: day("2001-03-04"), Published: true, ContactEmail: str("mill@example.com"), Logo: str("logos/mill.png"),
			Notes: str(`<p>Good bread<img src=x onerror=alert(1)></p>`)},
		{Name: "New Oven", City: "Izmir", CategoryID: &bakery.ID, FoundedOn: day("2020-05-06")},
		{Name: "New Dock", City: "Izmir"},
		{Name: "Elsewhere", City: "Rize", ContactEmail: str("else@example.com")},
	} {
		c.CreatedAt = time.Date(2026, 1, 2, 9, i, 0, 0, time.UTC)
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
		made[c.Name] = c
	}
	return client, made
}

func decode(t *testing.T, body string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), into); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
}

type readSet struct {
	Data    []map[string]any
	Text    []map[string]string
	Total   int
	Columns []admin.ColumnInfo
}

func (s readSet) names() string {
	var out []string
	for _, row := range s.Data {
		out = append(out, row["name"].(string))
	}
	return strings.Join(out, ", ")
}

// Rows searches where the list does, reads on page by page, counts what the
// query matches, tells an empty value from a filled one, and says why it
// refuses the rest.
func TestRowsSearchesPagesAndCounts(t *testing.T) {
	client, _ := firmsApp(t)
	as := func(user string) func(body map[string]any) (readSet, string) {
		return func(body map[string]any) (readSet, string) {
			t.Helper()
			res := client.WithToken(user).PostJSON("/admin/plugins/asker/rows/firms", body)
			var set readSet
			if res.Status != 200 {
				return set, res.Body
			}
			decode(t, res.Body, &set)
			return set, ""
		}
	}
	ask := as("user@example.com")
	name := []string{"name"}

	for what, c := range map[string]struct {
		q     map[string]any
		names string
		total int
	}{
		"all but the hidden one": {map[string]any{"Columns": name, "Sort": "name"}, "New Dock, New Oven, Old Mill", 3},
		"first page":             {map[string]any{"Columns": name, "Sort": "name", "Limit": 2}, "New Dock, New Oven", 3},
		"second page":            {map[string]any{"Columns": name, "Sort": "name", "Limit": 2, "Page": 2}, "Old Mill", 3},
		"past the end":           {map[string]any{"Columns": name, "Sort": "name", "Limit": 2, "Page": 9}, "", 3},
		"search":                 {map[string]any{"Columns": name, "Sort": "-name", "Search": "new"}, "New Oven, New Dock", 2},
		"search for the hidden":  {map[string]any{"Columns": name, "Search": "elsewhere"}, "", 0},
		"empty":                  {map[string]any{"Columns": []string{"name", "founded_on"}, "Where": []map[string]any{{"Column": "founded_on", "Op": "="}}}, "New Dock", 1},
		"not empty":              {map[string]any{"Columns": []string{"name", "founded_on"}, "Sort": "name", "Where": []map[string]any{{"Column": "founded_on", "Op": "!="}}}, "New Oven, Old Mill", 2},
	} {
		set, refused := ask(c.q)
		if refused != "" || set.names() != c.names || set.Total != c.total {
			t.Errorf("%s: %q of %d (%s), want %q of %d", what, set.names(), set.Total, refused, c.names, c.total)
		}
	}

	// A search looks in columns that are not read.
	set, refused := ask(map[string]any{"Columns": []string{"founded_on"}, "Search": "mill"})
	if refused != "" || len(set.Data) != 1 || set.Data[0]["name"] != nil {
		t.Errorf("a search outside the columns read = %v (%s)", set.Data, refused)
	}

	for what, c := range map[string]struct {
		q    map[string]any
		want string
	}{
		"another's column":    {map[string]any{"Columns": []string{"contact_email"}}, `no list column \"contact_email\"`},
		"no such column":      {map[string]any{"Columns": []string{"secret"}}, `no list column \"secret\"`},
		"condition elsewhere": {map[string]any{"Columns": name, "Where": []map[string]any{{"Column": "contact_email", "Op": "=", "Value": "else@example.com"}}}, "not one of Columns"},
		"sort elsewhere":      {map[string]any{"Columns": name, "Sort": "api_token"}, "not one of Columns"},
		"operator":            {map[string]any{"Columns": name, "Where": []map[string]any{{"Column": "name", "Op": "or 1=1 --", "Value": 1}}}, "unknown operator"},
		"nothing to compare":  {map[string]any{"Columns": name, "Where": []map[string]any{{"Column": "name", "Op": "<"}}}, "needs a value"},
	} {
		if _, refused := ask(c.q); !strings.Contains(refused, "the list cannot answer this") || !strings.Contains(refused, c.want) {
			t.Errorf("%s: refused with %q, want %q", what, refused, c.want)
		}
	}
	if set, refused := as("admin@example.com")(map[string]any{"Columns": []string{"name", "contact_email"}, "Search": "mill"}); refused != "" || set.Data[0]["contact_email"] != "mill@example.com" {
		t.Errorf("the admin reads %v (%s)", set.Data, refused)
	}
	client.WithToken("user@example.com").PostJSON("/admin/plugins/asker/rows/nothing", map[string]any{}).AssertNotFound()
}

// A list without a searchable column cannot be searched: without a word
// about it, every record would seem to match.
func TestRowsRefusesASearchWithNowhereToLook(t *testing.T) {
	client := newAuthApp(t, withAsker(keyed))
	client.WithToken("admin@example.com").PostJSON("/admin/plugins/asker/rows/categories", map[string]any{"Columns": []string{"name"}, "Search": "x"}).
		AssertStatus(400).AssertSee("no column to search in")
}

// Text is each value as people read it, and Columns says what each one is.
func TestRowsAsText(t *testing.T) {
	client, made := firmsApp(t)
	res := client.WithToken("admin@example.com").PostJSON("/admin/plugins/asker/rows/firms", map[string]any{
		"Columns": []string{"name", "published", "category_id", "founded_on", "created_at", "contact_email", "logo"}, "Sort": "created_at", "Text": true,
	}).AssertOK()
	var set readSet
	decode(t, res.Body, &set)
	mill, dock := set.Text[0], set.Text[2]
	for column, want := range map[string]string{
		"id": idKey(made["Old Mill"].ID), "name": "Old Mill", "published": "Live", "category_id": "Bakery",
		"founded_on": "2001-03-04", "created_at": made["Old Mill"].CreatedAt.Local().Format("2006-01-02 15:04"), "contact_email": "mill@example.com",
	} {
		if mill[column] != want {
			t.Errorf("%s = %q, want %q", column, mill[column], want)
		}
	}
	if _, ok := mill["logo"]; ok {
		t.Errorf("an image's path was given as text: %v", mill)
	}
	if dock["published"] != "Draft" || dock["category_id"] != "" || dock["founded_on"] != "" {
		t.Errorf("a record with empty columns = %v", dock)
	}
	// Data keeps what the columns hold.
	if set.Data[0]["published"] != true || set.Data[0]["category_id"] != float64(*made["Old Mill"].CategoryID) {
		t.Errorf("data = %v", set.Data[0])
	}
	kinds := map[string]admin.ColumnInfo{}
	for _, c := range set.Columns {
		kinds[c.Name] = c
	}
	if c := kinds["category_id"]; c.Type != "relation" || c.Resource != "categories" || c.Label != "Category" {
		t.Errorf("category_id is described as %+v", c)
	}
	if c := kinds["published"]; c.Type != "badge" || c.Values["true"] != "Live" {
		t.Errorf("published is described as %+v", c)
	}

	// Unasked for, no text is written.
	if body := client.WithToken("admin@example.com").PostJSON("/admin/plugins/asker/rows/firms", map[string]any{"Columns": []string{"name"}}).AssertOK().AssertJSONCount("Text", 0).Body; !strings.Contains(body, "Old Mill") {
		t.Errorf("rows without text = %s", body)
	}
}

// Record reads the record page: its Detail, without its sections, as this
// user may see it, and nothing of a record out of their sight.
func TestRecordReadsTheRecordPage(t *testing.T) {
	client, made := firmsApp(t)
	at := func(user, name string) *readSet {
		t.Helper()
		var set readSet
		decode(t, client.WithToken(user).GetJSON("/admin/plugins/asker/record/firms/"+idKey(made[name].ID)).AssertOK().Body, &set)
		return &set
	}
	set := at("user@example.com", "Old Mill")
	var columns []string
	for _, c := range set.Columns {
		columns = append(columns, c.Name)
	}
	if !slices.Equal(columns, []string{"name", "city", "notes", "category_id"}) || set.Total != 1 {
		t.Errorf("columns = %v of %d record", columns, set.Total)
	}
	if _, ok := set.Data[0]["contact_email"]; ok || set.Text[0]["city"] != "Bursa" || set.Text[0]["category_id"] != "Bakery" {
		t.Errorf("record = %v, text %v", set.Data[0], set.Text[0])
	}
	if set.Data[0]["notes"] != "<p>Good bread</p>" || set.Text[0]["notes"] != "Good bread" {
		t.Errorf("notes = %q, as text %q", set.Data[0]["notes"], set.Text[0]["notes"])
	}
	if set := at("admin@example.com", "Old Mill"); set.Data[0]["contact_email"] != "mill@example.com" {
		t.Errorf("the admin's record = %v", set.Data[0])
	}

	user := client.WithToken("user@example.com")
	for _, path := range []string{"firms/" + idKey(made["Elsewhere"].ID), "firms/99999", "firms/x", "nothing/1"} {
		user.GetJSON("/admin/plugins/asker/record/" + path).AssertNotFound()
	}
}

// AboutResource describes the columns this user may read, by their labels.
func TestAboutResourceDescribesTheColumns(t *testing.T) {
	client, _ := firmsApp(t)
	labels := func(user string) string {
		var about admin.About
		decode(t, client.WithToken(user).GetJSON("/admin/plugins/asker/about/firms").AssertOK().Body, &about)
		var out []string
		for _, c := range about.Columns {
			out = append(out, c.Label)
		}
		return strings.Join(out, ", ")
	}
	if got := labels("user@example.com"); got != "Name, Published, Category, Founded on, Created at, Logo" {
		t.Errorf("the user reads %s", got)
	}
	if got := labels("admin@example.com"); !strings.Contains(got, "E-mail") {
		t.Errorf("the admin reads %s", got)
	}
}

// Prices is Products for a panel with content in two languages, its
// features a rich text in both.
type Prices struct{ admin.Base[Product] }

func (Prices) Meta() admin.Meta { return admin.Meta{Slug: "prices"} }
func (Prices) Table() []column.Column {
	return []column.Column{column.Text("name"), column.RichText("features"), column.Money("price").Currency("EUR")}
}
func (Prices) Form() []field.Field {
	return []field.Field{field.Text("name").Translatable(), field.RichText("features").Translatable()}
}

// An amount is read as an amount, not as its minor units, and a
// Translatable as its text in the panel's default language, not as the JSON
// that holds them all; rich text comes clean.
func TestRowsReadsAmountsAndLanguages(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Prices{}}
			c.ContentLocales = []string{"en", "tr"}
			c.Plugins = []admin.Plugin{pricesPlugin{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	rich := `{"tr":"<p>Demli</p>","en":"<p>Strong<script>alert(1)</script></p>"}`
	p := Product{Name: `{"tr":"Çay","en":"Tea"}`, Price: 1250, Features: &rich}
	if err := model.Create(client.Context(), &p); err != nil {
		t.Fatal(err)
	}
	res := client.GetJSON("/admin/plugins/prices/read").AssertOK()
	res.AssertJSONPath("Data.0.name", "Tea").AssertJSONPath("Data.0.price", 1250.0).AssertJSONPath("Data.0.features", "<p>Strong</p>").
		AssertJSONPath("Text.0.name", "Tea").AssertJSONPath("Text.0.price", "12.50").AssertJSONPath("Text.0.features", "Strong").
		AssertJSONPath("Columns.2.Currency", "EUR")
}

type pricesPlugin struct{}

func (pricesPlugin) Name() string { return "prices" }
func (pricesPlugin) Register(r *admin.Registry) error {
	r.Routes(func(route *routing.Router) {
		route.Get("/read", func(r *web.Request) *web.Response {
			set, err := admin.Rows(r, "prices", admin.RowsQuery{Columns: []string{"name", "features", "price"}, Text: true})
			if err != nil {
				return web.Fail(err)
			}
			return web.JSON(set)
		})
	})
	return nil
}
