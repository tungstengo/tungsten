package admin_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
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

// The tests of what the second review before 0.1 found about reading.

func done(*web.Request, action.Input) (action.Result, error) { return action.Message("done"), nil }

func putCompanies(t *testing.T, client *laraveltest.Client, companies ...Company) []int64 {
	t.Helper()
	ids := make([]int64, len(companies))
	for i := range companies {
		if err := model.Create(client.Context(), &companies[i]); err != nil {
			t.Fatal(err)
		}
		ids[i] = companies[i].ID
	}
	return ids
}

// The log, and an action that is refused, name a record by its first text
// field: not for a user from whom the column of that name is hidden.
func TestNoRecordIsNamedByAHiddenColumn(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		table:   []column.Column{column.Text("name").VisibleTo(as("boss")), column.Text("city")},
		form:    []field.Field{field.Text("name"), field.Text("city")},
		actions: []action.Action{action.Bulk("publish", "Publish").When("published", false).Handle(done)},
	})
	id := jsonID(t, client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Harbour Nine", "city": "Rize"}).AssertCreated())
	client.PatchJSON(recordURL("companies", id)+"?as=boss", map[string]any{"city": "Bursa"}).AssertOK()
	client.GetJSON("/admin/api/activity?as=boss").AssertOK().AssertJSONPath("data.0.title", "Harbour Nine")
	client.GetJSON("/admin/api/activity").AssertOK().AssertJSONCount("data", 2).AssertDontSee("Harbour").AssertSee("Bursa")

	if _, err := db.Table("companies").Update(client.Context(), db.Values{"published": true}); err != nil {
		t.Fatal(err)
	}
	refused := map[string]any{"ids": []any{id}}
	client.PostJSON("/admin/api/r/companies/actions/publish?as=boss", refused).AssertForbidden().AssertSee("Harbour Nine")
	client.PostJSON("/admin/api/r/companies/actions/publish", refused).AssertForbidden().AssertDontSee("Harbour")
}

// An action's form that starts from the record leaves a hidden column's
// value out. The field stays, so the action still works.
func TestAnActionsFormStartsWithoutAHiddenColumn(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		table: []column.Column{column.Text("name"), column.Text("tier").VisibleTo(as("boss"))},
		form:  []field.Field{field.Text("name"), field.Text("tier")},
		actions: []action.Action{action.Row("propose", "Propose a tier").FromRecord().
			Form(field.Text("name"), field.Text("tier")).Handle(done)},
	})
	gold := "gold"
	id := putCompanies(t, client, Company{Name: "Ada", Tier: &gold})[0]
	values := fmt.Sprintf("/admin/api/r/companies/actions/propose/values/%d", id)
	client.GetJSON(values).AssertOK().AssertJSONPath("values.name", "Ada").AssertJSONMissingPath("values.tier")
	client.GetJSON(values+"?as=boss").AssertOK().AssertJSONPath("values.tier", "gold")
}

// The log leaves out what an action was given in a field its reader may not
// see, as the action's own form does.
func TestTheLogHidesAnActionsHiddenField(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		table: []column.Column{column.Text("name")},
		form:  []field.Field{field.Text("name")},
		actions: []action.Action{action.Bulk("settle", "Settle").Form(
			field.Text("note"), field.Text("fee").VisibleTo(as("boss"))).Handle(done)},
	})
	id := putCompanies(t, client, Company{Name: "Ada"})[0]
	client.PostJSON("/admin/api/r/companies/actions/settle?as=boss", map[string]any{"ids": []any{id}, "values": map[string]any{"note": "agreed", "fee": "98765"}}).AssertOK()
	client.GetJSON("/admin/api/activity?as=boss").AssertOK().AssertJSONPath("data.0.changes.fee", "98765")
	client.GetJSON("/admin/api/activity").AssertOK().AssertJSONPath("data.0.changes.note", "agreed").AssertJSONMissingPath("data.0.changes.fee")
}

