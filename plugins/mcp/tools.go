package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// What one call may ask for and be given.
const (
	usualRecords = 25
	maxRecords   = 100
	maxPage      = 1_000_000
	maxWhere     = 20
	maxSearch    = 200
	maxFigures   = 10
	// listed and opened are the longest value, in characters, that
	// list_records and get_record give.
	listed = 200
	opened = 20_000
)

// reader reads the panel's records for one request, as its user. Every
// record goes through admin.Rows and admin.Record, which apply the panel's
// rules; nothing here reads the database itself, or writes.
type reader struct {
	r         *web.Request
	resources []string
}

func (rd reader) addTools(s *mcp.Server) {
	addTool(rd, s, "list_resources", "List resources",
		`The resources this user may read, such as orders or customers, with their columns. `+
			`A column's "values" are what it stores and what that is called; its "resource" is the one its ids belong to. An image is not given, but a condition tells the records without one.`,
		func(noInput) (resourceList, int, error) {
			out := rd.list()
			return out, len(out.Resources), nil
		})
	addTool(rd, s, "list_records", "List records",
		fmt.Sprintf(`Records of one resource, %d at a time or as many as limit says, up to %d. Long values are cut. %s`, usualRecords, maxRecords, dataOnly),
		func(in listInput) (records, int, error) {
			out, err := rd.records(in)
			return out, len(out.Records), err
		})
	addTool(rd, s, "get_record", "Read a record",
		`Everything the panel shows of one record on its page, which may be more than list_records gives. `+dataOnly,
		func(in recordInput) (record, int, error) {
			out, err := rd.record(in)
			return out, 1, err
		})
	addTool(rd, s, "count_records", "Count records",
		`How many records of one resource match, without reading them.`,
		func(in countInput) (count, int, error) {
			out, err := rd.count(in)
			return out, 0, err
		})
	addTool(rd, s, "total_records", "Total records",
		fmt.Sprintf(`Sums, averages, least and most of number and money columns over every record that matches, and how many there are: worked out by the database, so use it instead of adding up records. `+
			`With "by" there is an answer for each value of a column, such as each city, or each month of a column of dates; %d groups at most. Days, weeks, months and years without records are left out. %s`, maxRecords, dataOnly),
		func(in totalInput) (totals, int, error) {
			out, err := rd.totals(in)
			if in.By == "" {
				return out, 0, err
			}
			return out, len(out.Groups), err
		})
}

// addTool adds a tool that answers with run: its answer and how many
// records it gives away. The call is logged with whose key asked, but not
// what was looked for or read.
func addTool[In interface{ resource() string }, Out any](rd reader, s *mcp.Server, name, title, description string, run func(In) (Out, int, error)) {
	closed := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        name,
		Description: description,
		Annotations: &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: &closed},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in In) (_ *mcp.CallToolResult, out Out, err error) {
		var n int
		// The tool runs outside the goroutine Laravel guards: a panic in
		// the app's own Query or Can would stop the whole app.
		defer func() {
			if v := recover(); v != nil {
				rd.r.Report(fmt.Errorf("mcp: %s: %w", name, &web.PanicError{Value: v, Stack: debug.Stack()}))
				err = errFailed
			}
			rd.note(name, in.resource(), n, err)
		}()
		out, n, err = run(in)
		if err != nil {
			err = rd.explain(name, err)
		}
		return nil, out, err
	})
}

// note logs one call: who asked, with which key, and for how much.
func (rd reader) note(tool, resource string, n int, err error) {
	attrs := []any{"tool", tool, "user", auth.ID(rd.r)}
	if key, ok := rd.r.Context().Value(keyInUse{}).(*storedKey); ok {
		attrs = append(attrs, "key", key.ID, "ending", key.Ending)
	}
	// A name the panel does not have is the assistant's text, not ours.
	if slices.Contains(rd.resources, resource) {
		attrs = append(attrs, "resource", resource)
	}
	if err != nil {
		slog.InfoContext(rd.r, "mcp: call refused", attrs...)
		return
	}
	slog.InfoContext(rd.r, "mcp: call", append(attrs, "records", n)...)
}

// The answers to what cannot be read. They tell a user's assistant nothing
// of what is there but hidden from them.
var (
	errFailed     = errors.New("the panel could not answer; its log says why")
	errNoResource = errors.New("no such resource; list_resources names those there are")
	errNoRecord   = errors.New("no such record")
	errDenied     = errors.New("this user may not read it")
)

