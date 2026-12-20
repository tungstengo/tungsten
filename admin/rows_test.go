package admin_test

import (
	"encoding/json"
	"errors"
	"net/url"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
)

// Founded is a resource a plugin reads with admin.Rows: its list shows the
// name, the category and the founding day; the city is hidden from everyone,
// and its Query leaves out the company called "Elsewhere".
type Founded struct{ Companies }

func (Founded) Meta() admin.Meta { return admin.Meta{Slug: "founded", Label: "Founded"} }
func (Founded) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.BelongsTo("category_id", "categories").Display("name"),
		column.Date("founded_on"),
		column.Text("city").VisibleTo(func(*web.Request) bool { return false }),
	}
}
func (Founded) Query(_ *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	return q.Where("name", "!=", "Elsewhere")
}

// rowsPlugin answers /plugins/rows/read?slug=&columns=&from=&order= with
// what admin.Rows returns, as a calendar would ask.
type rowsPlugin struct{}

func (rowsPlugin) Name() string { return "rows" }
func (rowsPlugin) Register(r *admin.Registry) error {
	r.Routes(func(route *routing.Router) {
		route.Get("/read", func(r *web.Request) *web.Response {
			q := r.URL.Query()
			rq := admin.RowsQuery{Columns: q["column"], Order: q.Get("order")}
			if from := q.Get("from"); from != "" {
				rq.Where = append(rq.Where, admin.Where{Column: "founded_on", Op: ">=", Value: from})
			}
			set, err := admin.Rows(r, q.Get("slug"), rq)
			switch {
			case errors.Is(err, admin.ErrNoResource):
				return web.Abort(404)
			case errors.As(err, new(*auth.Denial)):
				return web.Abort(403)
			case err != nil:
				return web.Abort(400)
			}
			return web.JSON(map[string]any{"data": set.Data, "labels": set.Labels})
		})
		route.Get("/about", func(r *web.Request) *web.Response {
			about, ok := admin.AboutResource(r, r.URL.Query().Get("slug"))
			return web.JSON(map[string]any{"ok": ok, "label": about.Label, "create": about.Create, "fields": about.Fields})
		})
	})
	return nil
}

func rowsApp(t *testing.T, access func(*web.Request) error, extra ...func(*admin.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = access
			c.Resources = []admin.Resource{Founded{}, Categories{}, Companies{}}
			c.Plugins = []admin.Plugin{rowsPlugin{}}
			for _, f := range extra {
				f(c)
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
}

// A plugin reads a resource's records as its list shows them to this user:
// the resource's Query applies, BelongsTo columns come with their labels,
// and a condition and an order on a list column work.
func TestRowsReadsWhatTheListShows(t *testing.T) {
	client := rowsApp(t, allow)
	cat := Category{Name: "Bakery"}
	if err := model.Create(client.Context(), &cat); err != nil {
		t.Fatal(err)
	}
	day := func(s string) *time.Time { d, _ := time.Parse(time.DateOnly, s); return &d }
	for _, c := range []Company{
		{Name: "Old Mill", City: "Bursa", CategoryID: &cat.ID, FoundedOn: day("2001-03-04")},
		{Name: "New Oven", City: "Izmir", CategoryID: &cat.ID, FoundedOn: day("2020-05-06")},
		{Name: "Elsewhere", City: "Rize", FoundedOn: day("2021-01-01")},
	} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	read := func(params url.Values) *webtest.Response {
		return client.GetJSON("/admin/plugins/rows/read?" + params.Encode())
	}

	res := read(url.Values{"slug": {"founded"}, "column": {"name", "category_id", "founded_on"}, "from": {"2010-01-01"}, "order": {"-founded_on"}}).AssertOK()
	var got struct {
		Data   []map[string]any             `json:"data"`
		Labels map[string]map[string]string `json:"labels"`
	}
	if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Data) != 1 || got.Data[0]["name"] != "New Oven" {
		t.Fatalf("rows = %v (Elsewhere is left out by Query, Old Mill by the date)", got.Data)
	}
	if _, ok := got.Data[0]["city"]; ok {
		t.Errorf("a column not asked for came back: %v", got.Data[0])
	}
	if got.Labels["category_id"][idKey(got.Data[0]["category_id"])] != "Bakery" {
		t.Errorf("labels = %v", got.Labels)
	}
}

// A column the user may not see cannot be read or filtered on, a resource
// the panel does not have is a 404, and one the user may not view a 403.
func TestRowsRefusesWhatTheListWouldNot(t *testing.T) {
	client := rowsApp(t, allow)
	read := func(params url.Values) *webtest.Response {
		return client.GetJSON("/admin/plugins/rows/read?" + params.Encode())
	}
	read(url.Values{"slug": {"founded"}, "column": {"name", "city"}}).AssertStatus(400)
	read(url.Values{"slug": {"founded"}, "column": {"name"}, "order": {"city"}}).AssertStatus(400)
	read(url.Values{"slug": {"founded"}, "column": {"name"}, "from": {"2000-01-01"}}).AssertStatus(400)
	read(url.Values{"slug": {"nothing"}, "column": {"name"}}).AssertNotFound()

	denied := rowsApp(t, allow, func(c *admin.Config) {
		c.Resources = []admin.Resource{NoViewing{}, Categories{}, Companies{}}
	})
	denied.GetJSON("/admin/plugins/rows/read?slug=founded&column=name").AssertForbidden()
}

// NoViewing is Founded for a user who may not view it.
type NoViewing struct{ Founded }

func (NoViewing) Can(_ *web.Request, op admin.Op, _ *Company) error {
	if op == admin.OpView {
		return auth.Deny("no")
	}
	return nil
}

func idKey(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// AboutResource names a resource and the form a user may fill, and says
// nothing of one they may not view.
func TestAboutResource(t *testing.T) {
	client := rowsApp(t, allow)
	client.GetJSON("/admin/plugins/rows/about?slug=companies").AssertOK().
		AssertJSONPath("ok", true).AssertJSONPath("label", "Companies").AssertJSONPath("create", true).AssertJSONPath("fields.0", "name")
	// No form: nothing to create with.
	client.GetJSON("/admin/plugins/rows/about?slug=categories").AssertOK().AssertJSONPath("ok", true).AssertJSONPath("create", false)
	client.GetJSON("/admin/plugins/rows/about?slug=nothing").AssertOK().AssertJSONPath("ok", false)

	denied := rowsApp(t, allow, func(c *admin.Config) {
		c.Resources = []admin.Resource{NoViewing{}, Categories{}, Companies{}}
	})
	denied.GetJSON("/admin/plugins/rows/about?slug=founded").AssertOK().AssertJSONPath("ok", false).AssertJSONPath("label", "")
}
