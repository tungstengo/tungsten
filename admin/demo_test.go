package admin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
)

func TestDemoAccountsShowOnlyWhenSet(t *testing.T) {
	// A real app: no accounts on the sign-in page.
	newApp(t, allow).Get("/admin/login").AssertOK().AssertDontSee("data-demo")

	demo := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: []db.Migration{{Name: "create_companies", Run: createCompanies}},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.DemoAccounts = []admin.DemoAccount{{Label: "Manager", Email: "manager@example.com", Password: "password"}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.RefreshDatabase)
	demo.Get("/admin/login").AssertOK().
		AssertSee(`data-demo="[{&#34;label&#34;:&#34;Manager&#34;,&#34;email&#34;:&#34;manager@example.com&#34;,&#34;password&#34;:&#34;password&#34;}]"`)
}
