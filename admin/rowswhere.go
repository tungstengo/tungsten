package admin

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Where.Text: a condition's value as people write it, read by what the
// column holds, the other way around from RowSet.Text.

// uncompared are the column types whose stored value is not what a person
// would write: a list, a page of HTML, files.
var uncompared = []string{"tags", "key_value", repeaterType, "rich_text", mediaType, "image"}

// askedWhere is where for the list's own query, once asked has allowed
// each one's column; table describes the columns, and call names the function
// a plugin called, for the error.
func askedWhere(r *web.Request, res Resource, call string, table []def.Column, where []Where, asked func(use, column string) error) ([]condition, error) {
	bad := func(format string, args ...any) ([]condition, error) { return nil, badQuery(call, format, args...) }
	var out []condition
	for _, w := range where {
		if err := asked("a condition on", w.Column); err != nil {
			return nil, err
		}
		switch w.Op {
		case "=", "!=", ">", ">=", "<", "<=":
		default:
			return bad("unknown operator %q", w.Op)
		}
		if w.Text != "" {
			col := def.Column{Name: w.Column}
			if i := slices.IndexFunc(table, func(c def.Column) bool { return c.Name == w.Column }); i >= 0 {
				col = table[i]
			}
			typed, why, err := typedWhere(r, res, col, w)
			if err != nil {
				return nil, err
			} else if why != "" {
				return bad("%s", why)
			}
			out = append(out, typed...)
			continue
		}
		if w.Value == nil {
			switch w.Op {
			case "=":
				w.Op = "null"
			case "!=":
				w.Op = "not_null"
			default:
				return bad("%s %s needs a value", w.Column, w.Op)
			}
		}
		out = append(out, condition{w.Column, w.Op, w.Value})
	}
	return out, nil
}

// badQuery is ErrBadQuery with what is wrong, from the function a plugin
// called.
func badQuery(call, format string, args ...any) error {
	return fmt.Errorf("admin: %s: %w: %s", call, ErrBadQuery, fmt.Sprintf(format, args...))
}

// typedWhere is the conditions w.Text stands for on col, or why there are
// none. A day or a minute is a span of time, so one may become two.
func typedWhere(r *web.Request, res Resource, col def.Column, w Where) ([]condition, string, error) {
	text := strings.TrimSpace(w.Text)
	one := func(v any) ([]condition, string, error) { return []condition{{w.Column, w.Op, v}}, "", nil }
	bad := func(format string, args ...any) ([]condition, string, error) {
		return nil, w.Column + " " + fmt.Sprintf(format, args...), nil
	}
	if slices.Contains(uncompared, col.Type) || slices.Contains(translatableNames(formOf(res)), w.Column) {
		return bad("cannot be compared with a value, only with none")
	}
	if col.Type == "money" {
		n, ok := parseAmount(text, def.MinorDigits(col.Currency))
		if !ok {
			return bad("holds amounts such as 12.50, not %q", w.Text)
		}
		return one(int64(n))
	}
	if col.Map != nil {
		text = storedFor(col, labelled(r, []def.Column{col})[0], text)
	}

	t, _ := lg.FieldType(res.modelType(), w.Column)
	switch {
	case t == reflect.TypeFor[time.Time]() || t == reflect.TypeFor[date.Date]():
		dateOnly, err := lg.DateColumns(r, res.tableName(r))
		if err != nil {
			return nil, "", err
		}
		zone := viewerZone(r)
		if t == reflect.TypeFor[date.Date]() || dateOnly[w.Column] {
			day, err := time.Parse(time.DateOnly, text)
			switch {
			case err != nil:
				return bad("holds days such as 2026-12-24, not %q", w.Text)
			case t == reflect.TypeFor[date.Date]():
				return one(date.Of(day))
			}
			return one(day)
		}
		from, to, ok := span(text, zone)
		if !ok {
			return bad("holds times such as 2026-12-24 or 2026-12-24 14:30, not %q", w.Text)
		}
		switch w.Op {
		case "=":
			return []condition{{w.Column, ">=", from}, {w.Column, "<", to}}, "", nil
		case ">=", "<":
			return one(from)
		case ">":
			return []condition{{w.Column, ">=", to}}, "", nil
		case "<=":
			return []condition{{w.Column, "<", to}}, "", nil
		}
		return bad("holds times, which take =, >, >=, < and <= but not !=")
	case t == nil:
		return bad("cannot be compared with a value")
	}
	switch t.Kind() {
	case reflect.Bool:
		switch strings.ToLower(text) {
		case "true", "yes", "1":
			return one(true)
		case "false", "no", "0":
			return one(false)
		}
		return bad("is true or false, not %q", w.Text)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil && col.Type == "relation" {
			return bad("takes the id of the record it names, not %q", w.Text)
		} else if err != nil {
			return bad("holds whole numbers, not %q", w.Text)
		}
		return one(n)
	case reflect.Float32, reflect.Float64:
		n, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return bad("holds numbers, not %q", w.Text)
		}
		return one(n)
	case reflect.String:
		// PostgreSQL takes no zero byte in a text, and none can be stored.
		if strings.ContainsRune(text, 0) {
			return bad("holds text without zero bytes")
		}
		return one(text)
	}
	return bad("cannot be compared with a value")
}

// storedFor is the stored value text stands for in a column with a Map: the
// value itself, or the one shown as text, as written or in the user's
// language (said).
func storedFor(col, said def.Column, text string) string {
	if _, ok := col.Map[text]; ok {
		return text
	}
	for _, same := range sameness {
		for _, m := range []map[string]string{col.Map, said.Map} {
			for _, value := range slices.Sorted(maps.Keys(m)) {
				if same(text, m[value]) {
					return value
				}
			}
		}
	}
	return text
}

// span is the time text names, from its start up to the next one: a day in
// zone, a minute or a second.
func span(text string, zone *time.Location) (from, to time.Time, ok bool) {
	if t, err := time.ParseInLocation(time.DateOnly, text, zone); err == nil {
		return t.UTC(), t.AddDate(0, 0, 1).UTC(), true
	}
	for layout, length := range map[string]time.Duration{
		"2006-01-02 15:04": time.Minute, "2006-01-02T15:04": time.Minute, "2006-01-02T15:04Z07:00": time.Minute,
		time.DateTime: time.Second, "2006-01-02T15:04:05": time.Second, time.RFC3339: time.Second,
	} {
		if t, err := time.ParseInLocation(layout, text, zone); err == nil {
			t = t.Truncate(time.Second).UTC()
			return t, t.Add(length), true
		}
	}
	return time.Time{}, time.Time{}, false
}
