package admin_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// bossCategories keeps the category called "Under review" to the boss, and
// counts how often its records are asked for.
type bossCategories struct {
	Categories
	asked *int
}

func (c bossCategories) Query(r *web.Request, q *model.Builder[Category]) *model.Builder[Category] {
	if c.asked != nil {
		*c.asked++
	}
	if as("boss")(r) {
		return q
	}
	return q.Where("name", "!=", "Under review")
}

func newNamesApp(t *testing.T, asked *int) *laraveltest.Client {
	t.Helper()
	return newAuditApp(t, auditCompanies{
		meta:  admin.Meta{Import: true},
		table: []column.Column{column.Text("name")},
		form:  []field.Field{field.Text("name"), field.BelongsTo("category_id", "categories")},
	}, bossCategories{asked: asked})
}

// What a form writes in a BelongsTo is logged by the related record's name,
// as an action's is: the history read "Category: 1 → 2".
func TestTheLogNamesAFormsBelongsTo(t *testing.T) {
	client := newNamesApp(t, nil)
	food, review := category(t, client, "Food"), category(t, client, "Under review")
	id := jsonID(t, client.PostJSON("/admin/api/r/companies?as=boss", map[string]any{"name": "Ada", "category_id": food}).AssertCreated())
	url := recordURL("companies", id) + "?as=boss"
	client.PatchJSON(url, map[string]any{"category_id": review}).AssertOK()
	client.PatchJSON(url, map[string]any{"category_id": nil}).AssertOK()
	client.Upload("/admin/api/r/companies/import?as=boss", nil, csvFile("name;category_id\nBora;Under review\nCem;Food\nDilek;\n")).AssertOK()

	number := fmt.Sprintf("#%d", review)
	for query, name := range map[string]string{"?as=boss": "Under review", "": number} {
		log := client.GetJSON("/admin/api/activity" + query).AssertOK()
		log.AssertJSONPath("data.0.changes.name", "Dilek").AssertJSONPath("data.0.changes.category_id", nil).
			AssertJSONPath("data.1.changes.category_id", "Food").
			AssertJSONPath("data.2.changes.category_id", name).
			AssertJSONPath("data.3.changes.category_id.from", name).AssertJSONPath("data.3.changes.category_id.to", nil).
			AssertJSONPath("data.4.changes.category_id.from", "Food").AssertJSONPath("data.4.changes.category_id.to", name).
			AssertJSONPath("data.5.changes.category_id", "Food").
			AssertDontSee("_related")
		if query == "" {
			log.AssertDontSee("Under review")
		}
	}
}

// A related record that its writer may not see has no name to log: its
// number stands there, as a reader who may not see it is shown.
func TestTheLogNumbersARelatedRecordItsWriterDoesNotSee(t *testing.T) {
	client := newNamesApp(t, nil)
	food, review := category(t, client, "Food"), category(t, client, "Under review")
	id := putCompanies(t, client, Company{Name: "Ada", CategoryID: &review})[0]
	client.PatchJSON(recordURL("companies", id), map[string]any{"category_id": food}).AssertOK()
	client.GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("data.0.changes.category_id.from", fmt.Sprintf("#%d", review)).
		AssertJSONPath("data.0.changes.category_id.to", "Food")
}

// An import asks for the names once, not once for each record: five thousand
// of them would be five thousand questions more.
func TestAnImportAsksForTheNamesOnce(t *testing.T) {
	var asked int
	client := newNamesApp(t, &asked)
	food, books := category(t, client, "Food"), category(t, client, "Books")
	rows := func(n int) int {
		asked = 0
		csv := "name;category_id\n" + strings.Repeat(fmt.Sprintf("Ada;%d\nBora;%d\n", food, books), n)
		client.Upload("/admin/api/r/companies/import", nil, csvFile(csv)).AssertOK()
		return asked
	}
	// Each record's category is looked up once, before it is saved.
	if few, many := rows(1), rows(40); many-few != 78 {
		t.Errorf("78 more records asked for the categories %d more times", many-few)
	}
	client.GetJSON("/admin/api/activity").AssertJSONPath("data.0.changes.category_id", "Books").AssertJSONPath("data.1.changes.category_id", "Food")
}

// A write that leaves the relation alone logs nothing of it, and does not ask
// for its names.
func TestTheLogSaysNothingOfARelationLeftAlone(t *testing.T) {
	var asked int
	client := newNamesApp(t, &asked)
	food := category(t, client, "Food")
	id := putCompanies(t, client, Company{Name: "Ada", CategoryID: &food})[0]
	client.PatchJSON(recordURL("companies", id), map[string]any{"name": "Ada & Co"}).AssertOK()
	client.DeleteJSON(recordURL("companies", id)).AssertSuccessful()
	if asked != 0 {
		t.Errorf("the categories were asked for %d times", asked)
	}
	client.GetJSON("/admin/api/activity").AssertOK().
		AssertJSONPath("data.1.changes.name.to", "Ada & Co").AssertJSONMissingPath("data.1.changes.category_id")
	client.AssertDatabaseHas("admin_activity", db.Values{"action": "deleted", "changes": nil})
}

// Nor of one that its writer's form does not have.
func TestTheLogSaysNothingOfARelationNotInTheForm(t *testing.T) {
	client := newAuditApp(t, auditCompanies{
		table: []column.Column{column.Text("name")},
		form:  []field.Field{field.Text("name"), field.BelongsTo("category_id", "categories").VisibleTo(as("boss"))},
	}, Categories{})
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada"}).AssertCreated()
	client.GetJSON("/admin/api/activity?as=boss").AssertOK().
		AssertJSONPath("data.0.changes.name", "Ada").AssertJSONMissingPath("data.0.changes.category_id")
}
