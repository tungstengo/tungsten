package calendar

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// setupSource is what the page's script needs of one source.
type setupSource struct {
	Slug   string `json:"slug"`
	Label  string `json:"label"`
	Start  string `json:"start"`
	Create string `json:"create,omitempty"`
}

// setup is the page's data: where to read the records and what each
// source is. A source the user may not view is left out.
func (p *Plugin) setup(path string) func(*web.Request) (any, error) {
	return func(r *web.Request) (any, error) {
		out := struct {
			Events  string        `json:"events"`
			Sources []setupSource `json:"sources"`
		}{Events: path + "/plugins/" + Name + "/events", Sources: []setupSource{}}
		for _, s := range p.sources {
			about, ok := admin.AboutResource(r, s.slug)
			if !ok {
				continue
			}
			if _, ok := s.seen(about); !ok {
				continue
			}
			src := setupSource{Slug: s.slug, Label: about.Label, Start: s.start}
			// A day links to a new record only where the form takes the day.
			if about.Create && contains(about.Fields, s.start) {
				src.Create = path + "/r/" + s.slug + "/create"
			}
			out.Sources = append(out.Sources, src)
		}
		return out, nil
	}
}

// event is one record on the calendar. Start and End are days
// (2006-01-02) or times (RFC 3339); End is the last day it covers.
type event struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Start  string `json:"start"`
	End    string `json:"end,omitempty"`
	Tone   string `json:"tone"`
	URL    string `json:"url"`
}

// maxDays is the longest span one request may ask for: a month view with
// the weeks around it is 42 days.
const maxDays = 62

// events answers GET events?from=2026-12-01&to=2027-01-12 with the records
// of every source the user may view that fall on a day from "from" up to,
// not including, "to", and those of a day more on each side: a date-time is
// on its day in the browser's time zone, which the server does not know. The
// script leaves out what is off its screen.
func (p *Plugin) events(path string) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		from, err1 := time.Parse(time.DateOnly, r.URL.Query().Get("from"))
		to, err2 := time.Parse(time.DateOnly, r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil || !to.After(from) || to.Sub(from) > maxDays*24*time.Hour {
			return web.Abort(422)
		}
		from, to = from.AddDate(0, 0, -1), to.AddDate(0, 0, 1)
		out := []event{}
		truncated := false
		for _, s := range p.sources {
			about, ok := admin.AboutResource(r, s.slug)
			if !ok {
				continue
			}
			shown, ok := s.seen(about)
			if !ok {
				continue
			}
			got, full, err := shown.read(r, path, about.Label, from, to)
			if err != nil {
				if errors.As(err, new(*auth.Denial)) {
					continue
				}
				return web.Fail(err)
			}
			out = append(out, got...)
			truncated = truncated || full
		}
		return web.JSON(map[string]any{"events": out, "truncated": truncated})
	}
}

// seen is the source as a user may read it: without the title, tone or end
// whose column is hidden from them. Without the day there is nothing to
// show, and ok is false.
func (s *source) seen(about admin.About) (shown *source, ok bool) {
	open := func(column string) string {
		for _, c := range about.Columns {
			if c.Name == column {
				return column
			}
		}
		return ""
	}
	out := *s
	out.start, out.end, out.title, out.toneColumn = open(s.start), open(s.end), open(s.title), open(s.toneColumn)
	return &out, out.start != ""
}

// read is one source's records on the days [from, to).
func (s *source) read(r *web.Request, path, label string, from, to time.Time) ([]event, bool, error) {
	cols := []string{s.start}
	for _, c := range []string{s.end, s.title, s.toneColumn} {
		if c != "" && !contains(cols, c) {
			cols = append(cols, c)
		}
	}
	// What starts on these days is on the calendar whatever its end says:
	// one still empty, as a repair's until it is done, makes it a record of
	// one day. What started before is on it while its end is not past.
	first, after := from.Format(time.DateOnly), to.Format(time.DateOnly)
	reads := [][]admin.Where{{{Column: s.start, Op: ">=", Value: first}, {Column: s.start, Op: "<", Value: after}}}
	if s.end != "" {
		goingOn := []admin.Where{{Column: s.start, Op: "<", Value: first}, {Column: s.end, Op: ">=", Value: first}}
		reads = [][]admin.Where{goingOn, reads[0]}
	}
	out, full := []event{}, false
	for _, where := range reads {
		set, err := admin.Rows(r, s.slug, admin.RowsQuery{Columns: cols, Where: where, Sort: s.start, Text: true})
		if err != nil {
			return nil, false, err
		}
		out = append(out, s.write(set, path, label)...)
		full = full || set.Total > len(set.Data)
	}
	return out, full, nil
}

// write turns the rows read into the calendar's events.
func (s *source) write(set admin.RowSet, path, label string) []event {
	dates := map[string]bool{}
	for _, c := range set.Columns {
		dates[c.Name] = c.Type == "date"
	}
	// A day is read as midnight UTC, and so is an appointment at that very
	// time, 16:00 in Los Angeles: only the list's text tells them apart.
	when := func(i int, column string) string {
		v := deref(set.Data[i][column])
		if t, ok := v.(time.Time); ok && dates[column] && !t.IsZero() {
			if _, err := time.Parse(time.DateOnly, set.Text[i][column]); err != nil {
				return t.Format(time.RFC3339)
			}
		}
		return dayOrTime(v)
	}
	out := make([]event, 0, len(set.Data))
	for i, row := range set.Data {
		start := when(i, s.start)
		if start == "" {
			continue
		}
		id := text(row["id"])
		e := event{Source: s.slug, ID: id, Start: start, Tone: "accent", URL: path + "/r/" + s.slug + "/" + id}
		if s.end != "" {
			e.End = when(i, s.end)
		}
		if s.title != "" {
			e.Title = set.Text[i][s.title]
		}
		if strings.TrimSpace(e.Title) == "" {
			e.Title = label + " #" + id
		}
		if s.toneColumn != "" {
			e.Tone = "neutral"
			if t, ok := s.tones[text(row[s.toneColumn])]; ok {
				e.Tone = t
			}
		}
		out = append(out, e)
	}
	return out
}

// dayOrTime writes a value at midnight UTC as a day, and another time as
// RFC 3339: what the script reads.
func dayOrTime(v any) string {
	v = deref(v)
	switch t := v.(type) {
	case nil:
		return ""
	case time.Time:
		if t.IsZero() {
			return ""
		}
		if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
			return t.Format(time.DateOnly)
		}
		return t.Format(time.RFC3339)
	case fmt.Stringer:
		return day(t.String())
	case string:
		return day(t)
	}
	return ""
}

// day reads a stored text as a day or a time.
func day(s string) string {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", time.DateOnly} {
		if t, err := time.Parse(layout, s); err == nil {
			return dayOrTime(t)
		}
	}
	return ""
}

func text(v any) string {
	v = deref(v)
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func deref(v any) any {
	rv := reflect.ValueOf(v)
	for rv.IsValid() && rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil
	}
	return rv.Interface()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
