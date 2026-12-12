package gen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const models = `package models

import "time"

type Company struct {
	ID          int64      ` + "`json:\"id\"`" + `
	CategoryID  int64      ` + "`json:\"category_id\"`" + `
	Name        string     ` + "`json:\"name\"`" + `
	ContactEmail *string   ` + "`json:\"contact_email\"`" + `
	Description string     ` + "`json:\"description\"`" + `
	Logo        *string    ` + "`json:\"logo\"`" + `
	Employees   int        ` + "`json:\"employees\"`" + `
	IsVerified  bool       ` + "`json:\"verified\" db:\"verified\"`" + `
	FoundedOn   *time.Time ` + "`json:\"founded_on\"`" + `
	APIToken    string     ` + "`json:\"-\"`" + `
	Internal    string     ` + "`db:\"-\"`" + `
	Category    *Category  ` + "`model:\"belongs_to\"`" + `
	CreatedAt   time.Time  ` + "`json:\"created_at\"`" + `
	UpdatedAt   time.Time  ` + "`json:\"updated_at\"`" + `
}

type Category struct {
	ID   int64
	Name string
}
`

func writeModels(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "company.go"), []byte(models), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFindModel(t *testing.T) {
	m, err := FindModel(writeModels(t), "Company")
	if err != nil {
		t.Fatal(err)
	}

	var cols []string
	for _, f := range m.Fields {
		cols = append(cols, f.Column+":"+f.GoType)
	}
	got := strings.Join(cols, " ")
	want := "id:int64 category_id:int64 name:string contact_email:*string description:string logo:*string employees:int verified:bool founded_on:*time.Time api_token:string created_at:time.Time updated_at:time.Time"
	if got != want {
		t.Fatalf("fields:\n%s\nwant:\n%s", got, want)
	}

	if _, err := FindModel(writeModels(t), "Nope"); err == nil {
		t.Fatal("expected an error for a missing struct")
	}
}

func TestResource(t *testing.T) {
	m, err := FindModel(writeModels(t), "Company")
	if err != nil {
		t.Fatal(err)
	}

	src, err := Resource(m, Options{Package: "panel", ModelsImport: "app/models"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(src)
	// gofmt aligns struct literals, so compare with runs of spaces collapsed...
	flat := strings.Join(strings.Fields(out), " ")

	for _, want := range []string{
		"package panel",
		`"app/models"`,
		"type Companies struct{ admin.Base[models.Company] }",
		`Slug:     "companies"`,
		`Singular: "company"`,
		`DefaultSort: "-created_at"`,
		`column.Text("name").Sortable().Searchable()`,
		`column.BelongsTo("category_id", "categories")`,
		`field.BelongsTo("category_id", "categories").Required()`,
		`field.Email("contact_email"),`,
		`field.Textarea("description").Required()`,
		`column.Image("logo")`,
		`field.File("logo").Image(),`,
		`field.Number("employees").Required()`,
		`field.Toggle("verified")`,
		`filter.Boolean("verified")`,
		`field.Date("founded_on"),`,
		`field.Password("api_token")`,
		`column.Date("created_at").Since().Sortable()`,
		`filter.DateRange("created_at")`,
		`"github.com/tungstengo/tungsten/admin/filter"`,
	} {
		if !strings.Contains(flat, strings.Join(strings.Fields(want), " ")) {
			t.Errorf("generated code is missing %s\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"internal", "updated_at", `"id"`, "Category\"", "column.Text(\"api_token\")"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("generated code should not mention %s\n%s", unwanted, out)
		}
	}
}

func TestPlural(t *testing.T) {
	for in, want := range map[string]string{
		"Company": "Companies", "Category": "Categories", "Post": "Posts", "Box": "Boxes",
		"Day": "Days", "Status": "Statuses", "Match": "Matches", "company": "companies", "FAQ": "FAQS",
	} {
		if got := Plural(in); got != want {
			t.Errorf("Plural(%q) = %q, want %q", in, got, want)
		}
	}
}

// A user's email is unique and their password is asked for on create, at
// least 8 characters; an edit left blank keeps the stored one.
func TestUserResource(t *testing.T) {
	m := Model{Name: "User", Fields: []Field{
		{Column: "name", GoType: "string"},
		{Column: "email", GoType: "string"},
		{Column: "password", GoType: "string"},
	}}
	src, err := Resource(m, Options{Package: "panel", ModelsImport: "app/models"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`field.Email("email").Required().Unique("users", "email")`,
		`field.Password("password").Min(8).Required()`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("generated code is missing %s\n%s", want, src)
		}
	}
}
