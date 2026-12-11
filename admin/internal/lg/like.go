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
	return ILike(ctx, column, "%"+EscapeLike(CleanText(term))+"%")
}

// CleanText makes text from a request safe to bind on every database: it
// drops NUL bytes and invalid UTF-8, which PostgreSQL refuses in a text
// value.
func CleanText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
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
	q := func(s string) string { return quote(dialect, s) }
	sql := TextID(ctx, idColumn) + " IN (SELECT " + q("g.record_id") + " FROM " + q("admin_taggables") + " " + q("g") +
		" JOIN " + q("admin_tags") + " " + q("t") + " ON " + q("t.id") + " = " + q("g.tag_id") +
		" WHERE " + q("g.resource") + " = ? AND " + q("t.type") + " = ? AND " + q("t.slug") + " = ?)"
	return sql, []any{resource, tagType, slug}
}

// TextID casts column, an id, to text as the panel's link tables keep
// ids, for a subquery's select list.
//
// On MySQL and MariaDB a cast takes the connection's collation, which may
// differ from the link table's, and comparing the two is an error ("Illegal
// mix of collations"). The cast names its collation instead: an explicit
// one wins over the column's, and binary compares digits exactly.
func TextID(ctx context.Context, column string) string {
	dialect := db.From(ctx).Dialect()
	if dialect == db.MySQL || dialect == db.MariaDB {
		return "CAST(" + quote(dialect, column) + " AS CHAR CHARACTER SET utf8mb4) COLLATE utf8mb4_bin"
	}
	return "CAST(" + quote(dialect, column) + " AS TEXT)"
}