// cityOf narrows the companies to the city named after the user.
type cityOf struct{ auditCompanies }

func (cityOf) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	if u := auth.User[User](r); u != nil && !u.IsAdmin {
		return q.WhereEq("city", u.Name)
	}
	return q
}

// A header action's entry names no record. Where users see records of their
// own, what was typed in its form is for who typed it and the super role.
func TestAHeaderActionsValuesAreForWhoTypedThem(t *testing.T) {
	client := newAuthApp(t, withRoles, func(c *admin.Config) {
		c.Resources = []admin.Resource{cityOf{auditCompanies{
			table:   []column.Column{column.Text("name")},
			actions: []action.Action{action.Header("invite", "Invite").Form(field.Text("email")).Handle(done)},
		}}}
	})
	var colleague User
	if u, err := model.Query[User]().WhereEq("email", "user@example.com").First(client.Context()); err != nil {
		t.Fatal(err)
	} else {
		colleague = User{Name: "Dilek", Email: "dilek@example.com", Password: u.Password}
	}
	if err := model.Create(client.Context(), &colleague); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "admin@example.com")
	client.PutJSON("/admin/api/roles", map[string]any{"editor": map[string]any{"companies": []any{"view", "action"}}}).AssertOK()
	signIn(t, client, "user@example.com")
	client.PostJSON("/admin/api/r/companies/actions/invite", map[string]any{"values": map[string]any{"email": "guest@example.com"}}).AssertOK()
	client.GetJSON("/admin/api/activity").AssertOK().AssertJSONPath("data.0.changes.email", "guest@example.com")
	signIn(t, client, "dilek@example.com")
	client.GetJSON("/admin/api/activity").AssertOK().AssertJSONPath("data.0.action", "invite").AssertDontSee("guest@example.com")
	signIn(t, client, "admin@example.com") // the super role
	client.GetJSON("/admin/api/activity").AssertOK().AssertSee("guest@example.com")
}

// guardedCategories and guardedFeatures show some of their records to the
// boss only.
type guardedCategories struct{ Categories }

func (guardedCategories) Can(r *web.Request, _ admin.Op, _ *Category) error {
	return auth.Allow(as("boss")(r))
}

type guardedFeatures struct{ Features }

func (guardedFeatures) Query(r *web.Request, q *model.Builder[Feature]) *model.Builder[Feature] {
	if as("boss")(r) {
		return q
	}
	return q.WhereEq("secret", false)
}

type movableCompanies struct{ ManyCompanies }

func (movableCompanies) Actions() []action.Action {
	return []action.Action{action.Bulk("move", "Move").Form(field.BelongsTo("category_id", "categories")).Handle(done)}
}

