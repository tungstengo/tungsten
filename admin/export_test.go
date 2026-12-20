package admin_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"
)

func TestExportCSV(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 4)
	cat := category(t, client, "Cafe")
	if _, err := model.Query[Company]().WhereEq("name", "Company 01").Update(client.Context(), map[string]any{"category_id": cat}); err != nil {
		t.Fatal(err)
	}

	res := client.Get("/admin/api/r/companies/export?filter[city]=Ankara&sort=-name").AssertOK()
	if got := res.Header.Get("Content-Disposition"); !strings.Contains(got, "companies-") || !strings.Contains(got, ".csv") {
		t.Errorf("Content-Disposition = %q", got)
	}
	want := "\xEF\xBB\xBFName,City,Published,Category\nCompany 04,Ankara,Draft,\nCompany 01,Ankara,Live,Cafe\n"
	if res.Body != want {
		t.Errorf("csv =\n%q\nwant\n%q", res.Body, want)
	}
}

func TestExportNamedColumnsAndFormulaCells(t *testing.T) {
	client := newApp(t, allow)
	if err := model.Create(client.Context(), &Company{Name: "=HYPERLINK(\"x\")", City: "Bursa"}); err != nil {
		t.Fatal(err)
	}

	res := client.Get("/admin/api/r/companies/export?columns=name").AssertOK()
	if want := "\xEF\xBB\xBFName\n\"'=HYPERLINK(\"\"x\"\")\"\n"; res.Body != want {
		t.Errorf("csv = %q, want %q", res.Body, want)
	}
}

func TestExportNeedsAccess(t *testing.T) {
	client := newApp(t, func(*web.Request) error { return auth.Allow(false) })
	client.GetJSON("/admin/api/r/companies/export").AssertUnauthorized()
}

func TestExportWritesTimesInTheViewersZone(t *testing.T) {
	client, owner, _ := newDashboardApp(t)
	ctx := client.Context()
	for _, p := range []Product{
		{Name: "Timed", CreatedAt: time.Date(2026, 6, 1, 10, 30, 0, 0, time.UTC)},
		// A time at midnight UTC is a time too: created_at holds times, so
		// it is written in the viewer's zone, not as a date.
		{Name: "Midnight", CreatedAt: time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)},
	} {
		if err := model.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	body := client.ActingAs(&owner).Get("/admin/api/r/products/export?columns=name,created_at&tz=Europe/Istanbul").AssertOK().Body
	for _, want := range []string{"Timed,2026-06-01 13:30\n", "Midnight,2026-06-02 03:00\n"} {
		if !strings.Contains(body, want) {
			t.Errorf("export lacks %q:\n%s", want, body)
		}
	}
	// A zone it does not know falls back to the app's.
	app := time.Date(2026, 6, 1, 10, 30, 0, 0, time.UTC).In(date.Now(ctx).Location()).Format("2006-01-02 15:04")
	body = client.ActingAs(&owner).Get("/admin/api/r/products/export?columns=name,created_at&tz=Nowhere/Land").AssertOK().Body
	if !strings.Contains(body, "Timed,"+app+"\n") {
		t.Errorf("export with an unknown zone:\n%s", body)
	}
}
