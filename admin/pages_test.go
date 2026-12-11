package admin_test

import (
	"encoding/json"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

func reportsPage(allowed *bool, got *map[string]any) page.Page {
	return page.New("reports", "Reports").Icon("chart").Group("Insights").Blocks(
		page.Markdown("Figures for **this month**."),
		page.Widgets(widget.NewStat("Open", func(*web.Request) (widget.Stat, error) { return widget.Stat{Value: 7}, nil })),
		page.Table("Cities", func(*web.Request) ([]map[string]any, error) {
			return []map[string]any{{"city": "Ankara", "count": 3, "secret": "x"}}, nil
		}).With(
			column.Text("city"),
			column.Number("count"),
			column.Text("hidden").VisibleTo(func(*web.Request) bool { return false }),
		).Half(),
		page.Table("Broken", func(*web.Request) ([]map[string]any, error) { return nil, errors.New("boom") }).
			With(column.Text("x")),
		page.Form("recount", "Recount", func(_ *web.Request, in action.Input) (action.Result, error) {
			*got = in.Values
			return action.Message("Recounted %v", in.Values["city"]), nil
		}).With(
			field.Text("city").Required(),
			field.Number("limit").Default(10),
		).Submit("Run"),
	).Can(func(*web.Request) error {
		if !*allowed {
			return auth.Deny("no reports")
		}
		return nil
	})
}

func TestCustomPage(t *testing.T) {
	allowed := true
	var got map[string]any
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}}
			c.Pages = []page.Page{reportsPage(&allowed, &got)}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	client.GetJSON("/admin/api/schema").
		AssertJSONPath("pages.0.slug", "reports").
		AssertJSONPath("pages.0.group", "Insights")

	resp := client.GetJSON("/admin/api/pages/reports").AssertOK()
	var body struct {
		Blocks []struct {
			Type    string           `json:"type"`
			Text    string           `json:"text"`
			Half    bool             `json:"half"`
			Failed  bool             `json:"failed"`
			Widgets []map[string]any `json:"widgets"`
			Columns []map[string]any `json:"columns"`
			Rows    []map[string]any `json:"rows"`
			Values  map[string]any   `json:"values"`
			Submit  string           `json:"submit"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(resp.Body), &body); err != nil {
		t.Fatal(err)
	}
	b := body.Blocks
	if len(b) != 5 {
		t.Fatalf("got %d blocks, want 5", len(b))
	}
	if b[0].Text != "Figures for **this month**." {
		t.Errorf("markdown text = %q", b[0].Text)
	}
	if v := b[1].Widgets[0]["data"].(map[string]any)["value"]; v != 7.0 {
		t.Errorf("widget value = %v", v)
	}
	// The hidden column, and every value no column shows, stay on the server.
	if len(b[2].Columns) != 2 || !b[2].Half {
		t.Errorf("table columns = %v, half = %v", b[2].Columns, b[2].Half)
	}
	if row := b[2].Rows[0]; row["city"] != "Ankara" || row["count"] != 3.0 || len(row) != 2 {
		t.Errorf("table row = %v", row)
	}
	// A failing block is marked; the page still loads.
	if !b[3].Failed || b[3].Rows != nil {
		t.Errorf("broken block = %+v", b[3])
	}
	if b[4].Values["limit"] != 10.0 || b[4].Submit != "Run" {
		t.Errorf("form = %+v", b[4])
	}

	// The form's rules run before its function; defaults fill what is left out.
	client.PostJSON("/admin/api/pages/reports/forms/recount", map[string]any{}).
		AssertUnprocessable().AssertJSONPath("errors.city.0.rule", "required")
	if got != nil {
		t.Fatal("the function ran on invalid input")
	}
	client.PostJSON("/admin/api/pages/reports/forms/recount", map[string]any{"city": "İzmir"}).
		AssertOK().AssertJSONPath("message", "Recounted İzmir")
	if got["city"] != "İzmir" || got["limit"] == nil {
		t.Errorf("values = %v", got)
	}

	client.GetJSON("/admin/api/pages/nope").AssertNotFound()
	client.PostJSON("/admin/api/pages/reports/forms/nope", map[string]any{}).AssertNotFound()

	// Can hides the page from the menu and closes it and its forms.
	allowed = false
	client.GetJSON("/admin/api/schema").AssertJSONPath("pages", []any{})
	client.GetJSON("/admin/api/pages/reports").AssertForbidden()
	client.PostJSON("/admin/api/pages/reports/forms/recount", map[string]any{"city": "Bursa"}).AssertForbidden()
}

func TestCustomPageNeedsPanelAccess(t *testing.T) {
	allowed := true
	var got map[string]any
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(*web.Request) error { return auth.Deny("no") }
			c.Pages = []page.Page{reportsPage(&allowed, &got)}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}))
	client.GetJSON("/admin/api/pages/reports").AssertUnauthorized()
	client.PostJSON("/admin/api/pages/reports/forms/recount", map[string]any{"city": "Bursa"}).AssertUnauthorized()
	if got != nil {
		t.Fatal("the form ran without panel access")
	}
}