// The log names a related record only to a reader who may see it, in an
// action's BelongsTo and in a form's BelongsToMany, and a listener hears
// the names as text.
func TestTheLogNamesTheRelatedRecordsItsReaderSees(t *testing.T) {
	heard := &changes{}
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Listeners: []laravel.Listener{laravel.Listen(heard.hear)},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess, c.ActivityLog = allow, true
			c.Resources = []admin.Resource{movableCompanies{}, guardedCategories{}, guardedFeatures{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	cat := Category{Name: "Under review"}
	if err := model.Create(client.Context(), &cat); err != nil {
		t.Fatal(err)
	}
	open, secret := Feature{Name: "Garden"}, Feature{Name: "Safe room", Secret: true}
	for _, f := range []*Feature{&open, &secret} {
		if err := model.Create(client.Context(), f); err != nil {
			t.Fatal(err)
		}
	}
	id := jsonID(t, client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Ada", "city": "Rize", "features": []any{open.ID, secret.ID}}).AssertCreated())
	client.PatchJSON(recordURL("companies", id)+"?as=boss", map[string]any{"name": "Ada", "city": "Rize", "features": []any{secret.ID}}).AssertOK()
	client.PostJSON("/admin/api/r/companies/actions/move?as=boss", map[string]any{"ids": []any{id}, "values": map[string]any{"category_id": cat.ID}}).AssertOK()

	client.GetJSON("/admin/api/activity?as=boss").AssertOK().
		AssertJSONPath("data.0.changes.category_id", "Under review").
		AssertJSONPath("data.1.changes.features.from", "Garden, Safe room").AssertJSONPath("data.1.changes.features.to", "Safe room").
		AssertJSONPath("data.2.changes.features", "Garden, Safe room")
	client.GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("data.0.changes.category_id", fmt.Sprintf("#%d", cat.ID)).
		AssertJSONPath("data.1.changes.features.from", fmt.Sprintf("Garden, #%d", secret.ID)).
		AssertJSONPath("data.2.changes.features", fmt.Sprintf("Garden, #%d", secret.ID)).
		AssertJSONPath("data.2.changes.name", "Ada").
		AssertDontSee("Under review").AssertDontSee("Safe room").AssertDontSee("_related")

	if len(heard.got) != 3 {
		t.Fatalf("heard %v", heard.actions())
	}
	if got := heard.got[0].Values["features"]; got != "Garden, Safe room" {
		t.Errorf("a create's listener hears %#v", got)
	}
	if got := heard.got[1].Changes["features"]; got != (admin.Change{From: "Garden, Safe room", To: "Safe room"}) {
		t.Errorf("an update's listener hears %#v", got)
	}
	if got := heard.got[2].Values["category_id"]; got != "Under review" {
		t.Errorf("an action's listener hears %#v", got)
	}
}

// Entries written before the log kept ids hold names alone: nothing tells
// whether their reader may see them, unless they may see every one.
func TestOldEntriesNameNoRelatedRecordInDoubt(t *testing.T) {
	for name, c := range map[string]struct {
		features admin.Resource
		want     bool
	}{"rules of their own": {guardedFeatures{}, false}, "open to all": {openFeatures{}, true}} {
		t.Run(name, func(t *testing.T) {
			client := newAuditApp(t, ManyCompanies{}, c.features)
			id := putCompanies(t, client, Company{Name: "Ada"})[0]
			for action, changes := range map[string]string{
				"created": `{"features":"Safe room","name":"Ada"}`,
				"updated": `{"features":{"from":null,"to":"Safe room"},"name":{"from":"A","to":"Ada"}}`,
			} {
				if err := db.Table("admin_activity").Insert(client.Context(), db.Values{
					"resource": "companies", "record_id": fmt.Sprint(id), "action": action, "changes": changes, "created_at": date.Now(client.Context()),
				}); err != nil {
					t.Fatal(err)
				}
			}
			body := client.GetJSON("/admin/api/activity").AssertOK().AssertJSONCount("data", 2).AssertSee("Ada").Body
			if n := strings.Count(body, "Safe room"); (n == 2) != c.want || (n == 0) == c.want {
				t.Errorf("the feature is named %d times: %s", n, body)
			}
		})
	}
}

type openFeatures struct{ admin.Base[Feature] }

func (openFeatures) Meta() admin.Meta       { return admin.Meta{Slug: "features"} }
func (openFeatures) Table() []column.Column { return []column.Column{column.Text("name")} }

// failing's Query fails for one user, as an app's own mistake may.
type failing struct{ auditCompanies }

func (failing) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	if as("nobody")(r) {
		var u *User
		return q.WhereEq("name", u.Name)
	}
	return q
}

// A panic in the app's own code is one failed request, also where the panel
// asks several questions side by side: a server that went down with it
// would take this test along.
func TestAPanicInTheAppIsOneFailedRequest(t *testing.T) {
	mine := func(r *web.Request) (widget.Stat, error) {
		if as("nobody")(r) {
			panic("no such user")
		}
		return widget.Stat{Value: 7}, nil
	}
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = allow
		c.Resources = []admin.Resource{failing{auditCompanies{table: []column.Column{column.Text("name")}}}}
		c.Widgets = []widget.Widget{widget.NewStat("Mine", mine), widget.NewStat("Kept", mine).CacheFor(time.Minute)}
	})
	for _, path := range []string{"/admin/api/r/companies", "/admin/api/r/companies/counts", "/admin/api/totals"} {
		client.GetJSON(path + "?as=nobody").AssertStatus(http.StatusInternalServerError)
		client.GetJSON(path).AssertOK()
	}
	client.GetJSON("/admin/api/widgets?as=nobody").AssertOK().AssertJSONPath("widgets.0.failed", true).AssertJSONPath("widgets.1.failed", true)
	client.GetJSON("/admin/api/widgets").AssertOK().AssertJSONPath("widgets.0.data.value", 7.0).AssertJSONPath("widgets.1.data.value", 7.0)
}

