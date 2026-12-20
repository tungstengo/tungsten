package admin_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// Tests of what another user does between two queries of one request. Query
// is called before each of them, which is where these resources act.

type betweenCompanies struct {
	admin.Base[Company]
	before func(r *web.Request)
}

func (betweenCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }
func (betweenCompanies) Table() []column.Column {
	return []column.Column{column.Text("name"), column.BelongsTo("category_id", "categories")}
}
func (betweenCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Text("city")}
}
func (c betweenCompanies) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	if c.before != nil {
		c.before(r)
	}
	if city := r.Header.Get("X-City"); city != "" {
		q = q.WhereEq("city", city)
	}
	return q
}

type betweenCategories struct {
	admin.Base[Category]
	before func(r *web.Request)
}

func (betweenCategories) Meta() admin.Meta       { return admin.Meta{Slug: "categories"} }
func (betweenCategories) Table() []column.Column { return []column.Column{column.Text("name")} }
func (c betweenCategories) Query(r *web.Request, q *model.Builder[Category]) *model.Builder[Category] {
	if c.before != nil {
		c.before(r)
	}
	return q
}

func newBetweenApp(t *testing.T, companies, categories func(r *web.Request)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{betweenCompanies{before: companies}, betweenCategories{before: categories}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
}

// Someone saves the record while the form is being read, after any of its
// queries. Saved as it came, the form must never undo that without a
// conflict: either it shows the new name, or its version is the old one.
func TestAFormNeverPairsOldValuesWithANewVersion(t *testing.T) {
	for at := 1; at <= 4; at++ {
		calls, reading := 0, false
		record := Company{Name: "First", City: "Rize"}
		client := newBetweenApp(t, func(r *web.Request) {
			if !reading {
				return
			}
			if calls++; calls == at {
				if _, err := db.Table("companies").WhereEq("id", record.ID).Update(r, db.Values{"name": "Theirs", "updated_at": time.Now().Add(time.Hour)}); err != nil {
					t.Error(err)
				}
			}
		}, nil)
		if err := model.Create(client.Context(), &record); err != nil {
			t.Fatal(err)
		}

		reading = true
		res := client.GetJSON(recordURL("companies", record.ID)).AssertOK()
		reading = false
		var form struct {
			Data    map[string]any `json:"data"`
			Version string         `json:"version"`
		}
		if err := json.Unmarshal([]byte(res.Body), &form); err != nil || form.Version == "" {
			t.Fatalf("form: %v\n%s", err, res.Body)
		}
		if _, sent := form.Data["updated_at"]; sent {
			t.Error("the form is given updated_at, which is not one of its fields")
		}
		if calls < at {
			// The form is read with fewer queries than this: nothing came between.
			continue
		}
		saved := client.PatchJSON(recordURL("companies", record.ID), map[string]any{"name": form.Data["name"], "city": "Edited", "_version": form.Version})
		if name, got := form.Data["name"], saved.Status; name == "First" && got != http.StatusConflict {
			t.Errorf("a save before query %d: the form shows %q and saving it answers %d, want 409", at, name, got)
		}
	}
}

// A row that leaves the user's scope while the export runs is left out,
// rather than written with what it holds now.
func TestAnExportLeavesOutRowsThatLeftTheScope(t *testing.T) {
	moved := false
	client := newBetweenApp(t, nil, func(r *web.Request) {
		// The categories' labels are read after the first chunk of rows.
		if moved {
			return
		}
		moved = true
		if _, err := db.Table("companies").WhereEq("name", "N1005").Update(r, db.Values{"name": "Secret of Ankara", "city": "Ankara"}); err != nil {
			t.Error(err)
		}
	})
	category := Category{Name: "Café"}
	if err := model.Create(client.Context(), &category); err != nil {
		t.Fatal(err)
	}
	for i := range 1010 {
		if err := model.Create(client.Context(), &Company{Name: fmt.Sprintf("N%04d", i+1), City: "Rize", CategoryID: &category.ID}); err != nil {
			t.Fatal(err)
		}
	}
	csv := client.WithHeader("X-City", "Rize").Get("/admin/api/r/companies/export?sort=id").AssertOK().Body
	if !moved {
		t.Fatal("the row was never moved: the export no longer reads labels between its chunks")
	}
	if strings.Contains(csv, "Secret of Ankara") {
		t.Error("the export holds a row of another city")
	}
	if !strings.Contains(csv, "N1001") || !strings.Contains(csv, "N1010") {
		t.Error("the export lacks rows of the second chunk that stayed in scope")
	}
}

// A customer the panel refuses is signed out of this browser even when the
// users table cannot be written at that moment.
func TestARefusedSignInNeverStays(t *testing.T) {
	if !strings.HasPrefix(testDatabaseURL(), "sqlite") {
		t.Skip("a failed write ends the test's own transaction on the other databases")
	}
	failing := false
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error {
			u := auth.User[User](r)
			if failing && u != nil {
				// Renaming the column makes the next write to it fail.
				if _, err := db.Exec(r, "ALTER TABLE users RENAME COLUMN remember_token TO remember_token_away"); err != nil {
					t.Error(err)
				}
				failing = false
			}
			return auth.Allow(u != nil && u.IsAdmin)
		}
	})
	failing = true
	client.PostJSON("/admin/api/login", map[string]any{"email": "user@example.com", "password": "password"}).AssertForbidden()
	if _, err := db.Exec(client.Context(), "ALTER TABLE users RENAME COLUMN remember_token_away TO remember_token"); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/schema").AssertUnauthorized()
}

