package admin_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type ImportCompanies struct{ admin.Base[Company] }

func (ImportCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Import: true}
}
func (ImportCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (ImportCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Company").Required().Unique("companies", "name"),
		field.Select("city").Options([]string{"Ankara", "İzmir"}).Required(),
		field.BelongsTo("category_id", "categories").Label("Category"),
		field.Toggle("published"),
		field.KeyValue("notes").Label("Hours"),
		field.File("logo"),
	}
}

func newImportApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{ImportCompanies{}, Categories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	category(t, client, "Cafe")
	return client
}

func csvFile(content string) webtest.File {
	return webtest.File{Field: "file", Name: "companies.csv", Content: []byte(content)}
}

func TestImportCSV(t *testing.T) {
	client := newImportApp(t)
	file := "\xEF\xBB\xBFcompany;City;category;Published;Hours;logo;extra\n" +
		"Ada;İzmir;cafe;evet;\"Mon: 9–18; Tue: 9–17\";x.png;?\n" +
		"\n" +
		"Bora;Ankara;;0;;;\n"

	// A dry run checks everything and writes nothing.
	client.Upload("/admin/api/r/companies/import?dry_run=1", nil, csvFile(file)).AssertOK().
		AssertJSONPath("rows", 2).
		AssertJSONPath("imported", 0).
		AssertJSONPath("columns", []any{"name", "city", "category_id", "published", "notes"}).
		AssertJSONPath("ignored", []any{"logo", "extra"})
	client.AssertDatabaseCount("companies", 0)

	client.Upload("/admin/api/r/companies/import", nil, csvFile(file)).AssertOK().AssertJSONPath("imported", 2)
	client.AssertDatabaseHas("companies", db.Values{"name": "Ada", "city": "İzmir", "category_id": 1, "published": true,
		"notes": `[{"key":"Mon","value":"9–18"},{"key":"Tue","value":"9–17"}]`, "logo": nil})
	client.AssertDatabaseHas("companies", db.Values{"name": "Bora", "published": false, "category_id": nil})
}

func TestImportIsAllOrNothing(t *testing.T) {
	client := newImportApp(t)
	file := "name,city,category\n" +
		"Ada,İzmir,Cafe\n" +
		"Ada,Ankara,\n" + // same name as the row above: Unique sees it
		"Cem,Paris,Bakery\n"

	client.Upload("/admin/api/r/companies/import", nil, csvFile(file)).AssertUnprocessable().
		AssertJSONPath("errors.0.line", 3).AssertJSONPath("errors.0.field", "name").AssertJSONPath("errors.0.rule", "unique").
		AssertJSONPath("errors.1.line", 4).AssertJSONPath("errors.1.rule", "in").
		AssertJSONPath("errors.2.line", 4).AssertJSONPath("errors.2.field", "category_id").AssertJSONPath("errors.2.rule", "exists")
	client.AssertDatabaseCount("companies", 0)
}

func TestImportNeedsTheFlagAndAMatchingHeader(t *testing.T) {
	client := newImportApp(t)
	client.Upload("/admin/api/r/companies/import", nil, csvFile("foo,bar\n1,2\n")).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "no_columns")

	res := client.Get("/admin/api/r/companies/import/template").AssertOK()
	if !strings.HasPrefix(res.Body, "\xEF\xBB\xBFCompany,City,Category,Published,Hours\n") {
		t.Errorf("template = %q", res.Body)
	}

	plain := newApp(t, allow) // the fixture resource has no Import
	plain.Upload("/admin/api/r/companies/import", nil, csvFile("name\nAda\n")).AssertNotFound()
}
