package gen

import (
	"go/parser"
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

// A calendar day of the framework's own type is guessed as a day, and a
// model that keeps what it deletes gets a trash.
func TestDaysAndTheTrash(t *testing.T) {
	dir := t.TempDir()
	src := `package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

type Repair struct {
	ID        int64
	Device    string
	Arrived   date.Date
	ReadyOn   *date.Date
	Status    string
	Quote     *numeric.Decimal
	DeletedAt *time.Time
}
`
	if err := os.WriteFile(filepath.Join(dir, "repair.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := FindModel(dir, "Repair")
	if err != nil {
		t.Fatal(err)
	}
	out, err := Resource(m, Options{Package: "panel", ModelsImport: "app/models"})
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(string(out)), " ")
	for _, want := range []string{
		`SoftDeletes: true,`,
		`column.Date("arrived").Sortable(),`,
		`field.Date("arrived").Required(),`,
		`filter.DateRange("arrived"),`,
		`column.Date("ready_on").Sortable(),`,
		`// One of a few words? Say so with field.Select and .Options here, and column.Badge in the list. field.Text("status")`,
		`then list Repairs{} in the panel's`,
		`field.Date("ready_on"),`,
		`column.Number("quote").Sortable(),`,
		`field.Number("quote"),`,
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("generated code is missing %s\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"deleted_at", "no guess"} {
		if strings.Contains(flat, unwanted) {
			t.Errorf("generated code should not mention %s\n%s", unwanted, out)
		}
	}

	// The installer has listed it already.
	if out, err = Resource(m, Options{Package: "panel", ModelsImport: "app/models", Listed: true}); err != nil {
		t.Fatal(err)
	}
	if s := string(out); strings.Contains(s, "then list") || !strings.Contains(s, "// installer, which listed it in the panel's Resources: review the guesses.\ntype Repairs struct") {
		t.Errorf("the installer's resource asks for what is done:\n%s", s)
	}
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
	// gofmt aligns struct literals, so compare with runs of spaces collapsed.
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
		`// api_token is json:"-" in the model, so the panel leaves it out. For the form to set it: field.Password("api_token")`,
		`column.Date("created_at").Since().Sortable()`,
		`filter.DateRange("created_at")`,
		`"github.com/tungstengo/tungsten/admin/filter"`,
	} {
		if !strings.Contains(flat, strings.Join(strings.Fields(want), " ")) {
			t.Errorf("generated code is missing %s\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"internal", "SoftDeletes", "updated_at", `"id"`, "Category\"", "column.Text(\"api_token\")"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("generated code should not mention %s\n%s", unwanted, out)
		}
	}
}

// What a model keeps out of its JSON is in no list, filter or form until the
// developer puts it there.
func TestWhatTheModelHidesStaysHidden(t *testing.T) {
	dir := t.TempDir()
	src := "package models\n\nimport \"time\"\n\ntype Merchant struct {\n" +
		"\tID int64\n\tName string\n\tIBAN string `json:\"-\"`\n\tFeeCents int64 `json:\"-\"`\n\tBlocked bool `json:\"-\"`\n" +
		"\tOldPasswordHash string `json:\"-\"`\n\tPasswordChangedAt *time.Time `json:\"-\"`\n" +
		"\tPasswordSalt string `json:\"-\"`\n\tSMTPPassword string `json:\"-\"`\n" +
		"\tPassword string `json:\"-\"`\n\tDashed string `json:\"-,\"`\n\tDeletedAt *time.Time `json:\"-\"`\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "merchant.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := FindModel(dir, "Merchant")
	if err != nil {
		t.Fatal(err)
	}
	out, err := Resource(m, Options{Package: "panel", ModelsImport: "app/models"})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		for _, hidden := range []string{"iban", "fee_cents", "blocked", "old_password_hash", "password_changed_at", "password_salt", "smtp_password"} {
			if strings.Contains(line, hidden) && !strings.HasPrefix(strings.TrimSpace(line), "// "+hidden+" is json:") {
				t.Errorf("%s is in the resource: %s", hidden, line)
			}
		}
	}
	for _, want := range []string{
		`For the form to set it: field.Money("fee_cents").Currency("USD")`, `For the form to set it: field.Text("iban").Max(255)`,
		// A password is asked for and never shown; "-," is a JSON name, and a
		// model that keeps what it deletes has a trash.
		`field.Password("password").Min(8).Required(),`, `column.Text("dashed")`, "SoftDeletes",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("generated code is missing %s\n%s", want, out)
		}
	}
}

// An id that no model is named after stays a number: a picker of a resource
// the panel does not have would stop the app.
func TestResourceWithoutTheLinkedModel(t *testing.T) {
	m := Model{Name: "Comment", Fields: []Field{{Column: "id", GoType: "int64"}, {Column: "post_id", GoType: "int64"}, {Column: "parent_id", GoType: "*int64"}, {Column: "author_id", GoType: "int64"}}}
	src, err := Resource(m, Options{Package: "panel", ModelsImport: "app/models", Linked: func(slug string) bool { return slug == "posts" }})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`column.BelongsTo("post_id", "posts")`,
		`column.Number("parent_id"),`,
		`say: field.BelongsTo("parent_id", "comments")`,
		"\t\tfield.Number(\"parent_id\"),\n",
		`say: field.BelongsTo("author_id", "users")`,
		`field.Number("author_id").Required(),`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("generated code is missing %s\n%s", want, src)
		}
	}
	if strings.Contains(string(src), `filter.BelongsTo("parent_id"`) {
		t.Errorf("a filter by a resource that is not there\n%s", src)
	}
	if got := strings.Join(Slugs([]Model{m, {Name: "Empty"}, {Name: "Category", Fields: m.Fields}}), " "); got != "comments categories" {
		t.Errorf("Slugs = %s", got)
	}
}

