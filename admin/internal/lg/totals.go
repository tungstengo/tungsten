package lg

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Total is one figure over a query's rows: Func is "sum" or "avg".
type Total struct {
	Func   string
	Column string
}

// Totals is the query that answers every total in one reading of query's
// rows. The framework's Sum and Avg take a query each, and each of those
// reads all the rows again.
func Totals[T any](ctx context.Context, query *model.Builder[T], totals []Total) (string, []any, error) {
	dialect := db.From(ctx).Dialect()
	table := Table[T](ctx)
	parts := make([]string, 0, len(totals))
	for _, t := range totals {
		name := t.Column
		if table != "" {
			name = table + "." + name
		}
		expr := quote(dialect, name)
		switch t.Func {
		case "sum": // of no rows: 0, as the framework's
			parts = append(parts, "coalesce(sum("+expr+"), 0)")
		case "avg":
			parts = append(parts, "avg("+expr+")")
		default:
			return "", nil, fmt.Errorf("lg: unknown total %q", t.Func)
		}
	}
	return query.Select().SelectRaw(strings.Join(parts, ", ")).ToSQL(ctx)
}

// RunTotals runs what Totals built and returns its n figures, nil for an
// average of no rows.
func RunTotals(ctx context.Context, sql string, args []any, n int) ([]*float64, error) {
	rows, err := db.From(ctx).QueryContext(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	values, into := make([]*float64, n), make([]any, n)
	for i := range values {
		into[i] = &values[i]
	}
	if rows.Next() {
		if err := rows.Scan(into...); err != nil {
			return nil, err
		}
	}
	return values, rows.Err()
}

// Group is one group's figures: its key as text (nil for the rows without
// one), how many rows it has and a figure for each asked, nil where no row
// has a value.
type Group struct {
	Key    *string
	Count  int
	Values []*string
}

// Grouped is the query for figures over the rows of the query sub, which
// has its bindings in it. key is an SQL expression to group by over src, sub's
// name; "" makes one group of all rows. order is "key" or "value" (the first
// figure, or the count without one), "-" before it for descending; rows
// without a key or a value come last either way.
func Grouped(ctx context.Context, sub, key string, totals []Total, order string, limit int) (string, error) {
	dialect := db.From(ctx).Dialect()
	name := func(s string) string { return quote(dialect, s) }
	sql, value := "SELECT ", "g.n"
	if key != "" {
		sql += key + " AS " + name("k") + ", "
	}
	sql += "count(*) AS " + name("n")
	for i, t := range totals {
		expr := t.Func + "(" + name("src."+t.Column) + ")"
		switch t.Func {
		case "sum": // of no values: 0, as Totals has it
			expr = "coalesce(" + expr + ", 0)"
		case "avg", "min", "max":
		default:
			return "", fmt.Errorf("lg: unknown total %q", t.Func)
		}
		sql += ", " + expr + " AS " + name(fmt.Sprintf("v%d", i))
		value = "g.v0"
	}
	sql += " FROM (" + sub + ") " + name("src")
	if key == "" {
		return sql, nil
	}
	// Sorted from outside: the databases differ in what an ORDER BY may say
	// of a grouped expression, and in where one without a value goes.
	by, direction := strings.TrimPrefix(order, "-"), ""
	if by != order {
		direction = " DESC"
	}
	k := name("g.k")
	first := k
	if by == "value" {
		first = name(value)
	}
	return fmt.Sprintf("SELECT * FROM (%s GROUP BY 1) %s ORDER BY %s IS NULL, %s%s, %s LIMIT %d", sql, name("g"), first, first, direction, k, limit), nil
}

// RunGrouped runs what Grouped built, for n figures. Figures are read as
// the database writes them, so that a large sum keeps its last digit.
func RunGrouped(ctx context.Context, sql string, args []any, keyed bool, n int) ([]Group, error) {
	rows, err := db.From(ctx).QueryContext(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Group
	for rows.Next() {
		g := Group{Values: make([]*string, n)}
		var into []any
		if keyed {
			into = append(into, &g.Key)
		}
		into = append(into, &g.Count)
		for i := range g.Values {
			into = append(into, &g.Values[i])
		}
		if err := rows.Scan(into...); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Years are the first and the last year, in UTC, of the times in column over
// the rows of the query sub; none when there is no time.
func Years(ctx context.Context, sub string, args []any, column string) ([]int, error) {
	dialect := db.From(ctx).Dialect()
	name := func(s string) string { return quote(dialect, s) }
	sql := "SELECT " + TimeBucket(ctx, "x.a", "year", 0) + ", " + TimeBucket(ctx, "x.b", "year", 0) +
		" FROM (SELECT min(" + name("src."+column) + ") AS " + name("a") + ", max(" + name("src."+column) + ") AS " + name("b") +
		" FROM (" + sub + ") " + name("src") + ") " + name("x")
	var first, last *string
	if err := db.From(ctx).QueryRowContext(ctx, sql, args...).Scan(&first, &last); err != nil {
		return nil, err
	}
	var out []int
	for _, year := range []*string{first, last} {
		if year == nil {
			continue
		}
		n, err := strconv.Atoi(*year)
		if err != nil {
			return nil, fmt.Errorf("lg: the year of %s: %w", column, err)
		}
		out = append(out, n)
	}
	return out, nil
}

// CountsBeforeLimit reports whether to count a text search's matches before
// reading them, rather than read them up to a limit. PostgreSQL plans a
// repeated query without its search text: it then guesses thousands of
// matches, expects a limit to be met early and gives up its parallel scan,
// 2.5 s where the count and the read without a limit take 0.8 s each.
func CountsBeforeLimit(ctx context.Context) bool {
	return db.From(ctx).Dialect() == db.Postgres
}
