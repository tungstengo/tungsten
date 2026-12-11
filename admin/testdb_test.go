package admin_test

import (
	"os"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
)

// The suite runs on SQLite in memory, or on the database
// ADMIN_TEST_DATABASE_URL names, as CI does for PostgreSQL and MySQL:
//
//	ADMIN_TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1/admin go test ./...
var testDrivers = []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}

func testDatabaseURL() string {
	if url := os.Getenv("ADMIN_TEST_DATABASE_URL"); url != "" {
		return url
	}
	return "sqlite::memory:"
}
