package lg

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

// Quote quotes a column name for the connection's dialect: "a"."b", or
// `a`.`b` on MySQL.
func Quote(ctx context.Context, column string) string {
	return quote(db.From(ctx).Dialect(), column)
}

// TimeBucket is an SQL expression for the day, week (from Monday) or month
// a stored timestamp falls in, as text ("2026-12-06", "2026-12"), in the
// app's time zone: timestamps are stored in UTC, offsetMinutes moves them
// to local time first.
func TimeBucket(ctx context.Context, column, unit string, offsetMinutes int) string {
	return timeBucket(ctx, column, unit, strconv.Itoa(offsetMinutes))
}

// Shift is a stretch of time in which a zone keeps its offset from UTC: up
// to Until, or from there on when it is zero.
type Shift struct {
	Until   time.Time
	Minutes int
}

// ZonedBucket is TimeBucket, with "year" too, in a zone whose offset
// changes, as with summer time: each time is moved by the offset of its own
// stretch, in one query. shifts are in their order.
func ZonedBucket(ctx context.Context, column, unit string, shifts []Shift) string {
	last := len(shifts) - 1
	if last == 0 {
		return TimeBucket(ctx, column, unit, shifts[0].Minutes)
	}
	col := Quote(ctx, column)
	var minutes strings.Builder
	minutes.WriteString("CASE")
	for _, s := range shifts[:last] {
		// Only a time and a number of ours go into the SQL as text.
		minutes.WriteString(" WHEN " + col + " < '" + s.Until.UTC().Format(time.DateTime) + "' THEN " + strconv.Itoa(s.Minutes))
	}
	minutes.WriteString(" ELSE " + strconv.Itoa(shifts[last].Minutes) + " END")
	return timeBucket(ctx, column, unit, minutes.String())
}

// timeBucket moves column by the number of minutes the SQL in minutes
// gives, and writes the unit it then falls in.
func timeBucket(ctx context.Context, column, unit, minutes string) string {
	col := Quote(ctx, column)
	switch db.From(ctx).Dialect() {
	case db.Postgres:
		local := "(" + col + " + (" + minutes + ") * interval '1 minute')"
		switch unit {
		case "year":
			return "to_char(" + local + ", 'YYYY')"
		case "month":
			return "to_char(" + local + ", 'YYYY-MM')"
		case "week":
			return "to_char(date_trunc('week', " + local + "), 'YYYY-MM-DD')"
		}
		return "to_char(" + local + ", 'YYYY-MM-DD')"
	case db.MySQL, db.MariaDB:
		local := "DATE_ADD(" + col + ", INTERVAL (" + minutes + ") MINUTE)"
		switch unit {
		case "year":
			return "DATE_FORMAT(" + local + ", '%Y')"
		case "month":
			return "DATE_FORMAT(" + local + ", '%Y-%m')"
		case "week":
			return "DATE_FORMAT(DATE_SUB(" + local + ", INTERVAL WEEKDAY(" + local + ") DAY), '%Y-%m-%d')"
		}
		return "DATE_FORMAT(" + local + ", '%Y-%m-%d')"
	}
	shift := "(" + minutes + ") || ' minutes'"
	switch unit {
	case "year":
		return "strftime('%Y', " + col + ", " + shift + ")"
	case "month":
		return "strftime('%Y-%m', " + col + ", " + shift + ")"
	case "week":
		// Back to Monday: SQLite's %w is 0 on Sunday.
		return "date(" + col + ", " + shift + ", '-' || ((strftime('%w', " + col + ", " + shift + ") + 6) % 7) || ' days')"
	}
	return "strftime('%Y-%m-%d', " + col + ", " + shift + ")"
}