// tierTabs has a tab on the tier, whose column is the boss's, and one on a
// column that is on no list.
type tierTabs struct{ auditCompanies }

func (tierTabs) Tabs() []admin.Tab {
	return []admin.Tab{admin.NewTab("gold", "Gold").Where("tier", "gold"), admin.NewTab("live", "Live").Where("published", true)}
}

// A tab, a record's list of related records and the suggestions of a shared
// pool of tags tell nothing of a column hidden from the user.
func TestNothingNarrowsByAHiddenColumn(t *testing.T) {
	gold := "gold"
	t.Run("tabs", func(t *testing.T) {
		client := newAuditApp(t, tierTabs{auditCompanies{
			table: []column.Column{column.Text("name"), column.Text("tier").VisibleTo(as("boss"))},
			form:  []field.Field{field.Text("name")},
		}})
		putCompanies(t, client, Company{Name: "Ada", Tier: &gold}, Company{Name: "Bora", Published: true})
		client.GetJSON("/admin/api/r/companies?tab=gold&as=boss").AssertOK().AssertJSONPath("total", 1)
		client.GetJSON("/admin/api/r/companies?tab=gold").AssertOK().AssertJSONPath("total", 2)
		client.GetJSON("/admin/api/r/companies?tab=live").AssertOK().AssertJSONPath("total", 1)
		client.GetJSON("/admin/api/r/companies/counts").AssertOK().AssertJSONPath("tabs.live", 1.0).AssertJSONMissingPath("tabs.gold")
		client.GetJSON("/admin/api/schema").AssertOK().AssertDontSee("Gold").AssertSee("Live")
		client.GetJSON("/admin/api/schema?as=boss").AssertOK().AssertSee("Gold")
	})
	t.Run("a relation", func(t *testing.T) {
		client := newAuditApp(t, auditCompanies{
			table: []column.Column{column.Text("name"), column.BelongsTo("category_id", "categories").Display("name").VisibleTo(as("boss"))},
			form:  []field.Field{field.Text("name")},
		}, Categories{})
		cat := Category{Name: "C"}
		if err := model.Create(client.Context(), &cat); err != nil {
			t.Fatal(err)
		}
		putCompanies(t, client, Company{Name: "Ada", CategoryID: &cat.ID}, Company{Name: "Bora"})
		list := fmt.Sprintf("/admin/api/r/companies?parent=categories&parent_id=%d", cat.ID)
		client.GetJSON(list+"&as=boss").AssertOK().AssertJSONPath("total", 1)
		client.GetJSON(list).AssertNotFound()
		client.GetJSON("/admin/api/schema?as=boss").AssertOK().AssertSee("foreign_key")
		client.GetJSON("/admin/api/schema").AssertOK().AssertDontSee("foreign_key")
	})
	t.Run("shared tags", func(t *testing.T) {
		client := newAuditApp(t, auditCompanies{
			table: []column.Column{column.Text("name")},
			form:  []field.Field{field.Text("name"), field.Tags("topics").Shared()},
		}, taggedCategories{})
		client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "topics": "urgent"}).AssertCreated()
		client.PostJSON("/admin/api/r/categories?as=boss", map[string]any{"name": "C", "topics": "under-review"}).AssertCreated()
		client.GetJSON("/admin/api/tags/companies/topics?q=u&as=boss").AssertOK().AssertJSONCount("data", 2)
		client.GetJSON("/admin/api/tags/companies/topics?q=u").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.name", "urgent")
	})
}

