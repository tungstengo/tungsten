package admin_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// A database that keeps any bytes as a text, as SQLite does, may hold what
// no JSON can: a visitor typed it into a form of the app. Every answer that
// names such a record keeps it, with a sign in place of the bytes; none of
// them fails, which took the whole list from everyone.
func TestBytesThatAreNotTextTakeNothingAway(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess, c.ActivityLog = allow, true
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Plugins = []admin.Plugin{reader{}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)

	category := Category{Name: "Fish\xff"}
	err := model.Create(client.Context(), &category)
	if !strings.HasPrefix(testDatabaseURL(), "sqlite") {
		if err == nil {
			t.Error("this database takes such bytes: the changelog says that only SQLite does")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	email := "o\xfe@example.com"
	company := Company{Name: "Harbour\xff Market", City: "Rize", ContactEmail: &email, CategoryID: &category.ID, Password: "x", Secret: "x"}
	if err := model.Create(client.Context(), &company); err != nil {
		t.Fatal(err)
	}
	id := company.ID
	// The log keeps the record's name.
	client.PatchJSON(recordURL("companies", id), map[string]any{"city": "Bursa"}).AssertOK()

	for path, want := range map[string]string{
		"/admin/api/r/companies":                          "Harbour\uFFFD Market",
		"/admin/api/r/companies?sort=-name&search=Market": "Fish\uFFFD",
		recordURL("companies", id):                        "o\uFFFD@example.com",
		fmt.Sprintf("/admin/api/view/companies/%d", id):   "Harbour\uFFFD Market",
		"/admin/api/r/companies/options/category_id":      "Fish\uFFFD",
		"/admin/api/search?q=Market":                      "Harbour\uFFFD Market",
		"/admin/api/dashboard":                            "Harbour\uFFFD Market",
		"/admin/api/activity":                             "Harbour\uFFFD Market",
		"/admin/plugins/reader/rows":                      `["Harbour� Market","Harbour� Market","Fish�","Fish�"]`,
		"/admin/plugins/reader/totals":                    "Harbour\uFFFD Market",
	} {
		res := client.GetJSON(path)
		if res.Status != http.StatusOK || !strings.Contains(res.Body, want) {
			t.Errorf("%s: %d without %q: %s", path, res.Status, want, res.Body)
		}
	}
	if page := client.Get("/admin/r/companies").AssertOK().Body; !strings.Contains(page, "Harbour\uFFFD Market") {
		t.Error("the page does not hold its list")
	}
}

// reader is a plugin that answers with the companies it reads, as the
// framework encodes them.
type reader struct{}

func (reader) Name() string { return "reader" }
func (reader) Register(r *admin.Registry) error {
	r.Routes(func(route *routing.Router) {
		route.Get("/rows", func(r *web.Request) *web.Response {
			set, err := admin.Rows(r, "companies", admin.RowsQuery{Columns: []string{"name", "category_id"}, Text: true})
			if err != nil {
				return web.Fail(err)
			}
			said := []any{set.Data[0]["name"], set.Text[0]["name"], set.Text[0]["category_id"]}
			for _, label := range set.Labels["category_id"] {
				said = append(said, label)
			}
			return web.JSON(said)
		})
		route.Get("/totals", func(r *web.Request) *web.Response {
			set, err := admin.Totals(r, "companies", admin.TotalsQuery{By: "name"})
			if err != nil {
				return web.Fail(err)
			}
			return web.JSON(set)
		})
	})
	return nil
}

// ownedCompany knows which of its relationships were loaded.
type ownedCompany struct {
	model.Model
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	CategoryID *int64    `json:"category_id"`
	Category   *Category `json:"category,omitzero" model:"belongs_to"`
}

func (ownedCompany) TableName() string { return "companies" }

// An answer is what the framework would have made of it: a relationship that
// was loaded and is empty is null, not left out.
func TestAnAnswerIsEncodedAsTheFrameworkDoes(t *testing.T) {
	client := newApp(t, allow)
	id := seed(t, client, 1)[0]
	if _, err := db.Table("companies").Update(client.Context(), db.Values{"category_id": nil}); err != nil {
		t.Fatal(err)
	}
	c, err := model.Query[ownedCompany]().With("category").WhereEq("id", id).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := string(web.JSON([]any{c}).Body)
	if got := string(lg.JSON([]any{c}).Body); got != want || !strings.Contains(got, `"category":null`) {
		t.Errorf("lg.JSON: %s\nweb.JSON: %s", got, want)
	}
}

// The panel answers through lg.JSON everywhere: web.JSON refuses what a
// database may hold.
func TestEveryAnswerTakesWhatADatabaseHolds(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 50 {
		t.Fatal(len(files), err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if strings.Contains(line, "web.JSON(") || strings.Contains(line, "web.Created(") {
				t.Errorf("%s:%d answers with web.JSON or web.Created: use lg.JSON", path, i+1)
			}
		}
	}
}
