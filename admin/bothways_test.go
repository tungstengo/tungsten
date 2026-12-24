package admin_test

import (
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// A rule on who sees what has two sides, and a test of one of them passes
// when the other is broken: a log that shows a deleted record to nobody
// keeps it from the clerk too. So every address of the panel is asked here
// as two users, the manager and a clerk, with one set of rules: the clerk
// must not find what is the manager's, and the manager must.

// bothCompanies are run by a manager. A clerk works on İzmir's companies
// only: reads, changes and exports them and may call, and sees no email.
type bothCompanies struct{ admin.Base[Company] }

func manages(r *web.Request) bool { u := auth.User[User](r); return u != nil && u.IsAdmin }

func (bothCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", SoftDeletes: true, Import: true}
}

func (bothCompanies) Table() []column.Column {
	return []column.Column{
		column.Text("name").Searchable(), column.Text("city"), column.Tags("tags"),
		column.BelongsTo("category_id", "categories"), column.Text("contact_email").Searchable().VisibleTo(manages),
	}
}

func (bothCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(), field.Text("city").Required(), field.Tags("tags"),
		field.BelongsTo("category_id", "categories"), field.Email("contact_email"),
	}
}

func (bothCompanies) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	if manages(r) {
		return q
	}
	return q.WhereEq("city", "İzmir")
}

func (bothCompanies) Can(r *web.Request, op admin.Op, _ *Company) error {
	switch {
	case manages(r), op == admin.OpView, op == admin.OpUpdate, op == admin.OpExport:
		return nil
	case op == admin.OpAction:
		return auth.Allow(admin.ActionName(r) != "close")
	}
	return auth.Deny("Ask the manager.")
}

func (bothCompanies) Tabs() []admin.Tab {
	return []admin.Tab{admin.NewTab("live", "Live").Where("published", true)}
}

func (bothCompanies) Actions() []action.Action {
	set := func(note string) action.Handler {
		return func(r *web.Request, in action.Input) (action.Result, error) {
			_, err := model.Query[Company]().WhereIn("id", in.IDs).Update(r, db.Values{"notes": note})
			return action.Message("done"), err
		}
	}
	return []action.Action{
		action.Row("call", "Call").Handle(set("called")), action.Bulk("close", "Close").Handle(set("closed")),
		// Kept from the clerk by VisibleTo alone: Can lets both run them.
		action.Bulk("waive", "Waive the fee").AlsoRow().FromRecord().When("notes", "called").VisibleTo(manages).
			Form(field.Text("notes"), field.BelongsTo("agreed_with", "categories")).Handle(set("waived")),
		action.Header("audit", "Start the audit").VisibleTo(manages).Handle(func(r *web.Request, _ action.Input) (action.Result, error) {
			_, err := model.Query[Company]().WhereEq("id", 1).Update(r, db.Values{"notes": "audited"})
			return action.Message("done"), err
		}),
	}
}