func TestPlural(t *testing.T) {
	for in, want := range map[string]string{
		"Company": "Companies", "Category": "Categories", "Post": "Posts", "Box": "Boxes",
		"Day": "Days", "Status": "Statuses", "Match": "Matches", "company": "companies", "FAQ": "FAQS",
		// The table's name, or a Unique rule asks a table that is not there.
		"Person": "People", "Feedback": "Feedback", "order_item": "order_items",
	} {
		if got := Plural(in); got != want {
			t.Errorf("Plural(%q) = %q, want %q", in, got, want)
		}
	}
}

// typeOf is a field's type as FindModel reads it from the source.
func typeOf(t *testing.T, src string) string {
	t.Helper()
	e, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatal(err)
	}
	return typeString(e)
}

// A user's email is unique and their password is asked for on create, at
// least 8 characters; an edit left blank keeps the stored one.
func TestUserResource(t *testing.T) {
	m := Model{Name: "User", Fields: []Field{
		{Column: "name", GoType: "string"},
		{Column: "email", GoType: "string"},
		{Column: "password", GoType: "string"},
		{Column: "two_factor", GoType: typeOf(t, "*crypt.Encrypted[auth.TwoFactorCredentials]")},
	}}
	src, err := Resource(m, Options{Package: "panel", ModelsImport: "app/models"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "two_factor") {
		t.Errorf("Laravel's two-factor secret is no field of the panel:\n%s", src)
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

func TestIconFor(t *testing.T) {
	for name, want := range map[string]string{
		"user":        "users",
		"blog_post":   "file-text",
		"order":       "receipt",
		"category":    "tags",
		"invoice":     "invoice",
		"car":         "car",
		"widget_part": "layers",
		"":            "layers",
	} {
		if got := iconFor(name); got != want {
			t.Errorf("iconFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestHumanizeMultibyte(t *testing.T) {
	if got := humanize("ürün_kodu"); got != "Ürün kodu" {
		t.Errorf("humanize = %q", got)
	}
}

const productModels = `package models

import "encoding/json"

type Cents int64

type Product struct {
	ID       int64
	Name     string
	Slug     string
	Price    int64
	Shipping Cents
	Discount float64
	Stock    int64
	Status   ProductStatus
	Origin   *Origin
	Extra    json.RawMessage
}
`

const productTypes = `package models

type ProductStatus string

const (
	ProductDraft    ProductStatus = "draft"
	ProductSoldOut  ProductStatus = "sold-out"
	productInternal ProductStatus = "internal"
)

type Origin string

const OriginLocal = Origin("local")
`

// A named string type with constants becomes a badge, a Select and a filter,
// wherever its constants are; a type the generator has no guess for leaves a
// comment rather than nothing.
func TestProductResource(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{"product.go": productModels, "types.go": productTypes} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := FindModel(dir, "Product")
	if err != nil {
		t.Fatal(err)
	}
	all, err := Models(dir)
	if err != nil || len(all) != 1 || len(all[0].Fields[7].Choices) != 2 {
		t.Fatalf("Models = %+v, %v", all, err)
	}
	src, err := Resource(m, Options{Package: "panel", ModelsImport: "app/models"})
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(string(src)), " ")
	for _, want := range []string{
		`var productStatusOptions = []field.Option{ {Value: string(models.ProductDraft), Label: "Draft"}, {Value: string(models.ProductSoldOut), Label: "Sold out"}, }`,
		`models.ProductSoldOut: "Sold out",`,
		`column.Badge("status").Map(productStatusLabels),`,
		`field.Select("status").Options(productStatusOptions).Required(),`,
		`filter.Select("status").Options(productStatusOptions),`,
		`field.Select("origin").Options(productOriginOptions),`,
		`field.Slug("slug", "name").Max(255).Unique("products", "slug").Required(),`,
		`column.Money("price").Currency("USD").Sortable(),`,
		`field.Money("price").Currency("USD").Required(),`,
		`field.Number("shipping").Required(),`,
		`field.Number("discount").Required(),`,
		`field.Number("stock").Required(),`,
		`// extra (json.RawMessage): no guess for this type; add it by hand.`,
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("generated code is missing %s\n%s", want, src)
		}
	}
	if strings.Contains(flat, "productInternal") {
		t.Errorf("an unexported constant cannot be used from the panel:\n%s", src)
	}
}

// generate writes the resources of every model in src, by the model's name.
func generate(t *testing.T, src string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "models.go"), []byte("package models\n\n"+src), 0o644); err != nil {
		t.Fatal(err)
	}
	all, err := Models(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range all {
		one, err := FindModel(dir, m.Name)
		if err != nil {
			t.Fatal(err)
		}
		code, err := Resource(one, Options{Package: "panel", ModelsImport: "app/models", Models: all})
		if err != nil {
			t.Fatal(err)
		}
		out[m.Name] = strings.Join(strings.Fields(string(code)), " ")
	}
	return out
}

func holds(t *testing.T, code string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(code, w) {
			t.Errorf("generated code is missing %s\n%s", w, code)
		}
	}
}

// Order's item_status and OrderItem's status were both orderItemStatus: the
// panel package did not compile.
func TestTwoModelsOptionsHaveNamesOfTheirOwn(t *testing.T) {
	out := generate(t, `
type Status string

const StatusOpen Status = "open"

type Order struct {
	ID         int64
	ItemStatus Status
	Payment    Status
	ItemKind   Status
}

type OrderItem struct {
	ID     int64
	Status Status
	Kind   string // no options, so its name takes none
}
`)
	holds(t, out["Order"], "var itemStatusOfOrderOptions =", "var itemStatusOfOrderLabels =", ".Options(itemStatusOfOrderOptions)", "Map(itemStatusOfOrderLabels)", "var orderPaymentOptions =", "var orderItemKindOptions =")
	holds(t, out["OrderItem"], "var statusOfOrderItemOptions =", ".Options(statusOfOrderItemOptions)")
	if both := out["Order"] + out["OrderItem"]; strings.Contains(both, "orderItemStatus") {
		t.Errorf("one name for two:\n%s", both)
	}
}

// A second constant of the same value was a second key of the labels, which
// does not compile either.
func TestAValueIsOneChoice(t *testing.T) {
	out := generate(t, `
type Role string

const (
	RoleMember  Role = "member"
	RoleAdmin   Role = "admin"
	DefaultRole Role = "member"
)

type Level int

const (
	LevelLow Level = iota
	LevelHigh
)

type Member struct {
	ID   int64
	Role Role
}
`)
	holds(t, out["Member"], `map[any]string{ models.RoleMember: "Member", models.RoleAdmin: "Admin", }`)
	if strings.Contains(out["Member"], "DefaultRole") {
		t.Errorf("a value is there twice:\n%s", out["Member"])
	}
}

// Columns that several models share may stand in a struct they embed
// (docs/models.md). Without them a model had no resource, or no trash: the
// panel then deleted its records for good.
func TestEmbeddedColumns(t *testing.T) {
	out := generate(t, `
type Base struct {
	ID        int64
	CreatedAt time.Time
}

type Timestamps struct {
	CreatedAt time.Time
	DeletedAt *time.Time
}

type Invoice struct {
	model.Model
	Base
	Number string
	secret string
	VisitID int64
	Visit   *Visit `+"`model:\"belongsTo\"`"+`
	Last    Visit  `+"`db:\"-\"`"+`
}

// A field of its type does not embed it.
type Visit struct {
	ID        int64
	CreatedAt time.Time
}

type Note struct {
	ID   int64
	Body string
	Timestamps
	Extra Timestamps `+"`db:\"-\"`"+`
}

type Person struct {
	ID   int64
	Name string
}

type Doctor struct {
	Person
	Ward string
}

type Loop struct {
	ID   int64
	Name string
	Loop
}
`)
	if _, ok := out["Base"]; ok || len(out) != 6 {
		t.Errorf("resources of %d models, one of them Base: %v", len(out), ok)
	}
	holds(t, out["Invoice"], `DefaultSort: "-created_at"`, `column.Date("created_at")`, `field.Text("number")`)
	if strings.Contains(out["Invoice"], "secret") {
		t.Errorf("a field that is no column is there:\n%s", out["Invoice"])
	}
	holds(t, out["Note"], `DefaultSort: "-created_at"`, "SoftDeletes: true", `field.Textarea("body")`)
	// A model that another one embeds is still a model.
	holds(t, out["Person"], `field.Text("name")`)
	holds(t, out["Doctor"], `field.Text("name")`, `field.Text("ward")`)
}

// The rule asked the table of the struct's name, and every save failed: there
// is no such table.
func TestUniqueAsksTheModelsOwnTable(t *testing.T) {
	out := generate(t, `
const pagesTable = "cms_pages"

type User struct {
	ID    int64
	Email string
}

func (User) TableName() string { return "staff" }

type Page struct {
	ID    int64
	Title string
	Slug  string
}

func (*Page) TableName() string { return pagesTable }

type Post struct {
	ID    int64
	Title string
	Slug  string
}

func (Post) TableName() string { return prefix() + "posts" }

type Story struct {
	ID    int64
	Title string
	Slug  string
}
`)
	holds(t, out["User"], `field.Email("email").Required().Unique("staff", "email"),`)
	holds(t, out["Page"], `field.Slug("slug", "title").Max(255).Unique("cms_pages", "slug").Required(),`)
	holds(t, out["Story"], `.Unique("stories", "slug")`)
	holds(t, out["Post"], `the table that TableName answers. field.Slug("slug", "title").Max(255).Required(),`)
	if strings.Contains(out["Post"], `.Unique("`) {
		t.Errorf("a table is guessed that the model names in code:\n%s", out["Post"])
	}
}
