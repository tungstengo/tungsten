package admin_test

import (
	"encoding/json"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/widget"
)

// RatedCompanies draws its city with the app's components.
type RatedCompanies struct{ admin.Base[Company] }

func (RatedCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (RatedCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.Text("city").Component("city-chip")}
}
func (RatedCompanies) Form() []field.Field {
	return []field.Field{field.Text("name").Required(), field.Text("city").Required().Max(5).Component("city-picker")}
}

func extensionsApp(t *testing.T) *laraveltest.Client {
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{RatedCompanies{}}
			c.Scripts = []string{"/admin/extensions.js", "https://cdn.example.com/map.js"}
			c.Widgets = []widget.Widget{
				widget.Custom("Map", "city-map", func(*web.Request) (any, error) {
					return map[string]int{"Ankara": 3}, nil
				}).Half(),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
}

func TestShellLoadsTheAppsScriptsAfterThePanel(t *testing.T) {
	client := extensionsApp(t)
	client.Get("/admin").AssertOK().
		AssertSeeInOrder("app.js", `src="/admin/extensions.js"`, `src="https://cdn.example.com/map.js"`)
}

func TestComponentsReachTheSchema(t *testing.T) {
	client := extensionsApp(t)
	client.GetJSON("/admin/api/schema").
		AssertJSONPath("resources.0.table.1.component", "city-chip").
		AssertJSONPath("resources.0.form.1.component", "city-picker")

	resp := client.GetJSON("/admin/api/widgets").AssertOK()
	var body struct {
		Widgets []struct {
			Type      string         `json:"type"`
			Component string         `json:"component"`
			Half      bool           `json:"half"`
			Data      map[string]any `json:"data"`
		} `json:"widgets"`
	}
	if err := json.Unmarshal([]byte(resp.Body), &body); err != nil {
		t.Fatal(err)
	}
	w := body.Widgets[0]
	if w.Type != "custom" || w.Component != "city-map" || !w.Half || w.Data["Ankara"] != 3.0 {
		t.Errorf("custom widget = %+v", w)
	}
}

// A field drawn by the app's component keeps its type's rules on the server.
func TestComponentFieldKeepsItsRules(t *testing.T) {
	client := extensionsApp(t)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Acme", "city": "Istanbul"}).
		AssertUnprocessable().AssertJSONPath("errors.city.0.rule", "max_length")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Acme", "city": "Rize"}).AssertCreated()
}
