package admin_test

import (
	"testing"
	"time"

	"go.laravel.com/model"
)

// A row written outside the panel after its count was remembered (a log
// written as the app runs) shows at once, and the total says so too: the
// list never reads "1 record" over two rows.
func TestTheListCountsWhatItShows(t *testing.T) {
	client := newApp(t, allow)
	add := func(name string) {
		t.Helper()
		c := Company{Name: name, City: "Ankara", Secret: "tok", Published: true, CreatedAt: time.Now().UTC()}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	add("First")
	client.GetJSON("/admin/api/r/companies").AssertOK().AssertJSONPath("total", 1)

	add("Second")
	client.GetJSON("/admin/api/r/companies").AssertOK().
		AssertJSONCount("data", 2).
		AssertJSONPath("total", 2).
		AssertJSONPath("last_page", 1)
}