type taggedCategories struct{ admin.Base[Category] }

func (taggedCategories) Meta() admin.Meta { return admin.Meta{Slug: "categories"} }
func (taggedCategories) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Tags("topics").Shared().VisibleTo(as("boss"))}
}
func (taggedCategories) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Tags("topics").Shared()}
}

// One read of the log may ask after many records, so it is limited.
func TestTheLogIsLimited(t *testing.T) {
	client := newAuditApp(t, auditCompanies{table: []column.Column{column.Text("name")}}).Freeze()
	for range 120 {
		client.GetJSON("/admin/api/activity").AssertOK()
	}
	client.GetJSON("/admin/api/activity").AssertTooManyRequests()
}

// Two pages may each have a widget of one label in one place: a kept value
// is its own page's.
func TestAKeptWidgetIsItsPages(t *testing.T) {
	stat := func(v float64) widget.Widget {
		return widget.NewStat("Open", func(*web.Request) (widget.Stat, error) { return widget.Stat{Value: v}, nil }).CacheFor(time.Hour)
	}
	client := newAuthApp(t, func(c *admin.Config) {
		c.Pages = []page.Page{page.New("orders", "Orders").Blocks(page.Widgets(stat(1))), page.New("tickets", "Tickets").Blocks(page.Widgets(stat(2)))}
	})
	signIn(t, client, "admin@example.com")
	for name, want := range map[string]string{"orders": `"value":1`, "tickets": `"value":2`} {
		for range 2 {
			client.GetJSON("/admin/api/pages/" + name).AssertOK().AssertSee(want)
		}
	}
}

// leaver is a user with a trash.
type leaver struct {
	ID            int64
	Name          string
	Email         string
	Password      string `json:"-"`
	RememberToken *string
	IsAdmin       bool
	DeletedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (leaver) TableName() string        { return "users" }
func (u leaver) AuthIdentifier() string { return fmt.Sprint(u.ID) }
func (u leaver) AuthPassword() string   { return u.Password }
func (u leaver) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

type leavers struct{ admin.Base[leaver] }

func (leavers) Meta() admin.Meta       { return admin.Meta{Slug: "users", SoftDeletes: true} }
func (leavers) Table() []column.Column { return []column.Column{column.Text("name")} }
func (leavers) Form() []field.Field    { return []field.Field{field.Text("name")} }

// A user in the trash of the panel's own users resource is out: of the
// session they have, and of a new one. Restored, they are back.
func TestAUserInTheTrashIsOut(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[leaver]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[leaver](r) != nil) }
			c.Resources = []admin.Resource{leavers{}, Companies{}, Categories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, name := range []string{"ada", "bo"} {
		u := leaver{Name: name, Email: name + "@example.com", Password: hashed}
		if err := model.Create(client.Context(), &u); err != nil {
			t.Fatal(err)
		}
		ids[name] = u.ID
	}
	ada, bo := client.NewBrowser(), client.NewBrowser()
	signIn(t, ada, "ada@example.com")
	signIn(t, bo, "bo@example.com")
	bo.GetJSON("/admin/api/r/companies").AssertOK()

	ada.DeleteJSON(recordURL("users", ids["bo"])).AssertSuccessful()
	bo.GetJSON("/admin/api/r/companies").AssertForbidden()
	client.NewBrowser().PostJSON("/admin/api/login", map[string]any{"email": "bo@example.com", "password": "password"}).AssertForbidden()
	ada.GetJSON("/admin/api/r/companies").AssertOK()

	ada.PostJSON("/admin/api/r/users/actions/restore", map[string]any{"ids": []any{ids["bo"]}}).AssertOK()
	signIn(t, client.NewBrowser(), "bo@example.com")
}

