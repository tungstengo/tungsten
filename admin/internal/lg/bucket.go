package lg

import (
	"context"
	"fmt"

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
	col := Quote(ctx, column)
	switch db.From(ctx).Dialect() {
	case db.Postgres:
		local := fmt.Sprintf("(%s + interval '%d minutes')", col, offsetMinutes)
		switch unit {
		case "month":
			return "to_char(" + local + ", 'YYYY-MM')"
		case "week":
			return "to_char(date_trunc('week', " + local + "), 'YYYY-MM-DD')"
		}
		return "to_char(" + local + ", 'YYYY-MM-DD')"
	case db.MySQL, db.MariaDB:
		local := fmt.Sprintf("DATE_ADD(%s, INTERVAL %d MINUTE)", col, offsetMinutes)
		switch unit {
		case "month":
			return "DATE_FORMAT(" + local + ", '%Y-%m')"
		case "week":
			return "DATE_FORMAT(DATE_SUB(" + local + ", INTERVAL WEEKDAY(" + local + ") DAY), '%Y-%m-%d')"
		}
		return "DATE_FORMAT(" + local + ", '%Y-%m-%d')"
	}
	shift := fmt.Sprintf("'%+d minutes'", offsetMinutes)
	switch unit {
	case "month":
		return "strftime('%Y-%m', " + col + ", " + shift + ")"
	case "week":
		// Back to Monday: SQLite's %w is 0 on Sunday.
		return "date(" + col + ", " + shift + ", '-' || ((strftime('%w', " + col + ", " + shift + ") + 6) % 7) || ' days')"
	}
	return "strftime('%Y-%m-%d', " + col + ", " + shift + ")"
}
