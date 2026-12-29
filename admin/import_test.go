package admin_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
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
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{ImportCompanies{}, Categories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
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

// A file written in capitals names the same fields, options and records.
func TestImportReadsTurkishCapitals(t *testing.T) {
	client := newImportApp(t)
	category(t, client, "Kırtasiye")
	client.Upload("/admin/api/r/companies/import", nil, csvFile("COMPANY,CİTY,CATEGORY,PUBLISHED\nAda,İZMİR,KIRTASİYE,AÇIK\nBora,izmir,kırtasiye,HAYIR\n")).AssertOK().
		AssertJSONPath("columns", []any{"name", "city", "category_id", "published"}).
		AssertJSONPath("imported", 2)
	client.AssertDatabaseHas("companies", db.Values{"name": "Ada", "city": "İzmir", "category_id": 2, "published": true})
	client.AssertDatabaseHas("companies", db.Values{"name": "Bora", "city": "İzmir", "category_id": 2, "published": false})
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

// BrokenBranches has a Repeater whose Default breaks its own rules: the one
// way a row can fail inside a field no CSV column fills.
type BrokenBranches struct{ ImportCompanies }

func (BrokenBranches) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.Repeater("notes").Default([]any{map[string]any{"city": ""}}).Schema(field.Text("city").Required()),
	}
}

