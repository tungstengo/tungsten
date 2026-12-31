package admin_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/widget"
)

// DashProducts is what dashboards are built from in these tests; guests
// may not view it.
type DashProducts struct{ admin.Base[Product] }

func (DashProducts) Meta() admin.Meta { return admin.Meta{Slug: "products", Label: "Products"} }
func (DashProducts) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.Money("price").Currency("EUR"),
		column.Text("opens"),
		column.Date("created_at"),
	}
}
func (DashProducts) Form() []field.Field { return []field.Field{field.Text("name")} }
func (DashProducts) Tabs() []admin.Tab {
	return []admin.Tab{admin.NewTab("pricey", "Pricey").WhereGe("price", 1000)}
}
func (DashProducts) Can(r *web.Request, op admin.Op, _ *Product) error {
	u := auth.User[User](r)
	return auth.Allow(u != nil && u.Name != "Guest")
}

func newDashboardApp(t *testing.T) (*laraveltest.Client, User, User) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
			c.Resources = []admin.Resource{DashProducts{}}
			c.Dashboards = true
			c.Widgets = []widget.Widget{
				widget.TableCount("Products", "products").VisibleTo(admin.CanView("products")),
				widget.TableCount("Nothing", "products").VisibleTo(admin.CanView("missing")),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	ctx := client.Context()
	owner := User{Name: "Ada", Email: "ada@example.com", Password: "x"}
	guest := User{Name: "Guest", Email: "guest@example.com", Password: "x"}
	for _, u := range []*User{&owner, &guest} {
		if err := model.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	// Six products over the last days: 2 today, 1 yesterday, 3 a week ago.
	now := time.Now()
	for i, p := range []struct {
		price int64
		opens string
		ago   int
	}{{500, "09:00", 0}, {1500, "09:00", 0}, {2500, "10:00", 1}, {700, "10:00", 8}, {800, "11:00", 8}, {1200, "09:00", 8}} {
		opens := p.opens
		if err := model.Create(ctx, &Product{Name: "P" + string(rune('A'+i)), Price: p.price, Opens: &opens, CreatedAt: now.AddDate(0, 0, -p.ago)}); err != nil {
			t.Fatal(err)
		}
	}
	return client, owner, guest
}

// CanView asks the resource's own Can, not only the role matrix: the guest,
// whom DashProducts' Can turns away, does not see its widget.
func TestCanViewAsksTheResource(t *testing.T) {
	client, owner, guest := newDashboardApp(t)
	client.ActingAs(&owner).GetJSON("/admin/api/widgets").AssertJSONCount("widgets", 1).AssertJSONPath("widgets.0.label", "Products")
	client.ActingAs(&guest).GetJSON("/admin/api/widgets").AssertJSONCount("widgets", 0)
}

// A dashboard's save is one JSON object too.
func TestADashboardIsOneJSONObject(t *testing.T) {
	client, owner, _ := newDashboardApp(t)
	ada := client.ActingAs(&owner)
	for _, body := range []string{"", "null", "[]", `{"name":"A"}{"name":"B"}`, `{"name":"A"} x`} {
		// Laravel for Go refuses some itself (400); the panel the rest (422).
		if res := ada.PostBody("/admin/api/dashboards", "application/json", []byte(body)); res.Status != http.StatusBadRequest && res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%q: %d, want 400 or 422", body, res.Status)
		}
	}
	ada.GetJSON("/admin/api/dashboards").AssertJSONCount("data", 0)
	ada.PostBody("/admin/api/dashboards", "application/json", []byte(`{"name":"A","widgets":[]}`)).AssertCreated()
}