// namesOnly is a second model of the companies table that leaves out the
// tenant's column, city.
type namesOnly struct {
	ID   int64
	Name string
}

func (namesOnly) TableName() string { return "companies" }

type nameList struct{ admin.Base[namesOnly] }

func (nameList) Meta() admin.Meta       { return admin.Meta{Slug: "names"} }
func (nameList) Table() []column.Column { return []column.Column{column.Text("name")} }

// admin:doctor says when a table is split by tenant and a model of it is
// not: such a resource shows every tenant's records.
func TestDoctorWarnsOfAModelWithoutItsTenant(t *testing.T) {
	client := newAuthApp(t, withCityTenants, func(c *admin.Config) { c.Resources = []admin.Resource{Companies{}, Categories{}, nameList{}} })
	client.Command("admin:doctor").AssertSuccessful().
		AssertErrorOutputContains("The table companies has the tenant's column city, but namesOnly has no field for it: the resource \"names\" shows every tenant's records to all.")
}

// viewedCompanies are everyone's to view, and the boss's to change.
type viewedCompanies struct{ auditCompanies }

func (viewedCompanies) Can(r *web.Request, op admin.Op, _ *Company) error {
	return auth.Allow(op == admin.OpView || as("boss")(r))
}

// A field in no column is for those who may open the edit form. The log
// showed its values to everyone who may view the record.
func TestTheLogKeepsWhatOnlyTheFormShows(t *testing.T) {
	client := newAuditApp(t, viewedCompanies{auditCompanies{
		table: []column.Column{column.Text("name")},
		form:  []field.Field{field.Text("name"), field.Textarea("notes"), field.Text("city")},
	}})
	id := jsonID(t, client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Ada Ltd", "notes": "pays late", "city": "Bursa"}).AssertCreated())
	client.PatchJSON(recordURL("companies", id)+"?as=boss", map[string]any{"name": "Ada", "notes": "owes 40000"}).AssertOK()
	client.PatchJSON(recordURL("companies", id)+"?as=boss", map[string]any{"notes": "paid"}).AssertOK()
	gone := jsonID(t, client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Bora", "notes": "pays late"}).AssertCreated())
	if _, err := db.Table("companies").WhereEq("id", gone).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}

	for _, of := range []string{"", fmt.Sprintf("&resource=companies&record=%d", id)} {
		client.GetJSON("/admin/api/activity?as=boss" + of).AssertOK().
			AssertSee("pays late").AssertSee("owes 40000").AssertSee("Bursa").AssertSee("Ada Ltd")
		// The viewer still reads who changed what else, and when.
		client.GetJSON("/admin/api/activity?as=viewer" + of).AssertOK().
			AssertDontSee("pays late").AssertDontSee("owes 40000").AssertDontSee("Bursa").
			AssertDontSee(`"notes"`).AssertSee(`"name":{"from":"Ada Ltd","to":"Ada"}`)
	}
	client.GetJSON(fmt.Sprintf("/admin/api/activity?as=viewer&resource=companies&record=%d", id)).AssertJSONCount("data", 3)
}

// cityCompanies are everyone's to view, and to change for those of their city.
type cityCompanies struct{ auditCompanies }

func (cityCompanies) Can(r *web.Request, op admin.Op, c *Company) error {
	return auth.Allow(op == admin.OpView || as("boss")(r) || op == admin.OpUpdate && (c == nil || c.City == r.URL.Query().Get("as")))
}

// A record in the trash is asked too who may change it. The log asked its
// resource as a whole, so the values only the form shows came out with the
// deletion.
func TestTheLogKeepsWhatOnlyTheFormShowsOfATrashedRecord(t *testing.T) {
	client := newAuditApp(t, cityCompanies{auditCompanies{
		meta:  admin.Meta{SoftDeletes: true},
		table: []column.Column{column.Text("name"), column.Text("city")},
		form:  []field.Field{field.Text("name"), field.Text("city"), field.Textarea("notes")},
	}})
	id := jsonID(t, client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Ada", "city": "Bursa", "notes": "owes 40000"}).AssertCreated())
	told := func(when string) {
		t.Helper()
		for _, of := range []string{"", fmt.Sprintf("&resource=companies&record=%d", id)} {
			t.Log(when, of)
			client.GetJSON("/admin/api/activity?as=boss" + of).AssertOK().AssertSee("owes 40000")
			client.GetJSON("/admin/api/activity?as=Bursa" + of).AssertOK().AssertSee("owes 40000")
			client.GetJSON("/admin/api/activity?as=Izmir" + of).AssertOK().AssertSee("Ada").AssertDontSee("owes 40000")
		}
	}
	told("in the list")
	client.DeleteJSON(recordURL("companies", id) + "?as=boss").AssertNoContent()
	told("in the trash")
}

// Tags that only a form shows are for those who may use it; in a column or a
// filter they are for whoever may view the records.
func TestTagSuggestionsAreForWhoSeesTheTags(t *testing.T) {
	form := []field.Field{field.Text("name"), field.Tags("topics").Shared()}
	name := column.Text("name")
	for _, c := range []struct {
		what   string
		res    auditCompanies
		viewer int
	}{
		{"in the form", auditCompanies{form: form, table: []column.Column{name}}, 0},
		{"in a column", auditCompanies{form: form, table: []column.Column{name, column.Tags("topics").Shared()}}, 1},
		{"in a column of another name", auditCompanies{form: form, table: []column.Column{name, column.Tags("labels").Shared("topics")}}, 1},
		{"in a filter", auditCompanies{form: form, table: []column.Column{name}, filters: []filter.Filter{filter.Tags("topics")}}, 1},
	} {
		t.Run(c.what, func(t *testing.T) {
			client := newAuditApp(t, viewedCompanies{c.res})
			client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Ada", "topics": "under-review"}).AssertCreated()
			client.GetJSON("/admin/api/tags/companies/topics?as=boss").AssertOK().AssertJSONCount("data", 1)
			client.GetJSON("/admin/api/tags/companies/topics?as=viewer").AssertOK().AssertJSONCount("data", c.viewer)
		})
	}
}

// watchedCategories hide their topics on the field, as they have no column.
type watchedCategories struct{ admin.Base[Category] }

func (watchedCategories) Meta() admin.Meta       { return admin.Meta{Slug: "categories"} }
func (watchedCategories) Table() []column.Column { return []column.Column{column.Text("name")} }
func (watchedCategories) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Tags("topics").Shared().VisibleTo(as("boss"))}
}
func (watchedCategories) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("companies", "category_id")}
}

