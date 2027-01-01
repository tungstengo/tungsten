package admin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"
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

// An error names the line a spreadsheet shows: blank lines count, with and
// without separators, and a cell of several lines is one.
func TestImportNamesTheLineOfTheFile(t *testing.T) {
	client := newImportApp(t)
	for _, c := range []struct {
		name, file string
		line       int
	}{
		{"no blank line", "name,city\nAda,Ankara\nBora,Paris\n", 3},
		{"empty lines", "name,city\nAda,Ankara\n\n\nBora,Paris\n", 5},
		{"lines of separators", "name,city\n,\nAda,Ankara\n , \nBora,Paris\n", 5},
		{"above the header", "\nname,city\nBora,Paris\n", 3},
		{"a cell of several lines", "name,city\n\"Ada\nand\nsons\",Ankara\n\nBora,Paris\n", 4},
		{"from Windows", "name,city\r\n\"Ada\r\nand sons\",Ankara\r\n\r\nBora,Paris\r\n", 4},
	} {
		t.Log(c.name)
		client.Upload("/admin/api/r/companies/import", nil, csvFile(c.file)).AssertUnprocessable().
			AssertJSONPath("errors.0.field", "city").
			AssertJSONPath("errors.0.line", c.line).
			AssertJSONMissingPath("errors.1")
	}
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

// listedCompanies call their columns otherwise than their fields: a list has
// less room than a form.
type listedCompanies struct{ admin.Base[Company] }

func (listedCompanies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Import: true, DefaultSort: "id"}
}

func (listedCompanies) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Company"),
		column.Text("city").Label("Place"),
		column.BelongsToMany("features", "features").Through("company_feature", "company_id", "feature_id").Label("Has"),
		column.Tags("tags").Label("Extras").Map(map[any]string{"wifi": "Wifi, free", "bar": `"Bar"`, "spa": "Spa"}),
		column.Text("contact_email").Label("Mail").VisibleTo(func(*web.Request) bool { return false }),
	}
}

func (listedCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Trade name").Required(),
		field.Text("city").Label("Town"),
		field.BelongsToMany("features", "features").Through("company_feature", "company_id", "feature_id").Label("What it offers"),
		field.CheckboxList("tags").Label("On the house").Options(map[string]string{"wifi": "Wifi, free", "bar": `"Bar"`, "spa": "Spa"}),
		field.Email("contact_email").Label("Address"),
	}
}

