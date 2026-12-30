package admin

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// exportLimit caps one CSV download; past it the file says so on its last
// line instead of silently stopping. The download is streamed, so the cap
// is about the time it takes, not the server's memory.
var exportLimit = 1_000_000 // a test sets it lower

const exportChunk = 1000

// export sends the rows the list would show, every page of them, as CSV:
// same search, filters, sort and parent, and the table's columns in order
// (?columns= narrows them to the ones the user has visible). Relation
// columns hold the related record's label, badges their mapped text. The
// header and those texts are in the user's language.
func (p *Panel) export(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	q, resp := p.listQueryOf(r, res)
	if resp != nil {
		return resp
	}
	if err := res.permits(r, res, OpExport); err != nil {
		return web.Fail(err)
	}

	table := sayAll(r, exportColumns(tableFor(r, res), r.URL.Query().Get("columns")), sayColumn)
	meta := metaFor(r, res)
	// The rows' ids in the list's order, read once; then the rows by id in
	// chunks, each written out as it comes, so neither the server's memory
	// nor a deep OFFSET grows with the table.
	ids, err := res.sortedIDs(r, res, q, table, meta, exportLimit+1)
	if err != nil {
		return failRecord(errors.Join(errors.New("admin: export"), err))
	}

	subs := repeaterFields(res)
	names := columnNames(table)
	translated := translatableNames(formOf(res))
	// Times are written in the zone the list shows them in: the browser's,
	// which the export link names, or else the app's.
	zone := viewerZone(r)
	// Which date columns hold a date without a time is the database's to
	// say: a time at midnight UTC is a time like any other.
	dateOnly, err := lg.DateColumns(r, res.tableName(r))
	if err != nil {
		return web.Fail(err)
	}
	// rows sends every row, in chunks, to write; flush after each chunk.
	rows := func(write func(cells []string, row map[string]any) error, flush func() error) error {
		for start := 0; start < len(ids) && start < exportLimit; start += exportChunk {
			chunk := ids[start:min(start+exportChunk, len(ids), exportLimit)]
			rows, err := res.rowsByID(r, res, chunk, names)
			if err != nil {
				return err
			}
			labels, err := p.relationLabels(r, res, table, rows)
			if err != nil {
				return err
			}
			for _, row := range rows {
				for _, c := range table {
					if c.Type == "date" {
						row[c.Name] = localTime(row[c.Name], zone, dateOnly[c.Name])
					}
				}
				for _, name := range translated {
					if v, ok := row[name]; ok && deref(v) != nil {
						row[name] = Translation(v, p.defaultLocale())
					}
				}
				if err := write(exportRow(table, row, labels, subs, zone), row); err != nil {
					return err
				}
			}
			if err := flush(); err != nil {
				return err
			}
		}
		return nil
	}
	header := make([]string, len(table))
	for i, c := range table {
		header[i] = c.Label
	}
	tooMany := tell(r, "… more than :limit rows; narrow the list to export the rest", "limit", exportLimit)
	base := fmt.Sprintf("%s-%s", res.Meta().Slug, time.Now().Format("2006-01-02"))

	if r.URL.Query().Get("format") == "xlsx" {
		return web.StreamDownload(base+".xlsx", func(out io.Writer) error {
			sheet := res.Meta().Label
			say(r, &sheet)
			x, err := newXLSX(out, sheet)
			if err != nil {
				return err
			}
			head := make([]xlsxCell, len(header))
			for i, h := range header {
				head[i] = xlsxCell{Text: h, Style: xlsxHeader}
			}
			if err := x.Write(head); err != nil {
				return err
			}
			err = rows(func(cells []string, row map[string]any) error {
				return x.Write(xlsxCells(table, cells, row))
			}, x.Flush)
			if err != nil {
				return err
			}
			if len(ids) > exportLimit {
				if err := x.Write([]xlsxCell{{Text: tooMany}}); err != nil {
					return err
				}
			}
			return x.Close()
		}).WithHeader("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet").WithHeader("Cache-Control", "no-store")
	}

	return web.StreamDownload(base+".csv", func(out io.Writer) error {
		if _, err := io.WriteString(out, bom); err != nil { // so Excel reads the file as UTF-8 (ş, ğ, İ...)
			return err
		}
		w := csv.NewWriter(out)
		if err := w.Write(header); err != nil {
			return err
		}
		err := rows(func(cells []string, _ map[string]any) error {
			for i := range cells {
				cells[i] = csvSafe(cells[i])
			}
			return w.Write(cells)
		}, func() error { w.Flush(); return w.Error() })
		if err != nil {
			return err
		}
		if len(ids) > exportLimit {
			_ = w.Write([]string{tooMany})
		}
		w.Flush()
		return w.Error()
		// Named here: on Windows the system's own table calls a .csv Excel's.
	}).WithHeader("Content-Type", "text/csv; charset=utf-8").WithHeader("Cache-Control", "no-store")
}

