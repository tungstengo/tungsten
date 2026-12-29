package admin_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// strictCompany refuses values in its hooks, as a model that knows nothing of
// the panel does.
type strictCompany struct{ Company }

func (strictCompany) TableName() string { return "companies" }

func refuseTaken(name string) error {
	if name != "Taken" {
		return nil
	}
	return &web.InputError{Fields: validation.Errors{
		{Field: "name", Messages: []string{"That name is taken.", "Try another."}},
		{Field: "credit", Messages: []string{"Nor any credit."}},
	}}
}

func (c *strictCompany) Creating(context.Context) error { return refuseTaken(c.Name) }

func (c *strictCompany) Updating(_ context.Context, values db.Values) error {
	name, _ := values["name"].(string)
	return refuseTaken(name)
}

func (c *strictCompany) Deleting(context.Context) error {
	return action.Invalid("name", "A company with a name stays.")
}

// quietCompanies keep the city in a field nobody sees.
type quietCompanies struct{ strictCompanies }

func (quietCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }

func (quietCompanies) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Hidden("city")}
}

func (quietCompanies) Actions() []action.Action {
	return []action.Action{action.Header("move", "Move").Form(field.Text("name"), field.Hidden("city"), field.Repeater("lines").Schema(field.Text("note"), field.Hidden("code"))).
		Handle(func(_ *web.Request, in action.Input) (action.Result, error) {
			return action.Result{}, action.Invalid(in.Values["name"].(string), "We are not there.")
		})}
}

// A Hidden field has no place for a message, so its refusal is told as a
// whole, in the form and in an action alike.
func TestARefusalOfAHiddenFieldIsTold(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{quietCompanies{}} })
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bora", "city": "Closedville"}).
		AssertForbidden().AssertSee("We are not in Closedville.")
	move := func(field string) *webtest.Response {
		return client.PostJSON("/admin/api/r/companies/actions/move", map[string]any{"values": map[string]any{"name": field, "city": "Van"}})
	}
	move("city").AssertForbidden().AssertSee("We are not there.")
	move("lines.0.code").AssertForbidden().AssertSee("We are not there.")
	move("name").AssertUnprocessable().AssertJSONPath("errors.name.0.value", "We are not there.")
	for _, path := range []string{"lines", "lines.0", "lines.0.note"} {
		move(path).AssertUnprocessable().AssertSee(path)
	}
}

type strictCompanies struct{ admin.Base[strictCompany] }

func (strictCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies", Import: true} }

func (strictCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Text("city").Editable()}
}

func (strictCompanies) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Text("city")}
}

func (strictCompanies) Can(_ *web.Request, op admin.Op, c *strictCompany) error {
	if (op == admin.OpCreate || op == admin.OpUpdate) && c != nil {
		switch {
		case strings.HasPrefix(c.City, "Closed"):
			return action.Invalid("city", "We are not in "+c.City+".")
		case c.City == "Elsewhere":
			return action.Invalid("credit", "No credit there.")
		case c.City == "Secret":
			return auth.Deny("Not for you.")
		}
	}
	return nil
}

// A value that only the app can refuse says so under its field, wherever the
// record is saved, and what no field on the screen can show is told whole.
func TestAnAppRefusesAFieldOfARecord(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{strictCompanies{}} })
	signIn(t, client, "admin@example.com")
	company := Company{Name: "Ada", City: "İzmir"}
	if err := model.Create(client.Context(), &company); err != nil {
		t.Fatal(err)
	}
	const list = "/admin/api/r/companies"
	one := recordURL("companies", company.ID)
	saves := map[string]func(body map[string]any) *webtest.Response{
		"create": func(body map[string]any) *webtest.Response { return client.PostJSON(list, body) },
		"edit":   func(body map[string]any) *webtest.Response { return client.PatchJSON(one, body) },
	}
	for name, save := range saves {
		t.Run(name, func(t *testing.T) {
			// From Can, on the field it names.
			save(map[string]any{"name": "Bora", "city": "Closedville"}).AssertUnprocessable().
				AssertJSONPath("errors.city.0.rule", "message").
				AssertJSONPath("errors.city.0.value", "We are not in Closedville.")
			// From a hook: every message of a field that is on the screen.
			save(map[string]any{"name": "Taken", "city": "İzmir"}).AssertUnprocessable().
				AssertJSONPath("errors.name.0.value", "That name is taken.").
				AssertJSONPath("errors.name.1.value", "Try another.").
				AssertJSONMissingPath("errors.credit")
			// A field that is not: the message above the form.
			save(map[string]any{"name": "Bora", "city": "Elsewhere"}).AssertForbidden().AssertSee("No credit there.")
			// And a refusal of the whole stays one.
			save(map[string]any{"name": "Bora", "city": "Secret"}).AssertForbidden().AssertSee("Not for you.")
		})
	}
	client.AssertDatabaseCount("companies", 1)
	client.AssertDatabaseHas("companies", db.Values{"id": company.ID, "name": "Ada", "city": "İzmir"})

	// The list edits one field: it has no place for another's message.
	client.PatchJSON(one, map[string]any{"city": "Closedville"}).AssertUnprocessable().AssertJSONPath("errors.city.0.rule", "message")
	client.PatchJSON(one, map[string]any{"name": "Taken"}).AssertUnprocessable().AssertJSONPath("errors.name.0.rule", "message")
	client.PatchJSON(one, map[string]any{"city": "Elsewhere"}).AssertForbidden().AssertSee("No credit there.")

	// An import names the line, and brings nothing in.
	client.Upload(list+"/import", nil, csvFile("name,city\nBora,İzmir\nCem,Closedville\nTaken,Van\n")).AssertUnprocessable().
		AssertJSONPath("errors.0.line", 3).AssertJSONPath("errors.0.field", "city").
		AssertJSONPath("errors.0.value", "We are not in Closedville.").
		AssertJSONPath("errors.1.line", 4).AssertJSONPath("errors.1.field", "name")
	client.AssertDatabaseCount("companies", 1)

	// A delete has no form at all.
	client.DeleteJSON(one).AssertForbidden().AssertSee("A company with a name stays.")

	client.PatchJSON(one, map[string]any{"name": "Bora", "city": "Van"}).AssertOK()
	client.PostJSON(list, map[string]any{"name": "Cem", "city": "Van"}).AssertCreated()
}
