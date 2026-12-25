package feature_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/tests"
)

// TestTheListWalksAnIndex asks each database how it would read a page of
// the companies list: from an index in the list's order, never by sorting
// the table. CI runs it on SQLite, PostgreSQL and MySQL, which need
// different indexes for it.
func TestTheListWalksAnIndex(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	if _, err := db.Exec(ctx, "insert into categories (id, name) values (1, 'Cafe')"); err != nil {
		t.Fatal(err)
	}
	type company struct {
		CategoryID int
		Name       string
		City       string
		Phone      string
		Published  bool
		MinOrder   int
		CreatedAt  time.Time
	}
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for batch := range 10 {
		rows := make([]company, 0, 500)
		for i := range 500 {
			n := (batch*500 + i) * 7919 % 5000 // every number once, out of order
			rows = append(rows, company{1, fmt.Sprintf("Company %05d", n), "London", "1", true, n, start.Add(time.Duration(n) * time.Minute)})
		}
		if _, err := db.Exec(ctx, "insert into companies (category_id, name, city, phone, published, min_order, created_at) values ?",
			db.Rows(rows, "category_id", "name", "city", "phone", "published", "min_order", "created_at")); err != nil {
			t.Fatal(err)
		}
	}

	dialect := db.From(ctx).Dialect()
	// MySQL's ANALYZE TABLE commits the test's transaction, so its rows
	// would stay for the tests after it: they go as it ends, while its
	// context is still open (a Cleanup would run after it is cancelled).
	if dialect == db.MySQL || dialect == db.MariaDB {
		defer func() {
			for _, sql := range []string{"delete from companies where category_id = 1 and phone = '1'", "delete from categories where id = 1 and name = 'Cafe'"} {
				if _, err := db.Exec(ctx, sql); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	analyze, explain := "analyze", "explain query plan "
	switch dialect {
	case db.Postgres:
		explain = "explain "
	case db.MySQL, db.MariaDB:
		analyze, explain = "analyze table companies", "explain "
	}
	if _, err := db.Exec(ctx, analyze); err != nil {
		t.Fatal(err)
	}

	orders := []string{"created_at desc, id desc", "name asc, id asc", "min_order desc, id desc"}
	if dialect != db.Postgres {
		orders = append(orders, "employees asc, id asc")
	}
	for _, order := range orders {
		got := plan(t, ctx, explain+"select id from companies where deleted_at is null order by "+order+" limit 25")
		for _, sorts := range []string{"temp b-tree", "filesort", "sort key"} {
			if strings.Contains(strings.ToLower(got), sorts) {
				t.Errorf("%s sorts the table for order by %s:\n%s", dialect, order, got)
			}
		}
	}

	// The list's Sum and Avg read every live company: SQLite and MySQL do it
	// in an index that has the columns, not by looking up each row.
	if dialect == db.Postgres {
		return
	}
	got := plan(t, ctx, explain+"select sum(employees), avg(employees), avg(min_order) from companies where deleted_at is null")
	if low := strings.ToLower(got); !strings.Contains(low, "covering index") && !strings.Contains(low, "using index") {
		t.Errorf("%s looks up each company for the list's totals:\n%s", dialect, got)
	}
}

// plan is the database's answer to an EXPLAIN, as text: each database has
// columns of its own.
func plan(t *testing.T, ctx context.Context, sql string) string {
	t.Helper()
	rows, err := db.From(ctx).QueryContext(ctx, sql)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for rows.Next() {
		cells, into := make([]any, len(names)), make([]any, len(names))
		for i := range cells {
			into[i] = &cells[i]
		}
		if err := rows.Scan(into...); err != nil {
			t.Fatal(err)
		}
		for _, c := range cells {
			if b, ok := c.([]byte); ok {
				c = string(b)
			}
			fmt.Fprintf(&out, "%v ", c)
		}
		out.WriteString("\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}