// newBothApp has five companies in one category: 1 is the clerk's, 2 the
// manager's, 3 and 4 are in the trash (the clerk's and the manager's), and
// 5, once İzmir's, is gone for good.
func newBothApp(t *testing.T, extra ...func(*admin.Config)) (manager, clerk *laraveltest.Client) {
	t.Helper()
	client := newAuthApp(t, append([]func(*admin.Config){func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{bothCompanies{}, Categories{}}
		c.ActivityLog = true
		c.Settings = []field.Field{field.Text("motto")}
		c.CanSettings = func(r *web.Request) error { return auth.Allow(manages(r)) }
		c.Widgets = []widget.Widget{widget.Count("Companies", "companies"), widget.Count("Books", "companies").VisibleTo(manages)}
		c.Pages = []page.Page{
			page.New("hours", "Hours").Blocks(page.Markdown("Open till six")),
			page.New("books", "Books").Can(func(r *web.Request) error { return auth.Allow(manages(r)) }).Blocks(page.Markdown("Turnover")),
		}
	}}, extra...)...)
	if err := model.Create(client.Context(), &Category{Name: "Bakers"}); err != nil {
		t.Fatal(err)
	}
	bakers := int64(1)
	for _, c := range []Company{
		{Name: "Shop Ours", City: "İzmir", Published: true}, {Name: "Shop Theirs", City: "Ankara", Published: true},
		{Name: "Shop OurBin", City: "İzmir"}, {Name: "Shop TheirBin", City: "Ankara"}, {Name: "Shop Gone", City: "İzmir"},
	} {
		email, tags := strings.ToLower(strings.ReplaceAll(c.Name, " ", "."))+"@example.com", `["`+strings.TrimPrefix(c.Name, "Shop ")+`tag"]`
		c.CategoryID, c.ContactEmail, c.Tags = &bakers, &email, &tags
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	users, err := model.Query[User]().OrderBy("id").Get(client.Context())
	if err != nil || len(users) != 2 {
		t.Fatalf("users = %v, %v", users, err)
	}
	manager, clerk = client.ActingAs(&users[0]), client.ActingAs(&users[1])
	for id := range int64(5) { // an entry in the log about each
		manager.PatchJSON(recordURL("companies", id+1), map[string]any{"tags": nil}).AssertOK()
	}
	manager.PostJSON("/admin/api/r/companies/actions/delete", map[string]any{"ids": []any{3, 4, 5}}).AssertOK()
	manager.PostJSON("/admin/api/r/companies/actions/force_delete", map[string]any{"ids": []any{5}}).AssertOK()
	return manager, clerk
}

// bothSides asks one address as both. `both` is what each must find in the
// answer, `managers` what the manager must find and the clerk must not.
// An address the clerk is refused has refused set and nothing in `both`.
type bothSides struct {
	path           string
	both, managers []string
	refused        int
}

func (s bothSides) check(t *testing.T, manager, clerk *laraveltest.Client) {
	t.Helper()
	ask := func(c *laraveltest.Client) *webtest.Response { return c.GetJSON(s.path) }
	m, k := ask(manager).AssertOK(), ask(clerk)
	want := 200
	if s.refused != 0 {
		want = s.refused
	}
	k.AssertStatus(want)
	for _, word := range append(append([]string{}, s.both...), s.managers...) {
		if !strings.Contains(m.Body, word) {
			t.Errorf("%s: the manager does not find %q, which is theirs to see: %.600s", s.path, word, m.Body)
		}
	}
	for _, word := range s.both {
		if !strings.Contains(k.Body, word) {
			t.Errorf("%s: the clerk does not find %q, which is theirs to see: %.600s", s.path, word, k.Body)
		}
	}
	for _, word := range s.managers {
		if strings.Contains(k.Body, word) {
			t.Errorf("%s: the clerk finds %q, which is the manager's: %.600s", s.path, word, k.Body)
		}
	}
}