func TestDashboards(t *testing.T) {
	client, owner, guest := newDashboardApp(t)
	ada := client.ActingAs(&owner)

	ada.GetJSON("/admin/api/schema").AssertOK().AssertJSONPath("dashboards", true)
	ada.GetJSON("/admin/api/dashboards").AssertOK().
		AssertJSONPath("sources.0.slug", "products").
		AssertJSONPath("sources.0.numbers.0.name", "price").
		AssertJSONPath("sources.0.numbers.0.currency", "EUR").
		AssertJSONPath("sources.0.dates.0.name", "created_at").
		AssertJSONPath("sources.0.tabs.0.name", "pricey")

	widgets := []any{
		map[string]any{"id": "all", "type": "stat", "resource": "products", "metric": "count"},
		map[string]any{"id": "week", "type": "stat", "resource": "products", "metric": "sum", "column": "price", "date": "created_at", "days": 7},
		map[string]any{"id": "daily", "type": "line", "resource": "products", "metric": "count", "date": "created_at", "interval": "day", "days": 3},
		map[string]any{"id": "byopen", "type": "bar", "resource": "products", "metric": "sum", "column": "price", "group": "opens"},
		map[string]any{"id": "pricey", "type": "table", "resource": "products", "metric": "count", "group": "opens", "tab": "pricey"},
		map[string]any{"id": "avg", "type": "line", "resource": "products", "metric": "avg", "column": "price", "date": "created_at", "interval": "day", "days": 3},
		map[string]any{"id": "weekly", "type": "bar", "resource": "products", "metric": "count", "date": "created_at", "interval": "week", "days": 7},
	}
	ada.PostJSON("/admin/api/dashboards", map[string]any{"name": "Sales", "widgets": widgets, "shared": true}).AssertCreated()

	data := ada.GetJSON("/admin/api/dashboards/1/data").AssertOK()
	data.AssertJSONPath("data.0.data.value", 6).
		AssertJSONPath("data.1.data.value", 4500). // the last 7 days: 500 + 1500 + 2500 cents
		AssertJSONPath("data.1.currency", "EUR").
		AssertJSONCount("data.2.data.labels", 3).
		AssertJSONPath("data.2.data.values", []any{0, 1, 2}).
		AssertJSONPath("data.3.data.labels.0", "09:00"). // 500 + 1500 + 1200
		AssertJSONPath("data.3.data.values.0", 3200).
		AssertJSONPath("data.4.data.0.label", "09:00"). // pricey: 1500, 1200 at 09:00; 2500 at 10:00
		AssertJSONPath("data.4.data.0.value", 2).
		AssertJSONPath("data.5.data.values", []any{0, 2500, 1000}) // the day's average: (500 + 1500) / 2
	// Weekly bars start on a Monday, so the first is a whole week.
	var got struct {
		Data []struct {
			Data json.RawMessage `json:"data"`
		} `json:"data"`
	}
	var chart struct {
		Labels []string `json:"labels"`
	}
	if err := json.Unmarshal([]byte(data.Body), &got); err != nil || len(got.Data) < 7 || json.Unmarshal(got.Data[6].Data, &chart) != nil || len(chart.Labels) == 0 {
		t.Fatalf("weekly chart: %v\n%s", err, data.Body)
	}
	weekly := chart.Labels[0]
	if d, err := time.Parse(time.DateOnly, weekly); err != nil || d.Weekday() != time.Monday {
		t.Errorf("first weekly bar = %q, want a Monday", weekly)
	}

	// Shared: the guest sees the dashboard, not the products it is built
	// from, and may not change or delete it.
	g := client.ActingAs(&guest)
	g.GetJSON("/admin/api/dashboards").AssertOK().AssertJSONPath("data.0.name", "Sales").AssertJSONPath("data.0.mine", false).AssertJSONCount("sources", 0)
	g.GetJSON("/admin/api/dashboards/1/data").AssertOK().
		AssertJSONPath("data.0.failed", true).AssertJSONMissingPath("data.0.data").
		AssertJSONPath("data.4.failed", true).AssertJSONPath("data.4.denied", true)
	g.PatchJSON("/admin/api/dashboards/1", map[string]any{"name": "Mine now"}).AssertForbidden()
	g.DeleteJSON("/admin/api/dashboards/1").AssertForbidden()

	// Unshared, it is the owner's alone.
	client.ActingAs(&owner).PatchJSON("/admin/api/dashboards/1", map[string]any{"shared": false}).AssertOK()
	client.ActingAs(&guest).GetJSON("/admin/api/dashboards/1").AssertNotFound()

	// Widgets name only what the table shows, in shapes that make sense.
	for _, w := range map[string]map[string]any{
		"unknown column":    {"id": "x", "type": "stat", "resource": "products", "metric": "sum", "column": "secret"},
		"text summed":       {"id": "x", "type": "stat", "resource": "products", "metric": "sum", "column": "name"},
		"unknown resource":  {"id": "x", "type": "stat", "resource": "users", "metric": "count"},
		"line without time": {"id": "x", "type": "line", "resource": "products", "metric": "count"},
		"bad metric":        {"id": "x", "type": "stat", "resource": "products", "metric": "drop table"},
	} {
		client.ActingAs(&owner).PatchJSON("/admin/api/dashboards/1", map[string]any{"widgets": []any{w}}).AssertUnprocessable()
	}
	client.ActingAs(&owner).DeleteJSON("/admin/api/dashboards/1").AssertNoContent()
}