// What is hidden on a field in no column was hidden from the forms, and told
// by another resource's tag suggestions and by a list of related records.
func TestAFieldHiddenByItselfIsNotToldElsewhere(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		table: []column.Column{column.Text("name")},
		form:  []field.Field{field.Text("name"), field.Tags("topics").Shared(), field.BelongsTo("category_id", "categories").VisibleTo(as("boss"))},
	}, watchedCategories{})
	category := jsonID(t, client.PostJSON("/admin/api/r/categories?as=boss", map[string]any{"name": "Watched", "topics": "under-review"}).AssertCreated())
	client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Ada", "topics": "urgent", "category_id": category}).AssertCreated()

	client.GetJSON("/admin/api/tags/companies/topics?as=boss").AssertOK().AssertJSONCount("data", 2)
	client.GetJSON("/admin/api/tags/companies/topics?as=clerk").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.name", "urgent")

	list := fmt.Sprintf("/admin/api/r/companies?parent=categories&parent_id=%d", category)
	client.GetJSON(list+"&as=boss").AssertOK().AssertJSONPath("total", 1)
	client.GetJSON(list + "&as=clerk").AssertNotFound()
	client.GetJSON("/admin/api/schema?as=boss").AssertSee("foreign_key")
	client.GetJSON("/admin/api/schema?as=clerk").AssertDontSee("foreign_key")
}