// Every error of a row is told, wherever it is: a row is never left out of
// a file that answers "imported".
func TestImportTellsErrorsInsideAField(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{BrokenBranches{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name\nAda\n")).AssertUnprocessable().
		AssertJSONPath("errors.0.line", 2).AssertJSONPath("errors.0.field", "notes.0.city").AssertJSONPath("errors.0.rule", "required")
	client.AssertDatabaseCount("companies", 0)
}

// A cell far longer than any name matches no record, and says so: SQLite
// refuses to look for more than 50,000 bytes, which was a 500.
func TestImportOfAnEndlessLabel(t *testing.T) {
	client := newImportApp(t)
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name,city,category\nAda,Ankara,"+strings.Repeat("a", 60_000)+"\n")).
		AssertUnprocessable().AssertJSONPath("errors.0.field", "category_id").AssertJSONPath("errors.0.rule", "exists")
	client.AssertDatabaseCount("companies", 0)
}

// importMany is ManyCompanies with Import on.
type importMany struct{ ManyCompanies }

func (importMany) Meta() admin.Meta { return admin.Meta{Slug: "companies", Import: true} }

// Each name in a list's cell is looked up inside the import's transaction,
// so a cell holds 500 at most, a name is looked up once, and a file with a
// thousand names wrong is read no further.
func TestImportOfManyNames(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{importMany{}, Features{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	for _, name := range []string{"Wi-Fi", "Parking"} {
		if err := model.Create(client.Context(), &Feature{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	const url = "/admin/api/r/companies/import"
	client.Upload(url, nil, csvFile("name,features\nAda,\"wi-fi, Parking\"\nBora,WI-FI\n")).AssertOK().AssertJSONPath("imported", 2)
	client.AssertDatabaseCount("company_feature", 3)
	client.Upload(url, nil, csvFile("name,features\nCem,\""+strings.Repeat("Wi-Fi,", 500)+"Parking\"\n")).
		AssertUnprocessable().AssertJSONPath("errors.0.field", "features")
	wrong := strings.Repeat("row,\""+strings.Repeat("x,", 400)+"\"\n", 5)
	client.Upload(url, nil, csvFile("name,features\n"+wrong)).
		AssertUnprocessable().AssertJSONCount("errors", 3).AssertJSONPath("errors.2.line", 4)
	client.AssertDatabaseCount("companies", 2)
}

// A header of any length costs little: the first 500 columns are read, and
// no field has a name longer than 500 bytes.
func TestImportOfAnEndlessHeader(t *testing.T) {
	client := newImportApp(t)
	client.Upload("/admin/api/r/companies/import", nil, csvFile("company,city"+strings.Repeat(",x", 498)+",published\nAda,Ankara\n")).
		AssertOK().AssertJSONPath("imported", 1).AssertJSONPath("columns", []any{"name", "city"})
	client.Upload("/admin/api/r/companies/import", nil, csvFile(strings.Repeat("x", 501)+",company,city\n1,Bora,Ankara\n")).
		AssertOK().AssertJSONPath("columns", []any{"name", "city"})
}

// The separator is the one under which the header names the form's fields,
// whatever other cells hold.
func TestImportFindsTheSeparator(t *testing.T) {
	for name, content := range map[string]string{
		"semicolons, commas in quotes": "\"Company\";\"City\";\"notes, a, b\"\nAda;Ankara;x\n",
		"semicolons, commas as typed":  "Company;City;first, second, third, fourth\nAda;Ankara;x\n",
		"commas, semicolons in quotes": "Company,City,\"a;b;c;d\"\nAda,Ankara,x\n",
		"every cell quoted":            "\"City\";\"Company\"\n\"Ankara\";\"Ada\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			client := newImportApp(t)
			client.Upload("/admin/api/r/companies/import", nil, csvFile(content)).AssertOK().AssertJSONPath("imported", 1)
			client.AssertDatabaseHas("companies", db.Values{"name": "Ada", "city": "Ankara"})
		})
	}
}

// A header that names no field is told so, in either kind of file.
func TestImportNamesNoField(t *testing.T) {
	client := newImportApp(t)
	for _, content := range []string{"\"Firma\";\"Ort\"\nAda;Ankara\n", "\"Firma\",\"Ort\"\nAda,Ankara\n"} {
		client.Upload("/admin/api/r/companies/import", nil, csvFile(content)).AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "no_columns")
	}
}

// What the panel exports it takes back: a Media column is left out, as the
// template leaves it out.
func TestImportLeavesMediaOut(t *testing.T) {
	client := newGiftApp(t)
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug"}).AssertCreated()
	exported := client.Get("/admin/api/r/gifts/export").AssertOK().Body
	if !strings.Contains(exported, "Photos") {
		t.Fatalf("the export has no photos column: %q", exported)
	}
	client.Upload("/admin/api/r/gifts/import", nil, webtest.File{Field: "file", Name: "gifts.csv", Content: []byte(exported)}).AssertOK().
		AssertJSONPath("imported", 1).AssertJSONPath("ignored.0", "Photos").AssertJSONCount("errors", 0)
}

// tripCompanies are written out and read back whole.
type tripCompanies struct{ admin.Base[Company] }

func (tripCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Import: true, DefaultSort: "id"}
}
func (tripCompanies) Table() []column.Column {
	return []column.Column{
		column.Text("name"), column.Text("city"), column.KeyValue("notes"),
		column.BelongsTo("category_id", "categories"), column.Text("color"),
	}
}
func (tripCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name"), field.Text("city"), field.KeyValue("notes"),
		field.BelongsTo("category_id", "categories"), field.Textarea("color"),
	}
}
func (tripCompanies) Filters() []filter.Filter { return []filter.Filter{filter.Text("name")} }

// worldCategories have names in two languages.
type worldCategories struct{ admin.Base[Category] }

func (worldCategories) Meta() admin.Meta       { return admin.Meta{Slug: "categories"} }
func (worldCategories) Table() []column.Column { return []column.Column{column.Text("name")} }
func (worldCategories) Form() []field.Field    { return []field.Field{field.Text("name").Translatable()} }
func (worldCategories) Filters() []filter.Filter {
	return []filter.Filter{filter.Text("name")}
}

// An export is read back as it was: a phone number kept the mark that stops
// a spreadsheet from running it, opening hours were parted at their own
// colons, and a related record with a name in two
// languages was not found by either.
func TestAnExportReadsBackAsItWas(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Resources = []admin.Resource{tripCompanies{}, worldCategories{}}
		c.ContentLocales = []string{"en", "tr"}
	})
	signIn(t, client, "admin@example.com")
	category := jsonID(t, client.PostJSON("/admin/api/r/categories", map[string]any{"name": map[string]any{"en": "Tea & cake", "tr": "Çay"}}).AssertCreated())
	client.PostJSON("/admin/api/r/categories", map[string]any{"name": "Other"}).AssertCreated()
	sent := map[string]any{
		"name": "-Ada", "city": "+90 555 123 45 67", "category_id": category,
		"notes": []any{map[string]any{"key": "Monday", "value": "09:00-12:00; 13:00-18:00"}, map[string]any{"key": "12:30", "value": "lunch"}},
		"color": "- tea\n- coffee; =1+1; '-5",
	}
	first := jsonID(t, client.PostJSON("/admin/api/r/companies", sent).AssertCreated())
	file := client.Get("/admin/api/r/companies/export?tz=Europe/Istanbul").AssertOK().Body
	client.Upload("/admin/api/r/companies/import?tz=Europe/Istanbul", nil, csvFile(file)).AssertOK().AssertJSONPath("imported", 1)

	was, is := client.GetJSON(recordURL("companies", first)), client.GetJSON(recordURL("companies", first+1))
	for _, name := range []string{"name", "city", "notes", "category_id", "color"} {
		if a, b := jsonAt(t, was.Body, name), jsonAt(t, is.Body, name); a != b || a == "null" {
			t.Errorf("%s: %s came back as %s", name, a, b)
		}
	}

	// Either language names it.
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name,category_id\nBora,çay\nCan,TEA & CAKE\nDeniz,Other\n")).AssertOK().AssertJSONPath("imported", 3)
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name,category_id\nEla,tr\n")).AssertUnprocessable()

	// And a filter reads the languages, not the JSON they are kept in.
	for text, total := range map[string]int{"tea &": 1, "Çay": 1, "tr": 0, "en": 0, "other": 1} {
		client.GetJSON("/admin/api/r/categories?filter[name]="+url.QueryEscape(text)).AssertOK().AssertJSONPath("total", total)
	}
}

// jsonAt is the value of data.name in a JSON body, as JSON.
func jsonAt(t *testing.T, body, name string) string {
	t.Helper()
	var record struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &record); err != nil {
		t.Fatal(err)
	}
	return string(record.Data[name])
}
