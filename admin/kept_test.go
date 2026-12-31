package admin_test

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// What a form or a filter is given is turned into what the column keeps
// before it is saved or looked for.

// Town has a text for an id. A company's City names one.
type Town struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func createTowns(ctx context.Context) error {
	return schema.Create(ctx, "towns", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.String("name")
	})
}

type Towns struct{ admin.Base[Town] }

func (Towns) Meta() admin.Meta       { return admin.Meta{Slug: "towns", DefaultSort: "name"} }
func (Towns) Table() []column.Column { return []column.Column{column.Text("name")} }

var liveOrDraft = []field.Option{{Value: true, Label: "Live"}, {Value: false, Label: "Draft"}}

type keptCompanies struct{ auditCompanies }

func (keptCompanies) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("published").Options(liveOrDraft), filter.BelongsTo("city", "towns")}
}

// A Radio, a Select and a Select filter over a yes-or-no column take true and
// false for options: the save was a server error, and the filter found
// nothing.
func TestAChoiceOfTrueAndFalse(t *testing.T) {
	for name, choice := range map[string]field.Field{
		"radio":  field.Radio("published").Options(liveOrDraft).Required(),
		"select": field.Select("published").Options(liveOrDraft),
	} {
		t.Run(name, func(t *testing.T) {
			client := newAuditApp(t, keptCompanies{auditCompanies{
				table: []column.Column{column.Text("name")}, form: []field.Field{field.Text("name"), choice},
			}}, Towns{})
			const list = "/admin/api/r/companies"
			for sent, want := range map[any]bool{"true": true, true: true, "false": false} {
				id := jsonID(t, client.PostJSON(list, map[string]any{"name": fmt.Sprintf("%v %T", sent, sent), "published": sent}).AssertCreated())
				client.AssertDatabaseHas("companies", db.Values{"id": id, "published": want})
			}
			client.PostJSON(list, map[string]any{"name": "X", "published": "maybe"}).AssertUnprocessable().AssertJSONPath("errors.published.0.rule", "in")
			client.GetJSON(list+"?filter[published]=true").AssertOK().AssertJSONPath("total", 2)
			client.GetJSON(list+"?filter[published]=false").AssertOK().AssertJSONPath("total", 1).AssertSee("false string")
		})
	}
}

// A filter by a related record finds it by an id that is a text too.
func TestABelongsToFilterTakesTextIDs(t *testing.T) {
	client := newAuditApp(t, keptCompanies{auditCompanies{
		table: []column.Column{column.Text("name")}, form: []field.Field{field.Text("name"), field.BelongsTo("city", "towns")},
	}}, Towns{})
	for _, id := range []string{"A-7", "34"} {
		if err := model.Create(client.Context(), &Town{ID: id, Name: "Town " + id}); err != nil {
			t.Fatal(err)
		}
		client.PostJSON("/admin/api/r/companies", map[string]any{"name": "In " + id, "city": id}).AssertCreated()
	}
	for id, total := range map[string]int{"A-7": 1, "34": 1, "B-1": 0} {
		client.GetJSON("/admin/api/r/companies?filter[city]="+url.QueryEscape(id)).AssertOK().AssertJSONPath("total", total)
	}
}

type fixedTrips struct{ Trips }

func (fixedTrips) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Date("left_on").Unique("trips", "left_on"), field.Number("fare")}
}

// A day is taken once: SQLite keeps a date.Date without a time, and was asked
// for one with midnight.
func TestADayIsUnique(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{fixedTrips{}} })
	signIn(t, client, "admin@example.com")
	const trips = "/admin/api/r/trips"
	id := jsonID(t, client.PostJSON(trips, map[string]any{"name": "A", "left_on": "2027-01-04", "fare": 1}).AssertCreated())
	client.PostJSON(trips, map[string]any{"name": "B", "left_on": "2027-01-04", "fare": 1}).
		AssertUnprocessable().AssertJSONPath("errors.left_on.0.rule", "unique")
	client.PostJSON(trips, map[string]any{"name": "B", "left_on": "2027-01-05", "fare": 1}).AssertCreated()
	client.PatchJSON(recordURL("trips", id), map[string]any{"name": "A2", "left_on": "2027-01-04"}).AssertOK()
}

// A whole number is saved as typed or refused: past what a browser holds, its
// last digits were changed without a word.
func TestAWholeNumberKeepsItsDigits(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{fixedTrips{}} })
	signIn(t, client, "admin@example.com")
	const trips, most = "/admin/api/r/trips", "9007199254740991"
	id := jsonID(t, client.PostJSON(trips, map[string]any{"name": "A", "left_on": "2027-01-04", "fare": most}).AssertCreated())
	client.AssertDatabaseHas("trips", db.Values{"id": id, "fare": int64(9007199254740991)})
	for sent, rule := range map[string]string{"1234567890123456789": "max", "9007199254740993": "max", "-1234567890123456789": "min"} {
		client.PostJSON(trips, map[string]any{"name": "B", "left_on": "2027-01-05", "fare": sent}).
			AssertUnprocessable().AssertJSONCount("errors.fare", 1).AssertJSONPath("errors.fare.0.rule", rule).AssertSee(most)
	}
}

