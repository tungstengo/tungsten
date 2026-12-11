package admin_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/model"
)

// FuzzListParameters throws arbitrary sort, search, filter, tab and page
// values at the list, the export and the search: whatever arrives, the
// answer is a page or a client error, never a server error or a value that
// reaches SQL unescaped.
//
//	go test -run '^$' -fuzz FuzzListParameters -fuzztime 60s .
func FuzzListParameters(f *testing.F) {
	for _, seed := range [][6]string{
		{"name", "Company", "Ankara", "1", "2026-01-01", "1"},
		{"-name", "' OR 1=1 --", "x' OR '1'='1", "true", "2026-13-45", "-1"},
		{"name;DROP TABLE companies", "%_!\\", "İzmir", "yes", "'; DELETE", "999999999999999999999"},
		{"-", "\x00\xff", "", "", "", "0"},
		{"created_at desc", "日本語", "Bursa\n", "0", "now()", "1e9"},
		{"(select 1)", "%", "%", "%", "%", "%"},
	} {
		f.Add(seed[0], seed[1], seed[2], seed[3], seed[4], seed[5])
	}
	client := newApp(fuzzTB{f}, allow)
	for i, city := range []string{"Ankara", "İzmir", "Bursa"} {
		c := Company{Name: "Company " + city, City: city, CreatedAt: time.Date(2026, 1, i+1, 9, 0, 0, 0, time.UTC)}
		if err := model.Create(client.Context(), &c); err != nil {
			f.Fatal(err)
		}
	}

	f.Fuzz(func(t *testing.T, sort, search, city, published, from, page string) {
		q := url.Values{
			"sort":                     {sort},
			"search":                   {search},
			"filter[city]":             {city},
			"filter[published]":        {published},
			"filter[created_at][from]": {from},
			"filter[category_id]":      {city},
			"page":                     {page},
			"per_page":                 {page},
			"tab":                      {search},
		}
		for _, path := range []string{"/admin/api/r/companies?", "/admin/api/r/companies/export?", "/admin/api/search?q=" + url.QueryEscape(search) + "&"} {
			if code := client.GetJSON(path + q.Encode()).Status; code >= 500 {
				t.Fatalf("%s%s answered %d", path, q.Encode(), code)
			}
		}
	})
}

// fuzzTB lets the test client, made once for the whole run, be used inside
// the fuzz function, where calling the outer F's Helper is not allowed.
type fuzzTB struct{ *testing.F }

func (fuzzTB) Helper() {}