// Who may no longer see what a widget counts still moves it, takes it off
// and changes the others; they add none like it.
func TestAWidgetItsOwnerMayNoLongerSeeLocksNothing(t *testing.T) {
	client, owner, _ := newDashboardApp(t)
	count := map[string]any{"id": "all", "title": "All", "type": "stat", "resource": "products", "metric": "count"}
	week := map[string]any{"id": "week", "type": "stat", "resource": "products", "metric": "sum", "column": "price", "date": "created_at", "days": 7, "size": "half"}
	client.ActingAs(&owner).PostJSON("/admin/api/dashboards", map[string]any{"name": "Sales", "widgets": []any{count, week}}).AssertCreated()

	// DashProducts' Can turns away whoever is called Guest.
	if _, err := db.Table("users").WhereEq("id", owner.ID).Update(client.Context(), db.Values{"name": "Guest"}); err != nil {
		t.Fatal(err)
	}
	owner.Name = "Guest"
	ada := client.ActingAs(&owner)
	const board = "/admin/api/dashboards/1"
	ada.GetJSON(board+"/data").AssertOK().AssertJSONPath("data.0.denied", true).AssertJSONPath("data.1.denied", true)
	ada.PatchJSON(board, map[string]any{"widgets": []any{week, count}}).AssertOK()
	ada.GetJSON(board).AssertOK().AssertJSONPath("widgets.0.id", "week").AssertJSONPath("widgets.1.id", "all")

	changed, added := maps.Clone(week), maps.Clone(count)
	changed["metric"], added["id"] = "avg", "new"
	for what, widgets := range map[string][]any{"changed": {changed, count}, "added": {week, count, added}} {
		if s := ada.PatchJSON(board, map[string]any{"widgets": widgets}).Status; s != 422 {
			t.Errorf("a widget %s on what its owner may not see answers %d", what, s)
		}
	}
	ada.PostJSON("/admin/api/dashboards", map[string]any{"name": "Again", "widgets": []any{week}}).AssertUnprocessable()

	ada.PatchJSON(board, map[string]any{"widgets": []any{count}}).AssertOK()
	ada.GetJSON(board).AssertOK().AssertJSONCount("widgets", 1).AssertJSONPath("widgets.0.id", "all")
}

// A badge over true and false is named in a chart as in the list, whatever
// the database calls true.
func TestADashboardNamesABadgesValues(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Resources, c.Dashboards = []admin.Resource{Firms{}, Categories{}, Companies{}}, true
	})
	seed(t, client, 3)
	signIn(t, client, "admin@example.com")
	res := client.PostJSON("/admin/api/dashboards", map[string]any{"name": "Firms", "widgets": []any{
		map[string]any{"id": "live", "type": "table", "resource": "firms", "metric": "count", "group": "published"},
	}}).AssertCreated()
	var made struct{ ID int64 }
	decode(t, res.Body, &made)
	client.GetJSON("/admin/api/dashboards/"+idKey(made.ID)+"/data").AssertOK().
		AssertJSONPath("data.0.data.0.label", "Live").AssertJSONPath("data.0.data.1.label", "Draft")
}