func newListedApp(t *testing.T, features ...string) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:      testDrivers,
		Migrations:   testMigrations,
		Translations: fstest.MapFS{"tr.json": {Data: []byte(`{"Company": "Şirket", "Has": "Olanaklar", "Extras": "İkramlar"}`)}},
		Middleware:   func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{listedCompanies{}, Features{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	for _, name := range features {
		if err := model.Create(client.Context(), &Feature{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

// A list's cell is parted at its commas, so a name with one in it came back
// as two names that no record has; and a column whose label is not the
// field's was left out of the import, a required one with an error on every
// row.
func TestAnExportOfAListReadsBackAsItWas(t *testing.T) {
	client := newListedApp(t, "Tea, coffee", "Parking", `"Best" view`, `5" screens, "large"`, `"Quoted"`, "a; =b, c")
	client.PostJSON("/admin/api/r/companies", map[string]any{
		"name": "Ada", "city": "Ankara", "features": []any{1, 2, 3, 4, 5, 6}, "tags": []any{"wifi", "bar", "spa"},
	}).AssertCreated()
	was := jsonAt(t, client.GetJSON(recordURL("companies", 1)).Body, "features")

	turkish := picking(client, "tr")
	for i, c := range []*laraveltest.Client{client, turkish} {
		file := c.Get("/admin/api/r/companies/export").AssertOK().Body
		c.Upload("/admin/api/r/companies/import", nil, csvFile(file)).AssertOK().AssertJSONPath("imported", i+1).
			AssertJSONPath("columns", []any{"name", "city", "features", "tags"}).AssertJSONPath("ignored", []any{})
		id := int64(i + 2)
		client.AssertDatabaseHas("companies", db.Values{"id": id, "name": "Ada", "city": "Ankara", "tags": `["wifi","bar","spa"]`})
		if is := jsonAt(t, client.GetJSON(recordURL("companies", id)).Body, "features"); is != was || is == "null" {
			t.Errorf("features: %s came back as %s", was, is)
		}
	}
	if file := client.Get("/admin/api/r/companies/export").AssertOK().Body; !strings.Contains(file, `"""Tea, coffee"", Parking, `) {
		t.Errorf("only a name that needs quotes gets them: %q", file)
	}
}

// What people type themselves still reads as before, quotes and all.
func TestImportReadsNamesInQuotes(t *testing.T) {
	client := newListedApp(t, "Tea, coffee", "Parking", `"Best" view`, `5" screens`, `"Open`)
	id, links := 0, 0
	for cell, want := range map[string][]int{
		`Parking,parking , ,`:            {2},
		`"tea, COFFEE" ,Parking`:         {1, 2},
		`"Parking"`:                      {2},
		`"Best" view, 5" screens`:        {3, 4},
		`"Open, Parking`:                 {5, 2},
		`Parking, "", "Tea, coffee",, 3`: {2, 1, 3},
	} {
		file := csvFile("name,features\nAda,\"" + strings.ReplaceAll(cell, `"`, `""`) + "\"\n")
		client.Upload("/admin/api/r/companies/import", nil, file).AssertOK().AssertJSONPath("imported", 1)
		id, links = id+1, links+len(want)
		client.AssertDatabaseCount("company_feature", links)
		for _, feature := range want {
			client.AssertDatabaseHas("company_feature", db.Values{"company_id": id, "feature_id": feature})
		}
	}
	// A comma outside quotes still parts two names.
	client.Upload("/admin/api/r/companies/import", nil, csvFile("name,features\nAda,\"Tea, coffee\"\n")).AssertUnprocessable().AssertJSONPath("errors.0.field", "features")
}

// A column's label names its field only where no field of the form is called
// so, and a column that the user may not see names none.
func TestImportHeaderIsTheFormsFirst(t *testing.T) {
	client := newListedApp(t)
	client.Upload("/admin/api/r/companies/import", nil, csvFile("Company,Trade name,Mail,Place\nNo,Ada,a@example.com,Ankara\n")).AssertOK().
		AssertJSONPath("columns", []any{"name", "city"}).AssertJSONPath("ignored", []any{"Company", "Mail"})
	client.AssertDatabaseHas("companies", db.Values{"name": "Ada", "city": "Ankara"})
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

// importedList is a resource called companies with these columns and fields.
type importedList struct {
	admin.Base[Company]
	columns []column.Column
	form    []field.Field
}

func (importedList) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Import: true, DefaultSort: "id"}
}
func (l importedList) Table() []column.Column { return l.columns }
func (l importedList) Form() []field.Field    { return l.form }

func newReadBackApp(t *testing.T, columns []column.Column, form []field.Field) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{importedList{columns: columns, form: form}, Categories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
}

// The docs say to write the id where names repeat. Each one counted as a name
// that matched nothing: after a thousand the file was read no further, and
// what stood before was imported as if it were all.
func TestImportByIDImportsEveryRow(t *testing.T) {
	client := newImportApp(t)
	const url, rows = "/admin/api/r/companies/import", 1200
	var file strings.Builder
	file.WriteString("name,city,category\n")
	for i := range rows {
		fmt.Fprintf(&file, "Company %d,Ankara,1\n", i)
	}
	client.Upload(url, nil, csvFile(file.String()+"Last,Ankara,99\n")).AssertUnprocessable().
		AssertJSONCount("errors", 1).AssertJSONPath("errors.0.line", rows+2).AssertJSONPath("errors.0.rule", "exists")
	client.AssertDatabaseCount("companies", 0)
	client.Upload(url, nil, csvFile(file.String())).AssertOK().AssertJSONPath("imported", rows)
	client.AssertDatabaseCount("companies", rows)
}

// A name that matches nothing is no error in a field its condition hides, so
// however many there are, no row is left out without a word.
func TestImportLeavesNoRowOutWithoutAWord(t *testing.T) {
	client := newReadBackApp(t, []column.Column{column.Text("name")}, []field.Field{
		field.Text("name"), field.Toggle("published"), field.BelongsTo("category_id", "categories").VisibleWhen("published", true),
	})
	const rows = 1200
	var file strings.Builder
	file.WriteString("name,published,category_id\n")
	for i := range rows {
		fmt.Fprintf(&file, "Company %d,0,Nothing %d\n", i, i)
	}
	client.Upload("/admin/api/r/companies/import", nil, csvFile(file.String())).AssertOK().AssertJSONPath("imported", rows).
		AssertJSONPath("columns", []any{"name", "published", "category_id"})
	client.AssertDatabaseCount("companies", rows)
}

// A cell of tags holds as many as its field takes, no more and no less.
// They are kept in a long text: 700 do not fit in a string column.
func TestImportHoldsTagsToTheirFieldsNumber(t *testing.T) {
	tags := func(n int) (list []any, cell string) {
		for i := range n {
			list = append(list, fmt.Sprint(i))
			cell += fmt.Sprint(i, ",")
		}
		return list, `"` + cell + `"`
	}
	columns := []column.Column{column.Text("name"), column.Tags("notes")}
	const url = "/admin/api/r/companies"

	client := newReadBackApp(t, columns, []field.Field{field.Text("name"), field.Tags("notes")})
	list, cell := tags(510)
	client.PostJSON(url, map[string]any{"name": "Ada", "notes": list}).AssertUnprocessable().AssertJSONPath("errors.notes.0.rule", "max_items")
	client.Upload(url+"/import", nil, csvFile("name,notes\nAda,"+cell+"\n")).AssertUnprocessable().AssertJSONPath("errors.0.rule", "max_items")

	client = newReadBackApp(t, columns, []field.Field{field.Text("name"), field.Tags("notes").MaxItems(900)})
	list, _ = tags(700)
	client.PostJSON(url, map[string]any{"name": "Ada", "notes": list}).AssertCreated()
	client.Upload(url+"/import", nil, csvFile(client.Get(url+"/export").AssertOK().Body)).AssertOK().AssertJSONPath("imported", 1)
	was, is := jsonAt(t, client.GetJSON(recordURL("companies", 1)).Body, "notes"), jsonAt(t, client.GetJSON(recordURL("companies", 2)).Body, "notes")
	if was != is {
		t.Errorf("%s came back as %s", was, is)
	}
}

// A heading that stands over two columns names neither: the field of that
// name took the first of them, whatever was in it.
func TestImportTakesNoHeadingOfTwoColumns(t *testing.T) {
	client := newReadBackApp(t,
		[]column.Column{column.Text("city").Label("Name"), column.Text("name").Label("name"), column.Text("contact_email").Label("Mail")},
		[]field.Field{field.Text("name").Label("Trade name"), field.Text("city").Label("Town"), field.Email("contact_email").Label("Address")})
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "Ankara", "contact_email": "a@example.com"}).AssertCreated()
	file := client.Get("/admin/api/r/companies/export").AssertOK().Body
	client.Upload("/admin/api/r/companies/import?dry_run=1", nil, csvFile(file)).AssertOK().
		AssertJSONPath("columns", []any{"contact_email"}).AssertJSONPath("ignored", []any{"Name", "name"})
}

// A Badge's own words stand for the options they show, unless one stands for
// two.
func TestImportReadsTheWordsOfABadge(t *testing.T) {
	client := newReadBackApp(t,
		[]column.Column{column.Text("name"), column.Badge("tier").Label("Plan").Map(map[any]string{"free": "Free plan", "pro": "Pro plan", "team": "Large", "max": "LARGE"})},
		[]field.Field{field.Text("name"), field.Radio("tier").Options([]string{"free", "pro", "team", "max"})})
	const url = "/admin/api/r/companies"
	client.PostJSON(url, map[string]any{"name": "Ada", "tier": "pro"}).AssertCreated()
	client.Upload(url+"/import", nil, csvFile(client.Get(url+"/export").AssertOK().Body)).AssertOK().AssertJSONPath("imported", 1)
	client.AssertDatabaseHas("companies", db.Values{"id": 2, "tier": "pro"})
	client.Upload(url+"/import", nil, csvFile("name,Plan\nBora,Large\n")).AssertUnprocessable().AssertJSONPath("errors.0.rule", "in")
}

// slowImports takes longer over a row than a route has by default.
type slowImports struct{ ImportCompanies }

func (slowImports) Can(_ *web.Request, op admin.Op, _ *Company) error {
	if op == admin.OpCreate {
		time.Sleep(40 * time.Second)
	}
	return nil
}

// A route has 30 seconds, which 5,000 rows pass where the database is on
// another machine: the user was told that it failed, also when the rows were in.
// The clock is synctest's, in a process of its own: Laravel for Go keeps the
// channels of its timeouts for the next request, and a bubble may share none
// with the tests before and after it.
func TestASlowImportIsAnswered(t *testing.T) {
	if testDatabaseURL() != "sqlite::memory:" {
		t.Skip("the clock of a synctest bubble stands still while a server is waited for")
	}
	const alone = "ADMIN_TEST_SLOW_IMPORT"
	if os.Getenv(alone) == "" {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestASlowImportIsAnswered$", "-test.count=1")
		cmd.Env = append(os.Environ(), alone+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	synctest.Test(t, func(t *testing.T) {
		client := laraveltest.New(t, laravel.Options{
			Drivers:    testDrivers,
			Migrations: testMigrations,
			Packages: []laravel.Package{admin.New(func(c *admin.Config) {
				c.CanAccess = allow
				c.Resources = []admin.Resource{slowImports{}, Categories{}}
			})},
		}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
		client.Upload("/admin/api/r/companies/import", nil, csvFile("name;city\nAda;Ankara\n")).AssertOK().AssertJSONPath("imported", 1)
	})
}

// Once the rows of an import are saved, every one is logged and heard,
// whether the browser still waits for the answer or not.
func TestAnImportIsLoggedWhole(t *testing.T) {
	var leave context.CancelFunc
	heard := 0
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				ctx, cancel := context.WithCancel(r)
				defer cancel()
				leave = cancel
				return next(r.WithContext(ctx))
			}))
		},
		Listeners: []laravel.Listener{laravel.Listen(func(ctx context.Context, e admin.RecordChanged) error {
			if e.Action != "imported" {
				return nil
			}
			leave() // the user closes the page at the first one
			if e.Title != "" && ctx.Err() == nil {
				heard++
			}
			return nil
		})},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.ActivityLog = true
			c.Resources = []admin.Resource{ImportCompanies{}, Categories{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)

	const rows = 620 // more than one batch of log entries
	var file strings.Builder
	file.WriteString("name;city\n")
	for i := range rows {
		fmt.Fprintf(&file, "Company %d;Ankara\n", i)
	}
	client.Upload("/admin/api/r/companies/import", nil, csvFile(file.String()))
	client.AssertDatabaseCount("companies", rows)
	client.AssertDatabaseCount("admin_activity", rows)
	client.AssertDatabaseHas("admin_activity", db.Values{"resource": "companies", "action": "imported", "title": fmt.Sprint("Company ", rows-1)})
	if heard != rows {
		t.Errorf("%d of %d imported records were heard", heard, rows)
	}
}

func TestImportOfAnEmptyFile(t *testing.T) {
	client := newImportApp(t)
	for _, file := range []string{"", "\n\n"} {
		client.Upload("/admin/api/r/companies/import", nil, csvFile(file)).AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "csv")
	}
}