// A record that holds a longer one already is still saved from its form,
// which sends every value and says which were changed: the number was refused
// with the name, and nothing on the record could be saved any more.
func TestALongNumberStaysWhenAnotherFieldIsSaved(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{fixedTrips{}} })
	signIn(t, client, "admin@example.com")
	id := jsonID(t, client.PostJSON("/admin/api/r/trips", map[string]any{"name": "A", "left_on": "2027-01-04", "fare": 1}).AssertCreated())
	// The last two are the ends of the column: a browser rounds them past it.
	for long, rule := range map[int64]string{1234567890123456789: "max", math.MaxInt64: "max", math.MinInt64: "min"} {
		if _, err := db.Table("trips").WhereEq("id", id).Update(client.Context(), db.Values{"name": "A", "fare": long}); err != nil {
			t.Fatal(err)
		}
		sent := func(changed ...any) map[string]any {
			// The last digits as a browser reads them.
			return map[string]any{"name": "B", "left_on": "2027-01-04", "fare": float64(long), "_changed": changed}
		}
		client.PatchJSON(recordURL("trips", id), sent("name")).AssertOK()
		client.AssertDatabaseHas("trips", db.Values{"id": id, "name": "B", "fare": long})
		client.PatchJSON(recordURL("trips", id), sent("name", "fare")).
			AssertUnprocessable().AssertJSONCount("errors.fare", 1).AssertJSONPath("errors.fare.0.rule", rule)
		client.AssertDatabaseHas("trips", db.Values{"id": id, "fare": long})
	}
}

type countedBills struct{ Bills }

func (countedBills) Filters() []filter.Filter {
	return []filter.Filter{filter.NumberRange("boxes"), filter.NumberRange("amount")}
}

// A number range takes any number: half a box in a column of whole ones, or
// more than the column holds, was a server error on PostgreSQL.
func TestARangeTakesAnyNumber(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{countedBills{}} })
	signIn(t, client, "admin@example.com")
	for _, boxes := range []int{-3, 2, 3} {
		client.PostJSON("/admin/api/r/bills", map[string]any{"name": "A", "amount": boxes + 10, "boxes": boxes}).AssertCreated()
	}
	for _, c := range []struct {
		number   string
		min, max int
	}{
		{"2.5", 1, 2}, {"2", 2, 2}, {"-2.5", 2, 1}, {"3000000000", 0, 3}, {"-3000000000", 3, 0}, {"9223372036854775808", 0, 3}, {"1e308", 0, 3}, {"-1e308", 3, 0},
		// No numbers, so no limits.
		{"NaN", 3, 3}, {"Inf", 3, 3}, {"-Inf", 3, 3}, {"two", 3, 3}, {"", 3, 3},
	} {
		for end, want := range map[string]int{"min": c.min, "max": c.max} {
			res := client.GetJSON("/admin/api/r/bills?filter[boxes][" + end + "]=" + url.QueryEscape(c.number)).AssertOK()
			t.Log(end, c.number)
			res.AssertJSONPath("total", want)
		}
	}
	client.GetJSON("/admin/api/r/bills?filter[amount][min]=12.5").AssertOK().AssertJSONPath("total", 1)
	client.GetJSON("/admin/api/r/bills?filter[amount][min]=1e308").AssertOK().AssertJSONPath("total", 0)
}

// keptGroups may be put in the trash, and are hidden from who sends
// X-No-Groups.
type keptGroups struct{ admin.Base[Company] }

func (keptGroups) Meta() admin.Meta       { return admin.Meta{Slug: "groups", SoftDeletes: true} }
func (keptGroups) Table() []column.Column { return []column.Column{column.Text("name")} }
func (keptGroups) Can(r *web.Request, _ admin.Op, _ *Company) error {
	return auth.Allow(r.Header.Get("X-No-Groups") == "")
}

type keptMembers struct{ admin.Base[Company] }

func (keptMembers) Meta() admin.Meta { return admin.Meta{Slug: "members"} }
func (keptMembers) Table() []column.Column {
	return []column.Column{column.Text("name"), column.BelongsTo("category_id", "groups")}
}
func (keptMembers) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(), field.BelongsTo("category_id", "groups"), field.Select("city").Options([]string{"Ankara"}),
		field.CheckboxList("tags").Options([]string{"new"}),
		field.Repeater("notes").Schema(field.Select("kind").Options([]string{"new"}), field.Text("text").Max(3)),
	}
}