func TestASaveThatIsTooLargeSaysSo(t *testing.T) {
	client := newBetweenApp(t, nil, nil)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": strings.Repeat("a", 1<<20)}).
		AssertStatus(http.StatusRequestEntityTooLarge)
	client.PostJSON("/admin/api/r/companies", []any{1}).AssertStatus(http.StatusBadRequest)
	client.AssertDatabaseCount("companies", 0)
}

// A save takes exactly one JSON object: no empty body, null, other value,
// second object or text after it.
func TestASaveIsOneJSONObject(t *testing.T) {
	client := newBetweenApp(t, nil, nil)
	for _, body := range []string{"", "  ", "null", "[]", `"name"`, `{"name":"A"}{"name":"B"}`, `{"name":"A"} trailing`, `{"name":"A"`} {
		client.PostBody("/admin/api/r/companies", "application/json", []byte(body)).AssertStatus(http.StatusBadRequest)
	}
	client.AssertDatabaseCount("companies", 0)
	client.PostBody("/admin/api/r/companies", "application/json", []byte(" {\"name\":\"A\",\"city\":\"Bursa\"}\n")).AssertStatus(http.StatusCreated)
}

type moneyCompanies struct{ admin.Base[Product] }

func (moneyCompanies) Meta() admin.Meta { return admin.Meta{Slug: "products"} }
func (moneyCompanies) Table() []column.Column {
	return []column.Column{column.Money("price").Label("Yen").Currency("JPY"), column.Money("price").Label("Euro").Currency("EUR"), column.Money("price").Label("Dinar").Currency("KWD")}
}

// An amount is shown in Excel with the decimals its currency has.
func TestExcelShowsAnAmountWithItsCurrencysDecimals(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) { c.CanAccess = allow; c.Resources = []admin.Resource{moneyCompanies{}} })},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	if err := model.Create(client.Context(), &Product{Name: "Tea", Price: 1234}); err != nil {
		t.Fatal(err)
	}
	book := client.Get("/admin/api/r/products/export?format=xlsx").AssertOK().Body
	z, err := zip.NewReader(bytes.NewReader([]byte(book)), int64(len(book)))
	if err != nil {
		t.Fatal(err)
	}
	part := func(name string) string {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(f)
		return string(raw)
	}
	sheet, styles := part("xl/worksheets/sheet1.xml"), part("xl/styles.xml")
	formats := strings.Split(styles[strings.Index(styles, "<cellXfs"):], "<xf")[1:]
	for _, want := range []struct{ cell, value, format string }{
		{"A2", "1234", `numFmtId="3"`},    // #,##0
		{"B2", "12.34", `numFmtId="4"`},   // #,##0.00
		{"C2", "1.234", `numFmtId="166"`}, // #,##0.000
	} {
		var style int
		at := strings.Index(sheet, `<c r="`+want.cell+`"`)
		if at < 0 {
			t.Fatalf("no cell %s in %s", want.cell, sheet)
		}
		var value string
		cell := sheet[at:]
		if _, err := fmt.Sscanf(cell[:strings.Index(cell, "</c>")], `<c r="`+want.cell+`" s="%d"><v>%s`, &style, &value); err != nil {
			t.Fatalf("%s: %v in %.80s", want.cell, err, cell)
		}
		value = strings.TrimSuffix(value, "</v>")
		if value != want.value || !strings.Contains(formats[style], want.format) {
			t.Errorf("%s = %s as %s, want %s as %s", want.cell, value, formats[style], want.value, want.format)
		}
	}
	if !strings.Contains(styles, `numFmtId="166" formatCode="#,##0.000"`) {
		t.Error("the three-decimal format is not defined")
	}
}
