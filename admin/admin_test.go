package admin_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

type Company struct {
	ID           int64      `json:"id"`
	CategoryID   *int64     `json:"category_id"`
	Name         string     `json:"name"`
	City         string     `json:"city"`
	ContactEmail *string    `json:"contact_email"`
	Password     string     `json:"-" db:"owner_password"`
	Secret       string     `json:"-" db:"api_token"`
	Published    bool       `json:"published"`
	FoundedOn    *time.Time `json:"founded_on"`
	Logo         *string    `json:"logo"`
	Brochure     *string    `json:"brochure"`
	Tags         *string    `json:"tags"`
	Slug         *string    `json:"slug"`
	Color        *string    `json:"color"`
	Tier         *string    `json:"tier"`
	Notes        *string    `json:"notes"`
	DeletedAt    *time.Time `json:"deleted_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Categories has no Form, so the panel treats it as read-only.
type Categories struct{ admin.Base[Category] }

func (Categories) Meta() admin.Meta { return admin.Meta{Slug: "categories"} }

func (Categories) Table() []column.Column { return []column.Column{column.Text("name")} }

func (Categories) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("companies", "category_id")}
}

func (Companies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required().Max(40).Unique("companies", "name"),
		field.Select("city").Options([]string{"Ankara", "İzmir", "Bursa"}).Required(),
		field.Email("contact_email"),
		field.BelongsTo("category_id", "categories"),
		field.Password("owner_password"),
		field.Toggle("published"),
		field.Date("founded_on"),
		field.File("logo").Image(),
		field.File("brochure").MaxKB(1),
		field.Section("Details"),
		field.Tags("tags").Half(),
		field.Slug("slug", "name").Half(),
		field.Color("color"),
		field.Radio("tier").Options([]string{"free", "pro"}),
		field.Markdown("notes"),
	}
}

type Companies struct{ admin.Base[Company] }

func (Companies) Meta() admin.Meta {
	return admin.Meta{Slug: "companies", Label: "Companies", Icon: "building", DefaultSort: "name"}
}

func (Companies) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Text("city").Sortable(),
		column.Badge("published").Map(map[any]string{true: "Live", false: "Draft"}),
		column.BelongsTo("category_id", "categories"),
		column.Image("logo"),
	}
}

func (Companies) Actions() []action.Action {
	return []action.Action{
		action.Bulk("publish", "Publish").Confirm().AlsoRow().Handle(func(r *web.Request, in action.Input) (action.Result, error) {
			n, err := model.Query[Company]().WhereIn("id", in.IDs).Update(r, db.Values{"published": true})
			return action.Message("%d published", n), err
		}),
		action.Row("fail", "Always fails").Handle(func(*web.Request, action.Input) (action.Result, error) {
			return action.Result{}, errors.New("boom")
		}),
	}
}

func (Companies) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("city").Options([]string{"Ankara", "İzmir", "Bursa"}),
		filter.Boolean("published").Labels("Live", "Draft"),
		filter.BelongsTo("category_id", "categories"),
		filter.DateRange("created_at"),
	}
}

func createCompanies(ctx context.Context) error {
	err := schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "companies", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("category_id").Nullable()
		table.String("name")
		table.String("city")
		table.String("contact_email").Nullable()
		table.String("owner_password")
		table.String("api_token")
		table.Boolean("published")
		table.Date("founded_on").Nullable()
		table.String("logo").Nullable()
		table.String("brochure").Nullable()
		table.String("tags").Nullable()
		table.String("slug").Nullable()
		table.String("color").Nullable()
		table.String("tier").Nullable()
		table.Text("notes").Nullable()
		table.SoftDeletes()
		table.Timestamps()
	})
}

var allow = func(*web.Request) error { return nil }

func newApp(t testing.TB, canAccess func(*web.Request) error, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "ADMIN_BRAND": "Directory"}),
		laraveltest.FakeDisk("public"),
		resetIDs, laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = canAccess
			c.Resources = []admin.Resource{Companies{}, Categories{}}
		})},
	}, with...)
}

// seed creates n companies and returns their IDs in order. Tests use
// these IDs, not 1, 2...: on PostgreSQL and MySQL the IDs keep counting
// from one test to the next.
func seed(t *testing.T, client *laraveltest.Client, n int) []int64 {
	t.Helper()
	ids := make([]int64, 0, n)
	cities := []string{"Ankara", "İzmir", "Bursa"}
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for i := range n {
		c := Company{
			Name:      fmt.Sprintf("Company %02d", i+1),
			City:      cities[i%len(cities)],
			Secret:    "tok_secret",
			Published: i%2 == 0,
			// Whole-minute steps: SQLite keeps timestamps as text, so rows
			// created within one second can sort out of order.
			CreatedAt: start.Add(time.Duration(i) * time.Minute),
		}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	return ids
}

func TestPanelIsLockedWithoutCanAccess(t *testing.T) {
	client := newApp(t, nil)

	// A guest is sent to sign in; the API answers 401.
	client.Get("/admin").AssertRedirect("/admin/login?next=%2Fadmin")
	client.GetJSON("/admin/api/schema").AssertUnauthorized()
}

func TestCanAccessDenies(t *testing.T) {
	client := newApp(t, func(*web.Request) error { return auth.Allow(false) })

	client.GetJSON("/admin/api/r/companies").AssertUnauthorized()
}

func TestShellPage(t *testing.T) {
	client := newApp(t, allow)

	client.Get("/admin").AssertOK().AssertSee(`data-brand="Directory"`).AssertSee("/admin/_assets/app.js?v=")
	client.Get("/admin/r/companies?page=2").AssertOK()
	client.Get("/admin/_assets/app.js").AssertOK()
}

func TestSchema(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("brand", "Directory").
		AssertJSONPath("resources.0.slug", "companies").
		AssertJSONPath("resources.0.searchable", true).
		AssertJSONPath("resources.0.table.0.label", "Name").
		AssertJSONPath("resources.0.table.2.map.true", "Live")
}

func TestListPaginatesAndSorts(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 30)

	client.GetJSON("/admin/api/r/companies").AssertOK().
		AssertJSONCount("data", 25).
		AssertJSONPath("total", 30).
		AssertJSONPath("last_page", 2).
		AssertJSONPath("sort", "name").
		AssertJSONPath("data.0.name", "Company 01")

	client.GetJSON("/admin/api/r/companies?page=2&per_page=10&sort=-name").AssertOK().
		AssertJSONCount("data", 10).
		AssertJSONPath("data.0.name", "Company 20")
}

// Text sorts ignoring case on every database: SQLite compares bytes, and
// put "CX-5" before "Camry".
func TestListSortsTextIgnoringCase(t *testing.T) {
	client := newApp(t, allow)
	// PostgreSQL sorts by the database's collation, which keeps the
	// column's index; one made with the "C" locale sorts by bytes, as
	// it is meant to.
	if db.From(client.Context()).Dialect() == db.Postgres {
		// libc's "C" and "POSIX", and the builtin provider, sort by bytes;
		// ICU and libc's language locales do not.
		rows, err := db.Select[struct {
			Bytes bool `db:"bytes"`
		}](client.Context(), "select (datlocprovider = 'b' or (datlocprovider = 'c' and datcollate in ('C', 'POSIX'))) as bytes from pg_database where datname = current_database()")
		if err == nil && len(rows) == 1 && rows[0].Bytes {
			t.Skip("this PostgreSQL database sorts by bytes (collation C)")
		}
	}
	for _, name := range []string{"CX-5", "Camry", "beetle"} {
		if err := model.Create(client.Context(), &Company{Name: name, City: "Ankara", Secret: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	client.GetJSON("/admin/api/r/companies?sort=name").AssertOK().
		AssertJSONPath("data.0.name", "beetle").AssertJSONPath("data.1.name", "Camry").AssertJSONPath("data.2.name", "CX-5")
	client.GetJSON("/admin/api/r/companies?sort=-name").AssertOK().AssertJSONPath("data.0.name", "CX-5")
}

func TestListOnlyReturnsTableColumns(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 1)

	client.GetJSON("/admin/api/r/companies").AssertOK().
		AssertJSONPath("data.0", map[string]any{"id": 1, "name": "Company 01", "city": "Ankara", "published": true, "category_id": nil, "logo": nil})
}

func TestListSearch(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 30)

	client.GetJSON("/admin/api/r/companies?search=company%2012").AssertOK().
		AssertJSONPath("total", 1).
		AssertJSONPath("data.0.name", "Company 12")

	// city is not searchable, so this finds nothing.
	client.GetJSON("/admin/api/r/companies?search=Ankara").AssertOK().AssertJSONPath("total", 0)
}

func TestListSearchTakesWildcardsLiterally(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 30)

	// As LIKE wildcards, "_" would match the space in "Company 1x" and "%"
	// anything; the user meant the characters themselves.
	client.GetJSON("/admin/api/r/companies?search=company_1").AssertOK().AssertJSONPath("total", 0)
	client.GetJSON("/admin/api/r/companies?search=company%25").AssertOK().AssertJSONPath("total", 0)
	client.GetJSON("/admin/api/r/companies?search=y%200").AssertOK().AssertJSONPath("total", 9)
}

func TestListSearchFoldsUnicodeCase(t *testing.T) {
	client := newApp(t, allow)
	for _, name := range []string{"Ärger Öl", "Über Café", "Soğuk Çay", "ÉK Σς", "Ä%_!*?[]^-", "ÄXX!*?[]^-", "Ö%_!*?[]^-"} {
		c := Company{Name: name, City: "Ankara", Secret: "tok", Published: true, CreatedAt: time.Now().UTC()}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}

	// SQLite's LIKE folds English letters only, and so does a PostgreSQL
	// created with the C locale; these must match there too.
	for _, q := range []struct{ term, want string }{
		{"ärger", "Ärger Öl"},
		{"über", "Über Café"},
		{"soğuk", "Soğuk Çay"},
		{"SOĞUK", "Soğuk Çay"},
	} {
		client.GetJSON("/admin/api/r/companies?search="+url.QueryEscape(q.term)).AssertOK().
			AssertJSONPath("total", 1).
			AssertJSONPath("data.0.name", q.want)
	}
	if db.From(client.Context()).Dialect() == db.SQLite {
		client.GetJSON("/admin/api/r/companies?search="+url.QueryEscape("ék σσ")).AssertOK().
			AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "ÉK Σς")
		client.GetJSON("/admin/api/r/companies?search="+url.QueryEscape("ä%_!*?[]^-")).AssertOK().
			AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "Ä%_!*?[]^-")
	}
}

// i and İ are one letter in two cases, as are ı and I, and in English i and
// I. No database pairs them all by itself. ı and i are two letters.
func TestListSearchKnowsTheFourLettersI(t *testing.T) {
	client := newApp(t, allow)
	for _, name := range []string{"İstanbul Info", "ISPARTA", "Işık Çay", "kır", "kir", "INFO"} {
		c := Company{Name: name, City: "Ankara", Secret: "tok", Published: true, CreatedAt: time.Now().UTC()}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	for term, want := range map[string][]string{
		"istanbul": {"İstanbul Info"},
		"İSTANBUL": {"İstanbul Info"},
		"ISTANBUL": {"İstanbul Info"},
		"info":     {"INFO", "İstanbul Info"},
		"ıspar":    {"ISPARTA"},
		"ışık":     {"Işık Çay"},
		"IŞIK ÇAY": {"Işık Çay"},
		"kır":      {"kır"},
		"kir":      {"kir"},
		"KIR":      {"kir", "kır"},
		"KİR":      {"kir"},
		"İNFO":     {"INFO", "İstanbul Info"},
		"i.fo":     nil,
	} {
		var page struct {
			Data []struct{ Name string }
		}
		body := client.GetJSON("/admin/api/r/companies?search=" + url.QueryEscape(term)).AssertOK().Body
		if err := json.Unmarshal([]byte(body), &page); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range page.Data {
			got = append(got, row.Name)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("a search for %q found %q, want %q", term, got, want)
		}
	}
}

func TestListIgnoresUnsortableColumns(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 3)

	// published is not sortable and api_token is not a column; both leave the
	// list in its default sort and never reach SQL.
	for _, sort := range []string{"published", "-api_token", "name;drop table companies"} {
		client.GetJSON("/admin/api/r/companies?sort="+url.QueryEscape(sort)).AssertOK().AssertJSONPath("sort", "name")
	}
}

func TestDashboard(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 7)

	client.GetJSON("/admin/api/dashboard").AssertOK().
		AssertJSONPath("resources.0.slug", "companies").
		AssertJSONPath("resources.0.total", 7).
		AssertJSONCount("resources.0.recent", 5).
		// Newest first, whatever the resource's default sort.
		AssertJSONPath("resources.0.recent.0.name", "Company 07").
		AssertJSONPath("resources.0.recent.4.name", "Company 03").
		AssertJSONPath("resources.1.total", 0)

	newApp(t, nil).GetJSON("/admin/api/dashboard").AssertUnauthorized()
}

// The latest records are the last ones added, found by the integer key,
// whose index serves the order: a created_at set by hand (an import) does
// not move a record, and a large table is not sorted by an unindexed
// column.
func TestDashboardFindsLatestByKey(t *testing.T) {
	client := newApp(t, allow)
	ids := seed(t, client, 6)
	// The newest record carries the oldest date.
	if _, err := db.Table("companies").WhereEq("id", ids[5]).Update(client.Context(), db.Values{"created_at": time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/admin/api/dashboard").AssertOK().
		AssertJSONPath("resources.0.recent.0.name", "Company 06").
		AssertJSONPath("resources.0.recent.4.name", "Company 02")
}

// The menu's badges ask for totals on every page, so the answer carries
// counts and no rows: a dashboard's latest records sort a whole table that
// may have no index for it.
func TestTotals(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 7)

	client.GetJSON("/admin/api/totals").AssertOK().
		AssertJSONPath("resources.0.slug", "companies").
		AssertJSONPath("resources.0.total", 7).
		AssertJSONMissingPath("resources.0.recent").
		AssertJSONPath("resources.1.total", 0)

	newApp(t, nil).GetJSON("/admin/api/totals").AssertUnauthorized()
}

func TestUnknownResource(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/r/nope").AssertNotFound()
}
