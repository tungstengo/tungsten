package admin_test

import (
	"encoding/json"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/widget"
)

// Office is a company with a region, which the companies table has no
// column for.
type Office struct {
	Company
	Region string `json:"region"`
}

func (Office) TableName() string { return "companies" }

type Offices struct{ admin.Base[Office] }

func (Offices) Meta() admin.Meta       { return admin.Meta{Slug: "offices", Label: "Offices"} }
func (Offices) Table() []column.Column { return []column.Column{column.Text("name")} }

func TestDoctorPassesAMigratedApp(t *testing.T) {
	client := newActivityApp(t)

	client.Command("admin:doctor").AssertSuccessful().
		AssertErrorOutputContains("migrations have run, and its 2 resources match their tables")
}

// A resource whose model keeps what it deletes, but which has no trash,
// removes records for good: the doctor says so, and does not fail the deploy
// of an app that means it.
func TestDoctorWarnsOfAMissingTrash(t *testing.T) {
	warnings := func(resource admin.Resource) []string {
		client := laraveltest.New(t, laravel.Options{
			Drivers:    testDrivers,
			Migrations: testMigrations,
			Packages: []laravel.Package{admin.New(func(c *admin.Config) {
				c.CanAccess = allow
				c.Resources = []admin.Resource{resource, Categories{}}
			})},
		}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
		var report struct {
			Warnings []struct{ Check, Subject string }
		}
		if err := json.Unmarshal([]byte(client.Command("admin:doctor --json").AssertSuccessful().Stdout), &report); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, w := range report.Warnings {
			out = append(out, w.Check+" "+w.Subject)
		}
		return out
	}
	t.Run("without a trash", func(t *testing.T) {
		if got := warnings(Companies{}); !slices.Equal(got, []string{"trash companies"}) {
			t.Errorf("warnings = %v, want the trash of companies alone", got)
		}
	})
	t.Run("with one", func(t *testing.T) {
		if got := warnings(TrashCompanies{}); len(got) != 0 {
			t.Errorf("warnings = %v, want none", got)
		}
	})
}

// A migration recorded as not run, and a column a model has but its table
// lacks, are each named with what to do; the command then fails, so a
// deploy script can stop on it.
func TestDoctorNamesWhatIsMissing(t *testing.T) {
	// No table is changed here: on MySQL a schema change commits the test's
	// transaction and would outlive it. Offices reads companies with a
	// field of its own instead.
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}, Offices{}}
			c.ActivityLog = true
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
	if _, err := db.Table("migrations").WhereEq("migration", admin.ActivityMigration).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.Command("admin:doctor").AssertExitCode(1).
		AssertErrorOutputContains("The migration " + admin.ActivityMigration + " has not run.").
		AssertErrorOutputContains("Office has a field for the column region, which the table companies lacks").
		AssertErrorOutputContains("2 problems found.")

	result := client.Command("admin:doctor --json").AssertExitCode(1)
	var report struct {
		OK       bool `json:"ok"`
		Problems []struct {
			Check, Subject string
		} `json:"problems"`
	}
	if err := json.Unmarshal([]byte(result.Stdout), &report); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, result.Stdout)
	}
	if report.OK || len(report.Problems) != 2 ||
		report.Problems[0].Check != "migration" || report.Problems[0].Subject != admin.ActivityMigration ||
		report.Problems[1].Check != "column" || report.Problems[1].Subject != "offices.region" {
		t.Errorf("report = %+v", report)
	}
}

// A plugin's migration that has not run is named with its plugin.
func TestDoctorNamesThePluginOfAMigration(t *testing.T) {
	client, err := pluginApp(t, allow, blogPlugin{name: "blog", setting: "blog_per_page"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("migrations").WhereEq("migration", "2027_01_01_000000_create_blog_posts_table").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Command("admin:doctor").AssertExitCode(1).
		AssertErrorOutputContains("The migration 2027_01_01_000000_create_blog_posts_table of the plugin blog has not run.").
		AssertErrorOutputContains("1 problem found.")
}

// Linked names tables outside its model: a Unique rule's and a pivot's.
type Linked struct{ admin.Base[Company] }

func (Linked) Meta() admin.Meta { return admin.Meta{Slug: "linked"} }

func (Linked) Table() []column.Column {
	return []column.Column{
		column.Text("name"),
		column.BelongsToMany("features", "features").Through("company_featurez", "company_id", "feature_id"),
	}
}

func (Linked) Form() []field.Field {
	return []field.Field{
		field.Text("name").Unique("companies", "nmae"),
		field.Text("city").Unique("companiez", "city"),
		field.Text("contact_email").Unique("companies", "contact_email"),
	}
}

// A Unique rule or a pivot that names a table or column the database lacks
// fails only on save; the doctor names it before anyone saves.
func TestDoctorChecksUniqueAndPivotTables(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{ManyCompanies{}, Features{}, Linked{}}
			c.Settings = []field.Field{field.Text("code").Unique("settingz", "code")}
			c.Widgets = []widget.Widget{
				widget.TableCount("Fine", "companies"), widget.TableCountPerDay("Fine too", "companies", "created_at", 7),
				widget.TableCount("Ghosts", "ghosts"), widget.TableCountPerDay("Typos", "companies", "craeted_at", 7),
			}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)

	client.Command("admin:doctor").AssertExitCode(1).
		AssertErrorOutputContains(`The field name of "linked" is Unique in the column companies.nmae, which does not exist`).
		AssertErrorOutputContains(`The field city of "linked" is Unique in the table companiez, which does not exist`).
		AssertErrorOutputContains(`The resource "linked" links records through the table company_featurez, which does not exist`).
		AssertErrorOutputContains("The field code of the settings is Unique in the table settingz, which does not exist").
		AssertErrorOutputContains(`The widget "Ghosts" counts by the table ghosts, which does not exist`).
		AssertErrorOutputContains(`The widget "Typos" counts by the column companies.craeted_at, which does not exist`).
		AssertErrorOutputContains("6 problems found.")
}
