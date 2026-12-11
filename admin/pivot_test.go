package admin_test

import (
	"context"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type Feature struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Secret    bool      `json:"secret"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Features hides secret features from everyone, so links to them must
// survive a save that cannot see them.
type Features struct{ admin.Base[Feature] }

func (Features) Meta() admin.Meta { return admin.Meta{Slug: "features"} }

func (Features) Table() []column.Column { return []column.Column{column.Text("name")} }

func (Features) Query(_ *web.Request, q *model.Builder[Feature]) *model.Builder[Feature] {
	return q.WhereEq("secret", false)
}

// ManyCompanies links companies to features through company_feature.
type ManyCompanies struct{ admin.Base[Company] }

func (ManyCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies"} }

func (ManyCompanies) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.BelongsToMany("features", "features").Through("company_feature", "company_id", "feature_id"),
	}
}

func (ManyCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name").Required(),
		field.Text("city"),
		field.BelongsToMany("features", "features").Through("company_feature", "company_id", "feature_id"),
	}
}

func createFeatures(ctx context.Context) error {
	if err := createCompanies(ctx); err != nil {
		return err
	}
	err := schema.Create(ctx, "features", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Boolean("secret")
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "company_feature", func(table *schema.Blueprint) {
		table.ForeignID("company_id")
		table.ForeignID("feature_id")
	})
}

func newManyApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_features", Run: createFeatures}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{ManyCompanies{}, Features{}}
			c.ActivityLog = true
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)

	ctx := client.Context()
	for _, f := range []Feature{{Name: "Wi-Fi"}, {Name: "Otopark"}, {Name: "Gizli", Secret: true}} {
		if err := model.Create(ctx, &f); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func TestBelongsToManySavesLinks(t *testing.T) {
	client := newManyApp(t)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "İzmir", "features": []any{1, "2", 1}}).
		AssertCreated().AssertJSONPath("id", 1)
	client.AssertDatabaseHas("company_feature", db.Values{"company_id": 1, "feature_id": 1})
	client.AssertDatabaseHas("company_feature", db.Values{"company_id": 1, "feature_id": 2})
	client.AssertDatabaseCount("company_feature", 2)

	client.GetJSON("/admin/api/r/companies/1").AssertOK().
		AssertJSONPath("data.features", []any{float64(2), float64(1)}). // by label
		AssertJSONPath("choices.features.1.label", "Wi-Fi")

	client.GetJSON("/admin/api/r/companies").AssertOK().
		AssertJSONPath("data.0.features", []any{"1", "2"}).
		AssertJSONPath("labels.features.2", "Otopark")

	// Editing replaces the links; a field left out keeps them.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"features": []any{2}}).AssertOK()
	client.AssertDatabaseCount("company_feature", 1)
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Ada 2"}).AssertOK()
	client.AssertDatabaseHas("company_feature", db.Values{"company_id": 1, "feature_id": 2})

	client.GetJSON("/admin/api/activity?resource=companies&record=1").AssertOK().
		AssertJSONPath("data.1.changes.features.from", "Otopark, Wi-Fi").
		AssertJSONPath("data.1.changes.features.to", "Otopark")
}

func TestBelongsToManyRejectsHiddenAndUnknownRows(t *testing.T) {
	client := newManyApp(t)

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "features": []any{3}}).
		AssertUnprocessable().AssertJSONPath("errors.features.0.rule", "exists")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "features": []any{99}}).
		AssertUnprocessable().AssertJSONPath("errors.features.0.rule", "exists")
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "features": "1"}).
		AssertUnprocessable().AssertJSONPath("errors.features.0.rule", "exists")
	client.AssertDatabaseCount("companies", 0)
}

func TestBelongsToManyKeepsLinksTheUserCannotSee(t *testing.T) {
	client := newManyApp(t)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "features": []any{1}}).AssertCreated()
	if err := db.Table("company_feature").Insert(client.Context(), db.Values{"company_id": 1, "feature_id": 3}); err != nil {
		t.Fatal(err)
	}

	// The secret link is neither shown nor removed by a save without it.
	client.GetJSON("/admin/api/r/companies/1").AssertJSONPath("data.features", []any{float64(1)})
	client.GetJSON("/admin/api/r/companies").AssertJSONPath("data.0.features", []any{"1"})
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"features": []any{}}).AssertOK()
	client.AssertDatabaseHas("company_feature", db.Values{"company_id": 1, "feature_id": 3})
	client.AssertDatabaseMissing("company_feature", db.Values{"company_id": 1, "feature_id": 1})
}

func TestBelongsToManyDeleteAndExport(t *testing.T) {
	client := newManyApp(t)
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "features": []any{1, 2}}).AssertCreated()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Bora", "features": []any{2}}).AssertCreated()

	csv := client.Get("/admin/api/r/companies/export").AssertOK().Body
	if !strings.Contains(csv, `Ada,"Wi-Fi, Otopark"`) && !strings.Contains(csv, `Ada,"Otopark, Wi-Fi"`) {
		t.Fatalf("export lacks the features of Ada:\n%s", csv)
	}

	client.DeleteJSON("/admin/api/r/companies/1").AssertSuccessful()
	client.AssertDatabaseMissing("company_feature", db.Values{"company_id": 1})
	client.AssertDatabaseCount("company_feature", 1)
}

func TestBelongsToManyNeedsThrough(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.Resources = []admin.Resource{noPivot{}, Features{}}
		})},
	})
	if err == nil || !strings.Contains(err.Error(), "Through") {
		t.Fatalf("Register error = %v, want one naming Through", err)
	}
}

type noPivot struct{ admin.Base[Company] }

func (noPivot) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (noPivot) Table() []column.Column { return []column.Column{column.Text("name")} }
func (noPivot) Form() []field.Field {
	return []field.Field{field.BelongsToMany("features", "features")}
}