// Widgets that do not parse leave a dashboard empty rather than unopenable,
// so its owner can fill it again.
func TestADashboardWhoseWidgetsDoNotParseStillOpens(t *testing.T) {
	client, owner, _ := newDashboardApp(t)
	ada := client.ActingAs(&owner)
	ada.PostJSON("/admin/api/dashboards", map[string]any{"name": "Sales", "widgets": []any{
		map[string]any{"id": "all", "type": "stat", "resource": "products", "metric": "count"},
	}}).AssertCreated()
	if _, err := db.Table("admin_dashboards").WhereEq("id", 1).Update(client.Context(), db.Values{"widgets": `[{"id":"all"`}); err != nil {
		t.Fatal(err)
	}
	ada.GetJSON("/admin/api/dashboards/1").AssertOK().AssertJSONPath("name", "Sales").AssertJSONCount("widgets", 0)
	ada.GetJSON("/admin/api/dashboards/1/data").AssertOK().AssertJSONCount("data", 0)
}

// A widget that fails is not one the user may not see: it is marked as
// failed alone, the log says why, and the others show. The app's Query
// panics here.
func TestAFailedDashboardWidgetIsNotARefusedOne(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Resources, c.Dashboards = []admin.Resource{failing{auditCompanies{table: []column.Column{column.Text("name")}}}, Categories{}}, true
	})
	signIn(t, client, "admin@example.com")
	res := client.PostJSON("/admin/api/dashboards", map[string]any{"name": "Both", "widgets": []any{
		map[string]any{"id": "broken", "type": "stat", "resource": "companies", "metric": "count"},
		map[string]any{"id": "whole", "type": "stat", "resource": "categories", "metric": "count"},
	}}).AssertCreated()
	var made struct{ ID int64 }
	decode(t, res.Body, &made)

	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(was)
	data := "/admin/api/dashboards/" + idKey(made.ID) + "/data"
	client.GetJSON(data).AssertOK().AssertJSONPath("data.0.failed", false)
	if strings.Contains(log.String(), "widget failed") {
		t.Errorf("a widget that did not fail is logged: %s", log.String())
	}
	client.GetJSON(data+"?as=nobody").AssertOK().
		AssertJSONPath("data.0.failed", true).AssertJSONPath("data.0.denied", false).
		AssertJSONPath("data.1.id", "whole").AssertJSONPath("data.1.failed", false)
	for _, want := range []string{"widget failed", "resource=companies", "stack="} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log lacks %q: %s", want, log.String())
		}
	}
}

// A number whose comparison cannot be computed shows without its change,
// and the log says why. The days before hold two amounts whose sum is more
// than SQLite counts to.
func TestAFailedComparisonIsLogged(t *testing.T) {
	if testDatabaseURL() != "sqlite::memory:" {
		t.Skip("the other databases add these amounts up")
	}
	client, owner, _ := newDashboardApp(t)
	for range 2 {
		if err := model.Create(client.Context(), &Product{Name: "Huge", Price: math.MaxInt64, CreatedAt: time.Now().AddDate(0, 0, -45)}); err != nil {
			t.Fatal(err)
		}
	}
	ada := client.ActingAs(&owner)
	ada.PostJSON("/admin/api/dashboards", map[string]any{"name": "Sales", "widgets": []any{
		map[string]any{"id": "sum", "type": "stat", "resource": "products", "metric": "sum", "column": "price", "date": "created_at", "days": 30},
	}}).AssertCreated()

	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(was)
	body := ada.GetJSON("/admin/api/dashboards/1/data").AssertOK().AssertJSONPath("data.0.data.value", 7200).Body
	if strings.Contains(body, `"delta"`) {
		t.Errorf("a change with nothing to compare to: %s", body)
	}
	if !strings.Contains(log.String(), "could not be compared") {
		t.Errorf("the log does not say why: %s", log.String())
	}
}