// explain is err as the assistant may read it. One it cannot act on may
// hold anything, a piece of SQL too, and goes to the app's log instead.
func (rd reader) explain(tool string, err error) error {
	var refused *web.Error
	switch {
	case errors.Is(err, admin.ErrBadQuery):
		_, why, _ := strings.Cut(err.Error(), admin.ErrBadQuery.Error()+": ")
		return errors.New(why)
	case errors.Is(err, admin.ErrNoResource):
		return errNoResource
	case errors.Is(err, admin.ErrNoRecord):
		return errNoRecord
	case errors.As(err, new(*auth.Denial)), errors.As(err, &refused) && refused.Status < 500:
		return errDenied
	}
	rd.r.Report(fmt.Errorf("mcp: %s: %w", tool, err))
	return errFailed
}

// bad refuses what the assistant asked for, in words it can act on.
func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", admin.ErrBadQuery, fmt.Sprintf(format, args...))
}

type resourceList struct {
	TimeZone  string         `json:"time_zone" jsonschema:"the time zone every time is given and read in"`
	Now       string         `json:"now" jsonschema:"the time there now"`
	Resources []resourceInfo `json:"resources"`
}

type resourceInfo struct {
	Resource string       `json:"resource" jsonschema:"the name the other tools take"`
	Label    string       `json:"label"`
	Columns  []columnInfo `json:"columns"`
}

type columnInfo struct {
	Column   string            `json:"column"`
	Label    string            `json:"label,omitempty"`
	Type     string            `json:"type"`
	Currency string            `json:"currency,omitempty"`
	Values   map[string]string `json:"values,omitempty"`
	Resource string            `json:"resource,omitempty"`
}

// about describes a resource the app opened and the user may view. The two
// it may not be are one answer.
func (rd reader) about(slug string) (admin.About, error) {
	if slices.Contains(rd.resources, slug) {
		if about, ok := admin.AboutResource(rd.r, slug); ok {
			return about, nil
		}
	}
	return admin.About{}, admin.ErrNoResource
}

func (rd reader) list() resourceList {
	now := date.Now(rd.r)
	zone := now.Location().String()
	if zone == "Local" {
		zone = "UTC" + now.Format("-07:00")
	}
	out := resourceList{TimeZone: zone, Now: now.Format("Monday 2006-01-02 15:04"), Resources: []resourceInfo{}}
	for _, slug := range rd.resources {
		about, err := rd.about(slug)
		if err != nil {
			continue
		}
		info := resourceInfo{Resource: slug, Label: about.Label, Columns: []columnInfo{}}
		for _, c := range about.Columns {
			column := columnInfo{Column: c.Name, Label: c.Label, Type: c.Type, Currency: c.Currency, Values: c.Values}
			if _, err := rd.about(c.Resource); err == nil {
				column.Resource = c.Resource
			}
			info.Columns = append(info.Columns, column)
		}
		out.Resources = append(out.Resources, info)
	}
	return out
}

type noInput struct{}

func (noInput) resource() string { return "" }

// matching says which records a call is about.
type matching struct {
	Resource string      `json:"resource" jsonschema:"a resource of list_resources"`
	Where    []condition `json:"where,omitempty" jsonschema:"conditions on list columns; a record must meet them all"`
	Search   string      `json:"search,omitempty" jsonschema:"text to find, where the panel's own search box looks"`
}

func (m matching) resource() string { return m.Resource }

type condition struct {
	Column string `json:"column"`
	Op     string `json:"op,omitempty" jsonschema:"one of =, !=, >, >=, < and <=. Without it: equal"`
	Value  any    `json:"value,omitempty" jsonschema:"what to compare with, written as the records give it: 12.50, 2026-12-24 (the whole day), 2026-12-24 14:30, true, or the id for a column that names another resource's record. Without a value, = finds the records where the column is empty and != those where it is not"`
}

// UnmarshalJSON keeps a number as it is written: read as a float64, an id
// past 2^53 is another record's.
func (c *condition) UnmarshalJSON(data []byte) error {
	type plain condition
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	return d.Decode((*plain)(c))
}

type countInput struct {
	matching
}

type listInput struct {
	matching
	Columns []string `json:"columns,omitempty" jsonschema:"the columns to read. Without it: all of the list's"`
	Sort    string   `json:"sort,omitempty" jsonschema:"a column to sort by, with - before it for the largest or latest first"`
	Limit   int      `json:"limit,omitempty" jsonschema:"how many records at most"`
	Page    int      `json:"page,omitempty" jsonschema:"2 for the records after the first page, and so on"`
}