// What a record holds already stays when another field is saved, though nobody
// could choose it now: a group in the trash or hidden from this user, an
// option no longer offered. The form sends it along, and the record could not
// be saved any more.
func TestAChoiceNoLongerOfferedStaysWhenAnotherFieldIsSaved(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{keptMembers{}, keptGroups{}} })
	signIn(t, client, "admin@example.com")
	group := Company{Name: "Group", City: "x"}
	if err := model.Create(client.Context(), &group); err != nil {
		t.Fatal(err)
	}
	member := Company{Name: "Ada", City: "Ankara", CategoryID: &group.ID}
	if err := model.Create(client.Context(), &member); err != nil {
		t.Fatal(err)
	}
	url := recordURL("members", member.ID)
	set := func(id int64, values db.Values) {
		t.Helper()
		if _, err := db.Table("companies").WhereEq("id", id).Update(client.Context(), values); err != nil {
			t.Fatal(err)
		}
	}
	// save sends the whole form, and the fields it says are changed.
	save := func(c *laraveltest.Client, name string, changed ...any) *webtest.Response {
		t.Helper()
		return c.PatchJSON(url, map[string]any{
			"name": name, "category_id": group.ID, "city": "Old", "tags": []any{"old"},
			"notes": []any{map[string]any{"kind": "old", "text": "x"}}, "_changed": changed,
		})
	}
	kept := db.Values{"id": member.ID, "category_id": group.ID, "city": "Old", "tags": `["old"]`, "notes": `[{"kind":"old","text":"x"}]`}
	set(member.ID, db.Values{"city": "Old", "tags": `["old"]`, "notes": `[{"kind":"old","text":"x"}]`})

	save(client.WithHeader("X-No-Groups", "1"), "Bora", "name").AssertOK()
	client.AssertDatabaseHas("companies", kept)
	client.WithHeader("X-No-Groups", "")
	set(group.ID, db.Values{"deleted_at": date.Now(client.Context())})
	save(client, "Cem", "name").AssertOK()
	client.AssertDatabaseHas("companies", kept)
	client.AssertDatabaseHas("companies", db.Values{"id": member.ID, "name": "Cem"})

	// Chosen now, each is refused, and so is it for a client that does not say
	// what it changed. A change of its own stays refused beside them.
	for field, rule := range map[string]string{"category_id": "exists", "city": "in", "tags": "in", "notes.0.kind": "in"} {
		name, _, _ := strings.Cut(field, ".")
		res := save(client, "Dora", "name", name).AssertUnprocessable()
		if !strings.Contains(res.Body, `"`+field+`":[{"rule":"`+rule+`"`) {
			t.Errorf("%s changed: %s", field, res.Body)
		}
	}
	client.PatchJSON(url, map[string]any{"name": "Dora", "city": "Old"}).AssertUnprocessable().AssertJSONPath("errors.city.0.rule", "in")
	save(client, "", "name").AssertUnprocessable().AssertJSONCount("errors", 1).AssertJSONPath("errors.name.0.rule", "required")
}

// ratedTrips ask in an action's form for values of their own that are named
// like the model's columns: fare is a whole number there, left_on a day.
type ratedTrips struct{ fixedTrips }

func (ratedTrips) Actions() []action.Action {
	return []action.Action{action.Bulk("rate", "Rate").
		Form(field.Number("fare"), field.Date("left_on").Unique("trips", "left_on")).
		Handle(func(_ *web.Request, in action.Input) (action.Result, error) {
			return action.Message("rated %v", in.Values["fare"]), nil
		})}
}

// Such a value is not written to the column, so it need not fit it: 12.5 was
// refused as no whole number. What the field itself asks for still holds.
func TestAnActionsNumberIsNotItsColumns(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{ratedTrips{}} })
	signIn(t, client, "admin@example.com")
	const trips = "/admin/api/r/trips"
	id := jsonID(t, client.PostJSON(trips, map[string]any{"name": "A", "left_on": "2027-01-04", "fare": 1}).AssertCreated())
	rate := func(fare any, day string) *webtest.Response {
		return client.PostJSON(trips+"/actions/rate", map[string]any{"ids": []any{id}, "values": map[string]any{"fare": fare, "left_on": day}})
	}
	rate(12.5, "2027-01-05").AssertOK().AssertJSONPath("message", "rated 12.5")
	rate(1e16, "2027-01-05").AssertOK()
	rate(1, "2027-01-04").AssertUnprocessable().AssertJSONPath("errors.left_on.0.rule", "unique")
	// The record's own form fills the column.
	client.PatchJSON(recordURL("trips", id), map[string]any{"fare": 12.5}).AssertUnprocessable().AssertJSONPath("errors.fare.0.rule", "integer")
}

type packedBills struct{ Bills }

func (packedBills) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Repeater("parts").Schema(field.Number("pieces"))}
}

// Nor is a Repeater's item the column that its field is named like.
func TestARepeatersNumberIsNotAColumn(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{packedBills{}} })
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/r/bills", map[string]any{"name": "A", "parts": []any{map[string]any{"pieces": 12.5}}}).AssertCreated()
	client.AssertDatabaseHas("bills", db.Values{"name": "A", "parts": `[{"pieces":12.5}]`})
}
