package admin_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// Publishers offers "Publish" on drafts and "Take down" on published
// companies. Its table does not show whether a company is published.
type Publishers struct{ Companies }

func (Publishers) Table() []column.Column { return []column.Column{column.Text("name")} }

func (Publishers) Actions() []action.Action {
	set := func(on bool) action.Handler {
		return func(r *web.Request, in action.Input) (action.Result, error) {
			_, err := model.Query[Company]().WhereIn("id", in.IDs).Update(r, db.Values{"published": on})
			return action.Message("done"), err
		}
	}
	return []action.Action{
		action.Row("publish", "Publish").When("published", false).Handle(set(true)),
		action.Bulk("take_down", "Take down").AlsoRow().When("published", true).Handle(set(false)),
		action.Row("rename", "Rename").When("published", false).FromRecord().Form(field.Text("name")).Handle(set(false)),
	}
}

// An action shown When a record's column holds a value is left out of the
// rows and pages it does not hold for, without their sending the column,
// and refused there whatever the browser sends.
func TestAnActionShownByTheRecord(t *testing.T) {
	client := askApp(t, Publishers{}, Categories{})
	ids := map[string]int64{}
	for _, c := range []Company{{Name: "Draft", City: "Bursa"}, {Name: "Live", City: "Bursa", Published: true}} {
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
		ids[c.Name] = c.ID
	}
	list := client.GetJSON("/admin/api/r/companies?sort=name").AssertOK()
	list.AssertJSONPath("data.0.name", "Draft").
		AssertJSONPath("data.0._unavailable", []any{"take_down"}).
		AssertJSONPath("data.1.name", "Live").
		AssertJSONPath("data.1._unavailable", []any{"publish", "rename"})
	if strings.Contains(list.Body, `"published"`) {
		t.Errorf("the list sends the column its actions read: %s", list.Body)
	}
	client.GetJSON(fmt.Sprintf("/admin/api/view/companies/%d", ids["Live"])).AssertOK().
		AssertJSONPath("data._unavailable", []any{"publish", "rename"}).
		AssertJSONMissingPath("data.published")

	run := func(name string, who ...string) int {
		body := map[string]any{"ids": []any{}}
		for _, w := range who {
			body["ids"] = append(body["ids"].([]any), ids[w])
		}
		return client.PostJSON("/admin/api/r/companies/actions/"+name, body).Status
	}
	if s := run("publish", "Live"); s != 403 {
		t.Errorf("publishing a published company answers %d", s)
	}
	if s := run("take_down", "Draft", "Live"); s != 403 {
		t.Errorf("taking down a draft with a live one answers %d", s)
	}
	// A mixed selection is told which records to leave out.
	client.PostJSON("/admin/api/r/companies/actions/take_down", map[string]any{"ids": []any{ids["Draft"], ids["Live"]}}).AssertForbidden().
		AssertJSONPath("message", `"Take down" does not apply to 1 of the 2 selected records now: "Draft". Leave them out and run it again.`)
	client.PostJSON("/admin/api/r/companies/actions/publish", map[string]any{"ids": []any{ids["Live"]}}).AssertForbidden().
		AssertJSONPath("message", `"Publish" does not apply to "Live" now.`)
	client.AssertDatabaseHas("companies", db.Values{"id": ids["Live"], "published": true})
	client.GetJSON(fmt.Sprintf("/admin/api/r/companies/actions/rename/values/%d", ids["Live"])).AssertForbidden()
	client.GetJSON(fmt.Sprintf("/admin/api/r/companies/actions/rename/values/%d", ids["Draft"])).AssertOK()

	if s := run("publish", "Draft"); s != 200 {
		t.Errorf("publishing a draft answers %d", s)
	}
	client.AssertDatabaseHas("companies", db.Values{"id": ids["Draft"], "published": true})
	client.GetJSON("/admin/api/r/companies?sort=name").AssertOK().AssertJSONPath("data.0._unavailable", []any{"publish", "rename"})
	if s := run("take_down", "Draft", "Live"); s != 200 {
		t.Errorf("taking both down answers %d", s)
	}
}

// Founders act on what a column holds at all: a day, a text, a number.
type Founders struct{ Companies }

func (Founders) Actions() []action.Action {
	done := func(*web.Request, action.Input) (action.Result, error) { return action.Message("done"), nil }
	return []action.Action{
		action.Row("found", "Found").When("founded_on", "").Handle(done),
		action.Row("celebrate", "Celebrate").WhenNot("founded_on", "").Handle(done),
		action.Row("read", "Read").WhenNot("notes", "").Handle(done),
		action.Row("sort_out", "Sort out").WhenNot("category_id", "").Handle(done),
		action.Row("visit", "Visit").WhenNot("city", "Bursa", "Van").WhenNot("notes", "").Handle(done),
	}
}

func TestAnActionShownByWhatAColumnDoesNotHold(t *testing.T) {
	client := askApp(t, Founders{}, Categories{})
	if err := model.Create(client.Context(), &Category{Name: "Bakers"}); err != nil {
		t.Fatal(err)
	}
	day, note, none, bakers := time.Date(1999, 5, 1, 0, 0, 0, 0, time.UTC), "Call first", "", int64(1)
	for _, c := range []struct {
		Company
		off []any
	}{
		{Company{Name: "A", City: "Bursa"}, []any{"celebrate", "read", "sort_out", "visit"}},
		{Company{Name: "B", City: "Bursa", FoundedOn: &day, Notes: &note, CategoryID: &bakers}, []any{"found", "visit"}},
		{Company{Name: "C", City: "İzmir", FoundedOn: &day, Notes: &none}, []any{"found", "read", "sort_out", "visit"}},
		{Company{Name: "D", City: "İzmir", Notes: &note}, []any{"celebrate", "sort_out"}},
	} {
		if err := model.Create(client.Context(), &c.Company); err != nil {
			t.Fatal(err)
		}
		client.GetJSON(recordURL("companies", c.ID)).AssertOK()
		client.GetJSON(fmt.Sprintf("/admin/api/view/companies/%d", c.ID)).AssertOK().AssertJSONPath("data._unavailable", c.off)
		// The server goes by the same rules.
		for _, name := range []string{"found", "celebrate", "read", "sort_out", "visit"} {
			want := 200
			if slices.Contains(c.off, any(name)) {
				want = 403
			}
			if got := client.PostJSON("/admin/api/r/companies/actions/"+name, map[string]any{"ids": []any{c.ID}}).Status; got != want {
				t.Errorf("%s on %s answers %d, want %d", name, c.Name, got, want)
			}
		}
	}
}
