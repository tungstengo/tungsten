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

// ILike returns a raw condition and its bound arguments, for WhereRaw or
// OrWhereRaw, that column matches pattern ignoring case, in any language: a
// database's own ignoring of case misses some letters (see needsLetters), so
// a pattern with one of them names its cases itself. Text in pattern goes through EscapeLike; only the % and _ meant as
// wildcards are left bare. column is a name the caller has checked against
// the model ("name" or "companies.name").
func ILike(ctx context.Context, column, pattern string) (string, []any) {
	return iLikeExpr(ctx, quote(db.From(ctx).Dialect(), column), pattern)
}

// iLikeExpr is ILike for a SQL expression already quoted or built by the
// caller (a column name or json_extract(...)).
func iLikeExpr(ctx context.Context, expr, pattern string) (string, []any) {
	dialect := db.From(ctx).Dialect()
	tail := " escape '" + likeEscape + "'"
	switch dialect {
	case db.Postgres:
		// Close to ilike in speed, served by a trigram index as it is, and
		// the same whatever locale the database was created with.
		if needsLetters(pattern) {
			if re, ok := foldRegex(pattern); ok {
				return "(" + expr + ")::text ~ ?", []any{re}
			}
		}
		return "(" + expr + ")::text ilike ?" + tail, []any{pattern}
	case db.MySQL, db.MariaDB:
		sql := "lower(" + expr + ") like lower(?)" + tail
		// These pair every letter but ı and I, and find é for e too, so the
		// expression is added to their own search, and only for those two: it
		// costs about as much again.
		if strings.ContainsAny(pattern, "ıI") {
			if re, ok := foldRegex(pattern); ok {
				return "(" + sql + " or convert(" + expr + " using utf8mb4) regexp ?)", []any{pattern, "(?-i)" + re}
			}
		}
		return sql, []any{pattern}
	case db.SQLite:
		if prefilter, glob, ok := sqliteFoldPatterns(pattern); ok {
			return "(" + expr + " like ?" + tail + " and " + expr + " glob ?)", []any{prefilter, glob}
		}
		fallthrough
	default:
		return expr + " like ?" + tail, []any{pattern}
	}
}

// Contains is ILike for "column holds term somewhere".
func Contains(ctx context.Context, column, term string) (string, []any) {
	return ILike(ctx, column, "%"+EscapeLike(searchText(term))+"%")
}

// MatchOrder is a raw order for a grouped query, and its bound arguments:
// the groups whose column is term come first, then those that start with
// it, then the rest.
func MatchOrder(ctx context.Context, column, term string) (string, []any) {
	term = searchText(term)
	col := quote(db.From(ctx).Dialect(), column)
	return "min(case when " + col + " = ? then 0 when " + col + " like ? escape '" + likeEscape + "' then 1 else 2 end)", []any{term, EscapeLike(term) + "%"}
}

// maxSearch is how many characters of a search are looked for: more than
// anyone types, and far below the 50,000 bytes at which SQLite refuses a
// pattern. A longer one is cut, so it finds what starts the same.
const maxSearch = 200

// searchText is term, safe to bind and no longer than maxSearch.
func searchText(term string) string {
	term = CleanText(term)
	n := 0
	for i := range term {
		if n == maxSearch {
			return term[:i]
		}
		n++
	}
	return term
}

// ContainsTranslated is Contains for a Translatable column: it matches the
// text of each content language, not the JSON keys or punctuation around
// them. A value stored as plain text (before the field was Translatable)
// still matches as a whole. locales are Config.ContentLocales; with none, this is
// Contains.
func ContainsTranslated(ctx context.Context, column, term string, locales []string) (string, []any) {
	pattern := "%" + EscapeLike(searchText(term)) + "%"
	if len(locales) == 0 {
		return ILike(ctx, column, pattern)
	}
	dialect := db.From(ctx).Dialect()
	left := quote(dialect, column)
	var parts []string
	var args []any
	for _, locale := range locales {
		sql, arg := iLikeExpr(ctx, jsonString(dialect, left, locale), pattern)
		parts = append(parts, sql)
		args = append(args, arg...)
	}
	// Plain text kept before the field was Translatable: search the column
	// as a whole when it is not a JSON object.
	plain, arg := iLikeExpr(ctx, left, pattern)
	parts = append(parts, "(not ("+isJSONObject(dialect, left)+") and "+plain+")")
	args = append(args, arg...)
	return "(" + strings.Join(parts, " or ") + ")", args
}

// jsonString is the SQL expression for the string at locale in a JSON
// object stored in left (a quoted column). Missing keys and non-objects
// are empty. The CASE keeps json_extract off plain text rows: SQLite
// errors if it runs on a value that is not JSON.
func jsonString(dialect db.Dialect, left, locale string) string {
	var extract string
	switch dialect {
	case db.Postgres:
		extract = "(" + left + ")::jsonb ->> " + sqlString(locale)
	case db.MySQL, db.MariaDB:
		extract = "json_unquote(json_extract(" + left + ", " + jsonPath(locale) + "))"
	default:
		extract = "json_extract(" + left + ", " + jsonPath(locale) + ")"
	}
	return "case when " + isJSONObject(dialect, left) + " then coalesce(" + extract + ", '') else '' end"
}

// isJSONObject is true when left holds a JSON object (a Translatable value).
func isJSONObject(dialect db.Dialect, left string) string {
	switch dialect {
	case db.Postgres:
		// ::jsonb and jsonb_typeof throw on non-JSON. PostgreSQL does not
		// guarantee AND evaluation order, and text that starts with "{"
		// may still be invalid JSON (e.g. "{draft} notes"). CASE plus
		// pg_input_is_valid (PostgreSQL 16+) keeps the cast off that text.
		// It takes text only, so a json or jsonb column is cast to it.
		return "(case when pg_input_is_valid((" + left + ")::text, 'jsonb') then jsonb_typeof((" + left + ")::jsonb) = 'object' else false end)"
	case db.MySQL, db.MariaDB:
		return "(json_valid(" + left + ") and json_type(" + left + ") = 'OBJECT')"
	default:
		return "(json_valid(" + left + ") and json_type(" + left + ") = 'object')"
	}
}

func jsonPath(locale string) string {
	// Quoted key form works for simple codes ("en") and tagged ones ("zh-CN").
	return sqlString("$.\"" + strings.ReplaceAll(locale, "\"", "\\\"") + "\"")
}

func sqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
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