// xlsxCells types a row for Excel: numbers and amounts as numbers it can
// add up, dates as dates, the rest as the CSV's text.
func xlsxCells(table []def.Column, text []string, row map[string]any) []xlsxCell {
	out := make([]xlsxCell, len(table))
	for i, c := range table {
		out[i] = xlsxCell{Text: text[i]}
		v := deref(row[c.Name])
		if v == nil {
			continue
		}
		switch c.Type {
		case "number":
			if n, err := strconv.ParseFloat(fmt.Sprint(v), 64); err == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
				out[i].Number = &n
			}
		case "money":
			if n, err := strconv.ParseInt(fmt.Sprint(v), 10, 64); err == nil {
				digits := def.MinorDigits(c.Currency)
				amount := float64(n) / math.Pow10(digits)
				out[i] = xlsxCell{Number: &amount, Style: moneyStyle(digits)}
			}
		case "date":
			if d, ok := v.(calendarDate); ok {
				serial := excelDate(time.Time(d))
				out[i] = xlsxCell{Number: &serial, Style: xlsxDate}
			} else if t, ok := v.(time.Time); ok {
				serial := excelDate(t)
				out[i] = xlsxCell{Number: &serial, Style: xlsxDateTime}
			}
		}
	}
	return out
}

// exportColumns drops image columns (a path is no use in a spreadsheet)
// and, when the request names columns, the ones it leaves out.
func exportColumns(table []def.Column, only string) []def.Column {
	var names []string
	if only != "" {
		names = strings.Split(only, ",")
	}
	var out []def.Column
	for _, c := range table {
		if c.Type == "image" || (names != nil && !slices.Contains(names, c.Name)) {
			continue
		}
		if c.Label == "" {
			c.Label = def.Humanize(c.Name)
		}
		out = append(out, c)
	}
	return out
}

// repeaterFields are the sub-fields of the form's Repeaters: a Repeater
// column is written in their order.
func repeaterFields(res Resource) map[string][]field.Field {
	subs := map[string][]field.Field{}
	for _, f := range formOf(res) {
		if fieldDef(f).Type == repeaterType {
			subs[fieldDef(f).Name] = readField(f).Children
		}
	}
	return subs
}

// exportRow writes a row's values as a person reads them. Its times are in
// zone already (localTime), but for those inside a Repeater's items.
func exportRow(table []def.Column, row map[string]any, labels map[string]map[string]string, subs map[string][]field.Field, zone *time.Location) []string {
	out := make([]string, len(table))
	for i, c := range table {
		v := row[c.Name]
		var s string
		switch {
		case v == nil:
		case c.Type == "relation":
			s = labels[c.Name][fmt.Sprint(v)]
			if s == "" {
				s = def.Text(v)
			}
		case c.Type == manyType:
			var names []string
			for _, id := range v.([]string) {
				names = append(names, labels[c.Name][id])
			}
			s = namesText(names)
		case c.Type == mediaType:
			s = mediaNames(v)
		case c.Type == "money":
			s = amountText(v, def.MinorDigits(c.Currency))
		case c.Type == "tags":
			s = namesText(tagValues(v, c.Map))
		case c.Type == "key_value":
			s = keyValueText(v)
		case c.Type == repeaterType:
			s = repeaterText(subs[c.Name], v, zone)
		case c.Type == "rich_text":
			s = plainOf(fmt.Sprint(deref(v)))
		case c.Type == "badge" && c.Map != nil:
			s = c.Map[fmt.Sprint(v)]
			if s == "" {
				s = fmt.Sprint(v)
			}
		default:
			if d, ok := v.(calendarDate); ok {
				s = time.Time(d).Format(time.DateOnly)
			} else if t, ok := v.(time.Time); ok {
				s = momentText(t)
			} else {
				s = def.Text(deref(v))
			}
		}
		out[i] = s
	}
	return out
}

// momentText is a time to the minute, or to the second where it has any. In
// the hour that a clock set back shows twice, the time that an import would
// take for the other one names its offset.
func momentText(t time.Time) string {
	layout := "2006-01-02 15:04"
	if t.Second() != 0 {
		layout = time.DateTime
	}
	s := t.Format(layout)
	if read, err := time.ParseInLocation(layout, s, t.Location()); err == nil && !read.Equal(t.Truncate(time.Second)) {
		return t.Format(time.RFC3339)
	}
	return s
}

// csvSafe stops a spreadsheet from running a cell as a formula: a value a
// user typed like "=HYPERLINK(...)" is kept as text.
//
// Where the comma is the decimal mark, a spreadsheet parts a CSV's cells at
// semicolons, quoted or not, and its rows at the line breaks in them. So what
// follows one of those is a cell of its own there, and is looked at as one.
// An import takes the marks off again (csvPlain).
func csvSafe(s string) string {
	if startsTabbed(s) {
		return "'" + eachCell(s, cellSafe)
	}
	return eachCell(s, cellSafe)
}

// startsTabbed tells whether the first of s that is no space is a tab or a
// carriage return, which some spreadsheets pass over to a formula behind it.
// It looks past quotes, as startsFormula does.
func startsTabbed(s string) bool {
	t := strings.TrimLeft(s, " '")
	return t != "" && (t[0] == '\t' || t[0] == '\r')
}