// A seeder makes a dashboard with CreateDashboard; shared, everyone opens
// it and its numbers are computed as from the editor's.
func TestCreateDashboard(t *testing.T) {
	client, owner, guest := newDashboardApp(t)
	ctx := client.Context()
	id, err := admin.CreateDashboard(ctx, owner.ID, admin.Dashboard{Name: " Overview ", Shared: true, Widgets: []admin.DashboardWidget{
		{ID: "all", Label: "Products", Type: "stat", Resource: "products", Metric: "count"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&guest).GetJSON("/admin/api/dashboards").AssertOK().
		AssertJSONPath("data.0.name", "Overview").AssertJSONPath("data.0.mine", false)
	client.ActingAs(&owner).GetJSON("/admin/api/dashboards/"+strconv.FormatInt(id, 10)+"/data").AssertOK().
		AssertJSONPath("data.0.data.value", 6)

	for _, d := range []admin.Dashboard{
		{Name: " "},
		{Name: "Bad", Widgets: []admin.DashboardWidget{{ID: "x", Type: "pie", Resource: "products", Metric: "count"}}},
	} {
		if _, err := admin.CreateDashboard(ctx, owner.ID, d); err == nil {
			t.Errorf("CreateDashboard(%+v) saved it", d)
		}
	}
}

// From a loss to a gain is a rise, and to a deeper loss a fall.
func TestAStatRisesFromALoss(t *testing.T) {
	for name, c := range map[string]struct {
		sale int64
		want float64
	}{"to a gain": {-3200, 104}, "to a deeper loss": {-157200, -50}} {
		t.Run(name, func(t *testing.T) {
			client, owner, _ := newDashboardApp(t) // which sold for 72.00 of late
			for daysAgo, price := range map[int]int64{45: -100000, 1: c.sale} {
				if err := model.Create(client.Context(), &Product{Name: "Refund", Price: price, CreatedAt: time.Now().AddDate(0, 0, -daysAgo)}); err != nil {
					t.Fatal(err)
				}
			}
			ada := client.ActingAs(&owner)
			ada.PostJSON("/admin/api/dashboards", map[string]any{"name": "Sales", "widgets": []any{
				map[string]any{"id": "sum", "type": "stat", "resource": "products", "metric": "sum", "column": "price", "date": "created_at", "days": 30},
			}}).AssertCreated()
			ada.GetJSON("/admin/api/dashboards/1/data").AssertOK().AssertJSONPath("data.0.data.delta", c.want)
		})
	}
}

type piecesOfBills struct{ Bills }

func (piecesOfBills) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Number("pieces")}
}

// A chart by a column's values shows the largest groups. PostgreSQL puts
// those without a sum first, and they took every place on the chart.
func TestAChartsLargestGroupsComeBeforeEmptyOnes(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{piecesOfBills{}}; c.Dashboards = true })
	signIn(t, client, "admin@example.com")
	for i := range 15 {
		b := &Bill{Name: "Bill " + strconv.Itoa(10+i)}
		if i >= 12 {
			pieces := int64(100 * i)
			b.Pieces = &pieces
		}
		if err := model.Create(client.Context(), b); err != nil {
			t.Fatal(err)
		}
	}
	client.PostJSON("/admin/api/dashboards", map[string]any{"name": "Pieces", "widgets": []any{
		map[string]any{"id": "top", "type": "bar", "resource": "bills", "metric": "sum", "column": "pieces", "group": "name"},
	}}).AssertCreated()
	client.GetJSON("/admin/api/dashboards/1/data").AssertOK().
		AssertJSONPath("data.0.data.labels.0", "Bill 24").AssertJSONPath("data.0.data.values.0", 1400).
		AssertJSONPath("data.0.data.values.2", 1200).AssertJSONPath("data.0.data.values.3", 0)
}
