package admin_test

import (
	"net/http"
	"testing"
	"time"
)

// Exports, import checks and dashboards have a rate per user and address:
// the next one past it waits for the minute to turn, and another address
// is not held back.
func TestHeavyReadsAreRateLimited(t *testing.T) {
	client := newApp(t, allow).Freeze()
	seed(t, client, 2)

	for range 10 {
		client.Get("/admin/api/r/companies/export").AssertOK()
	}
	client.Get("/admin/api/r/companies/export").AssertTooManyRequests()
	client.WithIP("198.51.100.4").Get("/admin/api/r/companies/export").AssertOK()

	for range 60 {
		client.GetJSON("/admin/api/dashboard").AssertOK()
	}
	client.GetJSON("/admin/api/dashboard").AssertTooManyRequests()
	// Widgets share the dashboard's count.
	client.GetJSON("/admin/api/widgets").AssertTooManyRequests()

	file := "name,city\nAda,Ankara\n"
	// An import counts whatever it answers.
	for range 10 {
		if res := client.Upload("/admin/api/r/companies/import?dry_run=1", nil, csvFile(file)); res.Status == http.StatusTooManyRequests {
			t.Fatal("an import was refused before its tenth")
		}
	}
	client.Upload("/admin/api/r/companies/import?dry_run=1", nil, csvFile(file)).AssertTooManyRequests()

	client.Travel(time.Minute)
	client.Get("/admin/api/r/companies/export").AssertOK()
	client.GetJSON("/admin/api/dashboard").AssertOK()
}