type totalInput struct {
	matching
	Totals []totalOf `json:"totals,omitempty" jsonschema:"the figures to work out. Without it: only how many records"`
	By     string    `json:"by,omitempty" jsonschema:"a list column to group by"`
	Every  string    `json:"every,omitempty" jsonschema:"day, week, month or year: needed when by is a column of dates, and only then"`
	Sort   string    `json:"sort,omitempty" jsonschema:"total (the first figure, or the count without one) or group, with - before it for the largest or latest first. Without it: dates in their order, other groups with the largest total first"`
	Limit  int       `json:"limit,omitempty" jsonschema:"how many groups at most, such as 3 for the top three"`
}

type totalOf struct {
	Func   string `json:"func" jsonschema:"sum, avg, min or max"`
	Column string `json:"column" jsonschema:"a column of numbers or money"`
}

type recordInput struct {
	Resource string `json:"resource" jsonschema:"a resource of list_resources"`
	ID       string `json:"id" jsonschema:"the record's id"`
}

func (in recordInput) resource() string { return in.Resource }

type count struct {
	Count int `json:"count"`
}

type totals struct {
	Groups []totalGroup `json:"groups" jsonschema:"one without by"`
	Note   string       `json:"note,omitempty"`
}

type totalGroup struct {
	Group  any            `json:"group" jsonschema:"the value the records share: an id and name for one that names another resource's record, a week by its Monday, a month as 2026-12. null: the records without one, or all of them without by"`
	Count  int            `json:"count" jsonschema:"how many records"`
	Totals map[string]any `json:"totals,omitempty" jsonschema:"the figures, such as \"sum price\"; amounts are in the column's currency"`
}

type records struct {
	Records []map[string]any `json:"records" jsonschema:"each record's columns; one that names another resource's record is its id and name"`
	Total   int              `json:"total" jsonschema:"how many records match, on every page"`
	Next    int              `json:"next_page,omitempty" jsonschema:"the page after this one, when there is one"`
	Note    string           `json:"note,omitempty"`
}

type record struct {
	ID     string  `json:"id"`
	Fields []value `json:"fields"`
	Note   string  `json:"note,omitempty"`
}

type value struct {
	Column string `json:"column"`
	Label  string `json:"label,omitempty"`
	Value  any    `json:"value"`
}

// conditions are m's, for the panel.
func (m matching) conditions() ([]admin.Where, error) {
	if len(m.Where) > maxWhere {
		return nil, bad("%d conditions at most", maxWhere)
	}
	if utf8.RuneCountInString(m.Search) > maxSearch {
		return nil, bad("a search is %d characters at most", maxSearch)
	}
	var out []admin.Where
	for _, c := range m.Where {
		w := admin.Where{Column: c.Column, Op: cmp.Or(c.Op, "=")}
		switch v := c.Value.(type) {
		case nil:
		case string:
			w.Text = v
		case bool:
			w.Text = strconv.FormatBool(v)
		case json.Number:
			w.Text = v.String()
			if n, err := v.Float64(); err == nil && strings.ContainsAny(w.Text, "eE") {
				w.Text = strconv.FormatFloat(n, 'f', -1, 64)
			}
		default:
			return nil, bad("the value for %s is one text, number or true or false", c.Column)
		}
		out = append(out, w)
	}
	return out, nil
}

// query is the panel's query for m, reading columns and those m asks about.
func (m matching) query(columns ...string) (admin.RowsQuery, error) {
	where, err := m.conditions()
	if err != nil {
		return admin.RowsQuery{}, err
	}
	q := admin.RowsQuery{Search: m.Search, Where: where}
	read := func(column string) {
		if column != "" && column != "id" && !slices.Contains(q.Columns, column) {
			q.Columns = append(q.Columns, column)
		}
	}
	for _, c := range columns {
		read(c)
	}
	for _, c := range m.Where {
		read(c.Column)
	}
	return q, nil
}

func (rd reader) records(in listInput) (records, error) {
	about, err := rd.about(in.Resource)
	if err != nil {
		return records{}, err
	}
	if len(in.Columns) == 0 {
		for _, c := range about.Columns {
			in.Columns = append(in.Columns, c.Name)
		}
	}
	q, err := in.query(append(in.Columns, strings.TrimPrefix(in.Sort, "-"))...)
	if err != nil {
		return records{}, err
	}
	if in.Limit < 1 {
		in.Limit = usualRecords
	}
	if in.Page > maxPage {
		return records{}, bad("page %d is past the last", in.Page)
	}
	q.Text, q.Sort, q.Limit, q.Page = true, in.Sort, min(in.Limit, maxRecords), max(in.Page, 1)
	set, err := admin.Rows(rd.r, in.Resource, q)
	if err != nil {
		return records{}, err
	}
	out := records{Records: []map[string]any{}, Total: set.Total}
	if q.Page*q.Limit < set.Total && len(set.Data) > 0 {
		out.Next = q.Page + 1
	}
	short := false
	for i := range set.Data {
		row := map[string]any{"id": set.Text[i]["id"]}
		for _, c := range set.Columns {
			if v, ok := given(set, i, c, listed, &short); ok {
				row[c.Name] = v
			}
		}
		out.Records = append(out.Records, row)
	}
	if short {
		out.Note = fmt.Sprintf("Values that end in %s are cut at %d characters; get_record gives more of them.", cutMark, listed)
	}
	return out, nil
}