// What the log says of a record that is gone is for who reads the whole log;
// of one in the trash, for who may see the record.
func TestTheLogIsForWhoTheAppSays(t *testing.T) {
	const gone = "/admin/api/activity?resource=companies&record=5"
	// An app of its own for each part: on PostgreSQL a second one in the same
	// test would wait for the first one's tables.
	t.Run("the manager's alone", func(t *testing.T) {
		manager, clerk := newBothApp(t, func(c *admin.Config) {
			c.ActivityAccess = func(r *web.Request) admin.ActivityAccess {
				if manages(r) {
					return admin.ActivityAll
				}
				return admin.ActivityNone
			}
		})
		for _, s := range []bothSides{
			{path: "/admin/api/activity", managers: []string{"Shop Ours", "Shop OurBin", "Shop Theirs", "Shop TheirBin", "Shop Gone", "force_delete"}, refused: 403},
			{path: "/admin/api/activity?resource=companies&record=1", managers: []string{"Shop Ours"}, refused: 403},
			{path: gone, managers: []string{"Shop Gone"}, refused: 403},
			{path: "/admin/api/schema", managers: []string{`"activity":true`}},
		} {
			s.check(t, manager, clerk)
		}
	})
	t.Run("without a word, those of a record that is gone are nobody's", func(t *testing.T) {
		manager, clerk := newBothApp(t)
		manager.GetJSON("/admin/api/activity").AssertOK().AssertDontSee("Shop Gone")
		manager.GetJSON(gone).AssertNotFound()
		clerk.GetJSON(gone).AssertNotFound()
	})
	// One that is there and kept from the reader by Query stays so.
	t.Run("the whole log is not everybody's records", func(t *testing.T) {
		_, clerk := newBothApp(t, func(c *admin.Config) {
			c.ActivityAccess = func(*web.Request) admin.ActivityAccess { return admin.ActivityAll }
		})
		clerk.GetJSON("/admin/api/activity").AssertOK().AssertSee("Shop Gone").AssertSee("Shop OurBin").AssertDontSee("Shop Their")
		clerk.GetJSON("/admin/api/activity?resource=companies&record=2").AssertNotFound()
	})
}

// With roles on, the super role reads the whole log without a word in the
// configuration.
func TestTheSuperRoleReadsOfRecordsThatAreGone(t *testing.T) {
	manager, clerk := newBothApp(t, withRoles)
	bothSides{path: "/admin/api/activity", both: []string{"Shop Ours", "Shop OurBin"}, managers: []string{"Shop Theirs", "Shop TheirBin", "Shop Gone"}}.check(t, manager, clerk)
}

// bossCompanies are the manager's alone; the categories list them.
type bossCompanies struct{ bothCompanies }

func (bossCompanies) Can(r *web.Request, _ admin.Op, _ *Company) error {
	return auth.Allow(manages(r))
}

// A record's page may list records of a resource the user may not open: they
// do not learn that there is such a list.
func TestAListTheUserMayNotOpenIsNotNamed(t *testing.T) {
	manager, clerk := newBothApp(t, func(c *admin.Config) {
		c.Resources = []admin.Resource{bossCompanies{}, Categories{}}
	})
	for _, s := range []bothSides{
		{path: "/admin/api/schema", both: []string{`"slug":"categories"`}, managers: []string{"companies", `"foreign_key":"category_id"`}},
		{path: "/admin/api/view/categories/1", both: []string{"Bakers"}},
		{path: "/admin/api/r/companies?parent=categories&parent_id=1&relation=companies", managers: []string{"Shop Ours", "Shop Theirs"}, refused: 404},
	} {
		s.check(t, manager, clerk)
	}
}

// formSecrets has a value only the manager's form shows, the notes, and one
// the clerk may read but not change, the city.
type formSecrets struct{ bothCompanies }

func (formSecrets) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Text("city").Required().VisibleTo(manages), field.Text("notes").VisibleTo(manages)}
}

func (formSecrets) Tabs() []admin.Tab {
	return []admin.Tab{admin.NewTab("noted", "Noted").Where("notes", "late"), admin.NewTab("izmir", "In town").Where("city", "İzmir")}
}

func (formSecrets) Actions() []action.Action {
	return []action.Action{action.Row("call", "Call").FromRecord().Form(field.Text("notes"), field.Text("city")).
		Handle(func(*web.Request, action.Input) (action.Result, error) { return action.Message("done"), nil })}
}

