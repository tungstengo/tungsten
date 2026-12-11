package lg

import (
	"context"
	"strings"

	"go.laravel.com/db"
)

// Laravel for Go's WhereLike passes the pattern on as written, so a search
// for "50%" or "a_b" would treat % and _ as wildcards. The admin panel
// searches for what the user typed: these helpers build the same
// case-insensitive LIKE with the user's text escaped.

// likeEscape is the escape character; "!" needs no escaping inside a SQL
// string on any dialect (MySQL reads "\" specially).
const likeEscape = "!"

// EscapeLike makes s match itself in a LIKE pattern built by ILike.
func EscapeLike(s string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s)
}

// ILike returns a raw condition and its one argument, for WhereRaw or
// OrWhereRaw, that column matches pattern ignoring case on every dialect.
// Text in pattern goes through EscapeLike; only the % and _ meant as
// wildcards are left bare. column is a name the caller has checked against
// the model ("name" or "companies.name").
func ILike(ctx context.Context, column, pattern string) (string, any) {
	dialect := db.From(ctx).Dialect()
	left := quote(dialect, column)
	tail := " escape '" + likeEscape + "'"
	switch dialect {
	case db.Postgres:
		return left + "::text ilike ?" + tail, pattern
	case db.MySQL, db.MariaDB:
		return "lower(" + left + ") like lower(?)" + tail, pattern
	default:
		return left + " like ?" + tail, pattern
	}
}

// Contains is ILike for "column holds term somewhere".
func Contains(ctx context.Context, column, term string) (string, any) {
	return ILike(ctx, column, "%"+EscapeLike(term)+"%")
}

func quote(dialect db.Dialect, column string) string {
	q := `"`
	if dialect == db.MySQL || dialect == db.MariaDB {
		q = "`"
	}
	parts := strings.Split(column, ".")
	for i, p := range parts {
		parts[i] = q + strings.ReplaceAll(p, q, q+q) + q
	}
	return strings.Join(parts, ".")
}

// TaggedWith is a WHERE condition for rows whose id has the tag slug of the
// type in the panel's tag tables. The link table keeps ids as text, so the
// row's id is cast to text, in the dialect's own spelling.
func TaggedWith(ctx context.Context, idColumn, resource, tagType, slug string) (string, []any) {
	dialect := db.From(ctx).Dialect()
	text := "TEXT"
	if dialect == db.MySQL || dialect == db.MariaDB {
		text = "CHAR"
	}
	q := func(s string) string { return quote(dialect, s) }
	sql := "CAST(" + q(idColumn) + " AS " + text + ") IN (SELECT " + q("g.record_id") + " FROM " + q("admin_taggables") + " " + q("g") +
		" JOIN " + q("admin_tags") + " " + q("t") + " ON " + q("t.id") + " = " + q("g.tag_id") +
		" WHERE " + q("g.resource") + " = ? AND " + q("t.type") + " = ? AND " + q("t.slug") + " = ?)"
	return sql, []any{resource, tagType, slug}
}

// TextIDs is a subquery of the ids of the rows sql selects, cast to text as
// the panel's link tables keep them.
func TextIDs(ctx context.Context, sql string) string {
	dialect := db.From(ctx).Dialect()
	text := "TEXT"
	if dialect == db.MySQL || dialect == db.MariaDB {
		text = "CHAR"
	}
	return "SELECT CAST(" + quote(dialect, "s.id") + " AS " + text + ") FROM (" + sql + ") " + quote(dialect, "s")
}