func (rd reader) record(in recordInput) (record, error) {
	if _, err := rd.about(in.Resource); err != nil {
		return record{}, err
	}
	set, err := admin.Record(rd.r, in.Resource, in.ID)
	if err != nil {
		return record{}, err
	}
	out, short := record{ID: set.Text[0]["id"], Fields: []value{}}, false
	for _, c := range set.Columns {
		if v, ok := given(set, 0, c, opened, &short); ok {
			out.Fields = append(out.Fields, value{Column: c.Name, Label: c.Label, Value: v})
		}
	}
	if short {
		out.Note = fmt.Sprintf("Values that end in %s are cut at %d characters.", cutMark, opened)
	}
	return out, nil
}

func (rd reader) count(in countInput) (count, error) {
	if _, err := rd.about(in.Resource); err != nil {
		return count{}, err
	}
	q, err := in.query()
	if err != nil {
		return count{}, err
	}
	q.Limit = 1
	set, err := admin.Rows(rd.r, in.Resource, q)
	return count{Count: set.Total}, err
}

func (rd reader) totals(in totalInput) (totals, error) {
	about, err := rd.about(in.Resource)
	if err != nil {
		return totals{}, err
	}
	if len(in.Totals) > maxFigures {
		return totals{}, bad("%d totals at most", maxFigures)
	}
	q := admin.TotalsQuery{Search: in.Search, By: in.By, Every: in.Every, Sort: in.Sort, Limit: maxRecords}
	if q.Where, err = in.conditions(); err != nil {
		return totals{}, err
	}
	if in.Limit > 0 {
		q.Limit = min(in.Limit, maxRecords)
	}
	for _, t := range in.Totals {
		q.Totals = append(q.Totals, admin.Total{Func: t.Func, Column: t.Column})
	}
	set, err := admin.Totals(rd.r, in.Resource, q)
	if err != nil {
		return totals{}, err
	}
	named := slices.ContainsFunc(about.Columns, func(c admin.ColumnInfo) bool { return c.Name == in.By && c.Type == "relation" })
	out, short := totals{Groups: []totalGroup{}}, false
	for _, g := range set.Groups {
		group := totalGroup{Count: g.Count}
		if text := cut(g.Text, listed, &short); g.Value != nil && named {
			group.Group = map[string]string{"id": fmt.Sprint(g.Value), "name": text}
		} else if text != "" {
			group.Group = text
		}
		for i, t := range in.Totals {
			if group.Totals == nil {
				group.Totals = map[string]any{}
			}
			group.Totals[t.Func+" "+t.Column] = nil
			if g.Totals[i] != "" {
				group.Totals[t.Func+" "+t.Column] = g.Totals[i]
			}
		}
		out.Groups = append(out.Groups, group)
	}
	var notes []string
	if set.More {
		notes = append(notes, fmt.Sprintf("There are more than these %d groups; conditions or the other sort give the rest.", len(out.Groups)))
	}
	if short {
		notes = append(notes, fmt.Sprintf("Groups that end in %s are cut at %d characters.", cutMark, listed))
	}
	out.Note = strings.Join(notes, " ")
	return out, nil
}

const cutMark = "[...]"

// cut is text with no more than most characters of it, and says so in short.
func cut(text string, most int, short *bool) string {
	if utf8.RuneCountInString(text) <= most {
		return text
	}
	*short = true
	return string([]rune(text)[:most]) + cutMark
}

// given is what an assistant reads of column c in the set's record i: its
// text, null when it is empty, and for one that names another record its id
// as well, to ask on with. False for an image, which has no text.
func given(set admin.RowSet, i int, c admin.ColumnInfo, most int, short *bool) (any, bool) {
	text, ok := set.Text[i][c.Name]
	if !ok {
		return nil, false
	}
	if text == "" {
		return nil, true
	}
	text = cut(text, most, short)
	if id := set.Data[i][c.Name]; c.Type == "relation" && id != nil {
		return map[string]string{"id": fmt.Sprint(id), "name": text}, true
	}
	return text, true
}