// A tab's name and count, and the value an action's form opens with, tell a
// value that only a hidden field would show; not one the list shows anyway.
func TestAValueOnlyAHiddenFieldShowsIsNotTold(t *testing.T) {
	manager, clerk := newBothApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{formSecrets{}, Categories{}} })
	manager.PatchJSON(recordURL("companies", 1), map[string]any{"notes": "late"}).AssertOK()
	for _, s := range []bothSides{
		{path: "/admin/api/schema", both: []string{`"label":"In town"`}, managers: []string{`"label":"Noted"`}},
		{path: "/admin/api/r/companies/counts", both: []string{`"izmir":1`}, managers: []string{`"noted":1`}},
		{path: "/admin/api/r/companies/actions/call/values/1", both: []string{`"city":"İzmir"`}, managers: []string{`"notes":"late"`}},
	} {
		s.check(t, manager, clerk)
	}
	// Asked for by hand, the tab is ignored, as an unknown one is: Ours is
	// the only company of the clerk's, so the manager's answer is the proof.
	manager.GetJSON("/admin/api/r/companies?tab=noted").AssertOK().AssertSee("Shop Ours").AssertDontSee("Shop Theirs")
}

func TestEveryAddressShowsEachUserTheirs(t *testing.T) {
	manager, clerk := newBothApp(t)
	for _, s := range []bothSides{
		{path: "/admin/api/r/companies", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs", "shop.ours@", `"total":2`}},
		{path: "/admin/api/r/companies?search=Shop", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs"}},
		{path: "/admin/api/r/companies?search=shop.ours", managers: []string{"Shop Ours"}},
		{path: "/admin/api/r/companies?tab=live", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs"}},
		{path: "/admin/api/r/companies/counts", both: []string{`"all":`}, managers: []string{`"all":2`, `"live":2`, `"trash":2`}},
		{path: "/admin/api/r/companies?trashed=1", managers: []string{"Shop OurBin", "Shop TheirBin"}, refused: 403},
		{path: "/admin/api/r/companies/export?trashed=1", managers: []string{"Shop OurBin", "Shop TheirBin"}, refused: 403},
		{path: "/admin/api/r/companies/1", both: []string{"Shop Ours"}, managers: []string{"shop.ours@"}},
		{path: "/admin/api/r/companies/2", managers: []string{"Shop Theirs"}, refused: 404},
		{path: "/admin/api/view/companies/1", both: []string{"Shop Ours"}, managers: []string{"shop.ours@"}},
		{path: "/admin/api/view/companies/2", managers: []string{"Shop Theirs"}, refused: 404},
		{path: "/admin/api/r/companies?parent=categories&parent_id=1&relation=companies", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs"}},
		{path: "/admin/api/r/companies/export", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs", "shop.ours@"}},
		{path: "/admin/api/search?q=Shop", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs"}},
		{path: "/admin/api/r/companies/import/template", managers: []string{"Name"}, refused: 403},
		{path: "/admin/api/dashboard", both: []string{"Shop Ours"}, managers: []string{"Shop Theirs"}},
		{path: "/admin/api/totals", both: []string{`"total":1`}, managers: []string{`"total":2`}},
		{path: "/admin/api/widgets", both: []string{"Companies"}, managers: []string{"Books"}},
		{path: "/admin/api/schema", both: []string{"companies", "Hours", `"name":"call"`}, managers: []string{"contact_email", "Books", `"settings":true`, `"trash":true}`}},
		{path: "/admin/api/pages/hours", both: []string{"Open till six"}},
		{path: "/admin/api/pages/books", managers: []string{"Turnover"}, refused: 403},
		{path: "/admin/api/settings", managers: []string{"motto"}, refused: 403},
		{path: "/admin/api/activity", both: []string{"Shop Ours", "Shop OurBin"}, managers: []string{"Shop Theirs", "Shop TheirBin"}},
		{path: "/admin/api/activity?resource=companies&record=1", both: []string{"Shop Ours"}},
		{path: "/admin/api/activity?resource=companies&record=2", managers: []string{"Shop Theirs"}, refused: 404},
	} {
		s.check(t, manager, clerk)
	}
}

// Every write, first as the clerk, who must leave everything as it was, then
// as the manager, for whom it must work: refused to both is as wrong as
// allowed to both.
func TestEveryWriteIsForWhoMay(t *testing.T) {
	manager, clerk := newBothApp(t)
	ids := func(n ...any) map[string]any { return map[string]any{"ids": n} }
	act := func(c *laraveltest.Client, name string, id int) *webtest.Response {
		return c.PostJSON("/admin/api/r/companies/actions/"+name, ids(id))
	}
	csv := "name;city\nShop New;Ankara\n"
	for _, w := range []struct {
		what    string
		do      func(c *laraveltest.Client) *webtest.Response
		refused int
		after   db.Values // the row that is there once it worked, and only then
	}{
		{"create", func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/admin/api/r/companies", map[string]any{"name": "Shop Made", "city": "İzmir"})
		}, 403, db.Values{"name": "Shop Made"}},
		{"edit another's", func(c *laraveltest.Client) *webtest.Response {
			return c.PatchJSON(recordURL("companies", 2), map[string]any{"name": "Shop Renamed"})
		}, 404, db.Values{"id": 2, "name": "Shop Renamed"}},
		{"edit a hidden field", func(c *laraveltest.Client) *webtest.Response {
			return c.PatchJSON(recordURL("companies", 1), map[string]any{"contact_email": "new@example.com"})
		}, 200, db.Values{"id": 1, "contact_email": "new@example.com"}},
		{"an action", func(c *laraveltest.Client) *webtest.Response { return act(c, "close", 1) }, 403, db.Values{"id": 1, "notes": "closed"}},
		{"an action on another's", func(c *laraveltest.Client) *webtest.Response { return act(c, "call", 2) }, 404, db.Values{"id": 2, "notes": "called"}},
		{"import", func(c *laraveltest.Client) *webtest.Response {
			return c.Upload("/admin/api/r/companies/import", nil, csvFile(csv))
		}, 403, db.Values{"name": "Shop New"}},
		{"restore", func(c *laraveltest.Client) *webtest.Response { return act(c, "restore", 3) }, 403, db.Values{"id": 3, "deleted_at": nil}},
		{"settings", func(c *laraveltest.Client) *webtest.Response {
			return c.PatchJSON("/admin/api/settings", map[string]any{"motto": "Bread"})
		}, 403, nil},
	} {
		w.do(clerk).AssertStatus(w.refused)
		if w.after != nil {
			clerk.AssertDatabaseMissing("companies", w.after)
		}
		w.do(manager).AssertSuccessful()
		if w.after != nil {
			clerk.AssertDatabaseHas("companies", w.after)
		}
	}

	// Deleting: a row that is there until it is allowed.
	clerk.DeleteJSON(recordURL("companies", 1)).AssertForbidden()
	act(clerk, "delete", 1).AssertForbidden()
	clerk.AssertDatabaseHas("companies", db.Values{"id": 1, "deleted_at": nil})
	act(clerk, "force_delete", 4).AssertNotFound() // Ankara's: not there for the clerk
	manager.DeleteJSON(recordURL("companies", 1)).AssertSuccessful()
	clerk.AssertDatabaseMissing("companies", db.Values{"id": 1, "deleted_at": nil})
	act(clerk, "force_delete", 1).AssertForbidden()
	act(manager, "force_delete", 1).AssertOK()
	clerk.AssertDatabaseMissing("companies", db.Values{"id": 1})

	// What the clerk may do, works.
	manager.PostJSON("/admin/api/r/companies", map[string]any{"name": "Shop Last", "city": "İzmir"}).AssertCreated()
	last, err := model.Query[Company]().WhereEq("name", "Shop Last").First(clerk.Context())
	if err != nil {
		t.Fatal(err)
	}
	clerk.PatchJSON(recordURL("companies", last.ID), map[string]any{"name": "Shop Latest"}).AssertOK()
	act(clerk, "call", int(last.ID)).AssertOK()
	clerk.AssertDatabaseHas("companies", db.Values{"id": last.ID, "name": "Shop Latest", "notes": "called"})

}