// csvPlain is the text csvSafe wrote a cell from: a phone number exported as
// '+90 555 is +90 555 again.
func csvPlain(s string) string {
	if plain, marked := strings.CutPrefix(s, "'"); marked && startsTabbed(plain) {
		s = plain
	}
	return eachCell(s, func(cell string) string {
		if plain, marked := strings.CutPrefix(cell, "'"); marked && startsFormula(plain) {
			return plain
		}
		return cell
	})
}

// eachCell is s with each of what a spreadsheet may part it into, at the
// separators and line breaks in it, passed through change.
func eachCell(s string, change func(string) string) string {
	var out strings.Builder
	for {
		i := strings.IndexAny(s, ";\t\r\n")
		if i < 0 {
			out.WriteString(change(s))
			return out.String()
		}
		out.WriteString(change(s[:i]))
		out.WriteByte(s[i])
		s = s[i+1:]
	}
}

// cellSafe is csvSafe for one cell without separators in it. A number such
// as -5 or +3.2 stays a number; anything else a spreadsheet would read as a
// formula does not, even after leading spaces or signs nobody sees.
func cellSafe(s string) string {
	if _, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return s
	}
	if startsFormula(s) {
		return "'" + s
	}
	return s
}

// startsFormula tells whether a spreadsheet may read s as a formula: the
// first of it that shows is one of the signs that start one. It looks past
// quotes: a text such as '-5 is no formula, but gets a mark as well, so that
// csvPlain takes the mark off and leaves the quote somebody typed.
func startsFormula(s string) bool {
	t := strings.TrimLeftFunc(s, func(c rune) bool {
		return c == '\'' || unicode.IsSpace(c) || unicode.IsControl(c) || unicode.Is(unicode.Cf, c)
	})
	// Some spreadsheets read the wide signs as the plain ones.
	return t != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(t)[0])
}

// bom marks the CSV as UTF-8 for spreadsheet apps.
const bom = "\xEF\xBB\xBF"

// namesText writes a list's names as "Wi-Fi, Parking". One with a comma in
// it, or a quote before it, stands in quotes, as a CSV writes a cell:
// "Tea, coffee", Parking. An import parts them again (names).
func namesText(names []string) string {
	parts := make([]string, len(names))
	for i, name := range names {
		if strings.Contains(name, ",") || strings.HasPrefix(name, `"`) {
			name = `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		}
		parts[i] = name
	}
	return strings.Join(parts, ", ")
}

// keyValueText writes a KeyValue column as "Monday: 09–18; Tuesday: 09–18",
// or, where a pair holds one of the marks between them, as the JSON it is
// stored as: an import reads both.
func keyValueText(v any) string {
	raw := fmt.Sprint(deref(v))
	var pairs keyValueList
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		return raw
	}
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		if strings.ContainsAny(p.Key, ";:") || strings.Contains(p.Value, ";") || i == 0 && strings.HasPrefix(p.Key, "[") {
			return raw
		}
		parts[i] = p.Key + ": " + p.Value
	}
	return strings.Join(parts, "; ")
}

// amountText writes minor units as an amount a spreadsheet reads: 1250 as
// "12.50", the currency left to the column's header.
func amountText(v any, digits int) string {
	n, err := strconv.ParseInt(fmt.Sprint(deref(v)), 10, 64)
	if err != nil {
		return fmt.Sprint(deref(v))
	}
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	text := strconv.FormatInt(n, 10)
	if digits == 0 {
		return sign + text
	}
	if len(text) <= digits {
		text = strings.Repeat("0", digits-len(text)+1) + text
	}
	return sign + text[:len(text)-digits] + "." + text[len(text)-digits:]
}

// tagValues reads a Tags column: "a, b" or a CheckboxList's JSON array,
// each value through the column's Map when it has one.
func tagValues(v any, labels map[string]string) []string {
	raw := strings.TrimSpace(fmt.Sprint(deref(v)))
	var list []string
	if !strings.HasPrefix(raw, "[") || json.Unmarshal([]byte(raw), &list) != nil {
		list = nil
		for _, part := range strings.Split(raw, ",") {
			if part = strings.TrimSpace(part); part != "" {
				list = append(list, part)
			}
		}
	}
	for i, item := range list {
		if label, ok := labels[item]; ok {
			list[i] = label
		}
	}
	return list
}

// viewerZone is the time zone an export writes times in and a date filter
// takes its days in: the tz the browser sent ("Europe/Istanbul"), or the
// server's.
func viewerZone(r *web.Request) *time.Location {
	if name := r.URL.Query().Get("tz"); name != "" && len(name) < 64 && !strings.Contains(name, "..") {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return date.Now(r).Location()
}

// calendarDate is a DATE column's value: a day, read as midnight UTC, that
// stays that day in every zone and is written without a time.
type calendarDate time.Time

// localTime is a date column's value as the export writes it: a time in
// zone, or, for a column that holds dates only, the day as it is.
func localTime(v any, zone *time.Location, dateOnly bool) any {
	switch t := deref(v).(type) {
	case time.Time:
		if dateOnly {
			return calendarDate(t.UTC())
		}
		return t.In(zone)
	}
	return v
}
