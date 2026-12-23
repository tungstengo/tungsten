package mcp

import (
	"cmp"
	"context"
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
	if key, ok := rd.r.Context().Value(keyInUse{}).(*Key); ok {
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

type recordInput struct {
	Resource string `json:"resource" jsonschema:"a resource of list_resources"`
	ID       string `json:"id" jsonschema:"the record's id"`
}

func (in recordInput) resource() string { return in.Resource }

type count struct {
	Count int `json:"count"`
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

// query is the panel's query for m, reading columns and those m asks about.
func (m matching) query(columns ...string) (admin.RowsQuery, error) {
	q := admin.RowsQuery{Search: m.Search}
	if len(m.Where) > maxWhere {
		return q, bad("%d conditions at most", maxWhere)
	}
	if utf8.RuneCountInString(m.Search) > maxSearch {
		return q, bad("a search is %d characters at most", maxSearch)
	}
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
		w := admin.Where{Column: c.Column, Op: cmp.Or(c.Op, "=")}
		switch v := c.Value.(type) {
		case nil:
		case string:
			w.Text = v
		case bool:
			w.Text = strconv.FormatBool(v)
		case float64:
			w.Text = strconv.FormatFloat(v, 'f', -1, 64)
		default:
			return q, bad("the value for %s is one text, number or true or false", c.Column)
		}
		q.Where = append(q.Where, w)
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

const cutMark = "[...]"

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
	if utf8.RuneCountInString(text) > most {
		*short = true
		text = string([]rune(text)[:most]) + cutMark
	}
	if id := set.Data[i][c.Name]; c.Type == "relation" && id != nil {
		return map[string]string{"id": fmt.Sprint(id), "name": text}, true
	}
	return text, true
}
