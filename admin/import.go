package admin

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Import limits: one file holds at most this many rows and bytes.
const (
	importMaxRows  = 5000
	importMaxBytes = 5 << 20
	importMaxErrs  = 100
	// importMaxCells is how many columns of a file are read, and
	// importMaxHeader how long a column's name may be, in bytes.
	importMaxCells  = 500
	importMaxHeader = 500
	// importMaxNames is how many names one cell of a list may hold, and
	// importMaxMisses how many names of records a file may get wrong before
	// the rest of it is left unread: each is a query.
	importMaxNames  = 500
	importMaxMisses = 1000
)

// errDryRun rolls back an import that only checks the file.
var errDryRun = errors.New("dry run")

// importError is one broken rule on one line of the file; Line counts the
// header as line 1, as a spreadsheet does.
type importError struct {
	Line  int    `json:"line"`
	Field string `json:"field"`
	Rule  string `json:"rule"`
	Value any    `json:"value,omitempty"`
}

type importResult struct {
	Rows     int           `json:"rows"`
	Imported int           `json:"imported"`
	Columns  []string      `json:"columns"` // form fields the header matched
	Ignored  []string      `json:"ignored"` // header cells that matched none
	Errors   []importError `json:"errors"`
	// More is how many errors were left out past the first importMaxErrs.
	More int `json:"more,omitempty"`
}

// add notes an error, or only counts it when there are many.
func (o *importResult) add(e importError) {
	if len(o.Errors) >= importMaxErrs {
		o.More++
		return
	}
	o.Errors = append(o.Errors, e)
}

// importCSV answers POST {path}/api/r/{resource}/import with a multipart
// "file": a CSV whose header names form fields by name or label, as written
// or in the user's language. Each row
// goes through the form's rules, as if typed into the create form, and is
// created through the resource (so Can and Query apply). It is all or
// nothing: one broken row and nothing is written. ?dry_run=1 checks the
// file the same way and writes nothing. ?tz= names the zone of its times.
//
// Cells are read as a person types them: a BelongsTo column may hold the
// related row's label ("Cafe") instead of its id, and a Select or a
// CheckboxList its options' labels; BelongsToMany labels are joined by
// commas, a KeyValue cell is "Monday: 09–18; Tuesday: 09–18",
// and a toggle takes yes/no, true/false, 1/0 or evet/hayır.
func (p *Panel) importCSV(r *web.Request) *web.Response {
	res, fields, resp := p.formTarget(r)
	if resp != nil {
		return resp
	}
	if !res.Meta().Import {
		return web.Abort(http.StatusNotFound)
	}
	if err := res.permits(r, res, OpImport); err != nil {
		return web.Fail(err)
	}
	if err := res.permits(r, res, OpCreate); err != nil {
		return web.Fail(err)
	}

	var form struct {
		File *web.Upload `json:"file"`
	}
	errs := fieldErrors{}
	if tooBig, err := bindCapped(r, importMaxBytes, &form); tooBig {
		errs.add("file", "max_size", importMaxBytes>>10)
		return invalid(errs)
	} else if err != nil {
		return web.Fail(err)
	}
	switch {
	case form.File == nil:
		errs.add("file", "required", nil)
	case form.File.Size > importMaxBytes:
		errs.add("file", "max_size", importMaxBytes>>10)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	header, rows, err := readCSV(r, form.File, fields)
	if err != nil {
		errs.add("file", "csv", nil)
		return invalid(errs)
	}
	if len(rows) > importMaxRows {
		errs.add("file", "max_rows", importMaxRows)
		return invalid(errs)
	}

	columns := matchHeader(r, fields, header)
	labelValues(r, columns)
	out := importResult{Rows: len(rows), Columns: []string{}, Ignored: []string{}, Errors: []importError{}}
	for i, cell := range header {
		if columns[i] == nil {
			if strings.TrimSpace(cell) != "" {
				out.Ignored = append(out.Ignored, cell)
			}
		} else {
			out.Columns = append(out.Columns, columns[i].Name)
		}
	}
	if len(out.Columns) == 0 {
		errs.add("file", "no_columns", nil)
		return invalid(errs)
	}

	dryRun := r.URL.Query().Get("dry_run") == "1"
	type created struct {
		id     any
		values map[string]any
	}
	var made []created

	// Rows are checked and created one by one inside the transaction, so a
	// Unique rule sees the rows above it in the same file.
	err = db.Transaction(r, func(ctx context.Context) error {
		tr := r.WithContext(ctx)
		found := &foundNames{ids: map[string]any{}}
		for i, row := range rows {
			if found.missed > importMaxMisses {
				break // nothing is created: these are errors already
			}
			line := i + 2
			body, err := p.importBody(tr, columns, row, found)
			if err != nil {
				return err
			}
			values, rowErrs, err := p.formInput(tr, res, fields, body, "")
			if err != nil {
				return err
			}
			for _, name := range errorOrder(fields, rowErrs) {
				for _, e := range rowErrs[name] {
					out.add(importError{line, name, e.Rule, e.Value})
				}
			}
			if len(rowErrs) > 0 {
				continue
			}
			picked := takeMany(fields, values)
			tags := takeTags(fields, values)
			takeMedia(fields, values) // files are not imported
			id, err := res.create(tr, res, values)
			if refused := refusals(err); len(refused) > 0 {
				for name, messages := range refused.All() {
					for _, message := range messages {
						out.add(importError{line, name, messageRule, message})
					}
				}
				continue
			}
			if err != nil {
				return err
			}
			if err := p.syncMany(tr, res, fields, fmt.Sprint(id), picked); err != nil {
				return err
			}
			if err := p.syncTags(tr, res, fields, fmt.Sprint(id), tags); err != nil {
				return err
			}
			if names := attachedNames(picked, tags, nil); len(names) > 0 && !dryRun {
				written, err := p.attached(tr, res, fields, fmt.Sprint(id), names)
				if err != nil {
					return err
				}
				for name, v := range written {
					values[name] = v.shown
				}
			}
			made = append(made, created{id, values})
		}
		if dryRun || len(out.Errors) > 0 {
			return errDryRun
		}
		return nil
	})
	if err != nil && !errors.Is(err, errDryRun) {
		return failRecord(err)
	}

	if len(out.Errors) > 0 {
		return lg.JSON(out).WithStatus(http.StatusUnprocessableEntity)
	}
	if !dryRun {
		out.Imported = len(made)
		for _, m := range made {
			p.logActivity(r, res, m.id, p.titleFor(r, res, fmt.Sprint(m.id)), activityImported, loggedValues(fields, m.values))
		}
	}
	return lg.JSON(out)
}

// errorOrder is every name in errs, the form's fields first, in its order,
// then errors inside one ("branches.0.phone"): none may be left untold, as
// a row with an error is not created.
func errorOrder(fields []field.Field, errs fieldErrors) []string {
	var out []string
	for _, f := range fields {
		if name := fieldDef(f).Name; len(errs[name]) > 0 && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(errs)) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// readCSV reads an uploaded CSV: UTF-8 with or without a BOM, comma or
// semicolon separated (Excel in many locales writes semicolons). Blank
// lines are skipped.
func readCSV(ctx context.Context, file *web.Upload, fields []field.Field) ([]string, [][]string, error) {
	f, err := file.Open()
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, importMaxBytes+1))
	if err != nil {
		return nil, nil, err
	}
	data = bytes.TrimPrefix(data, []byte(bom))
	if !utf8.Valid(data) {
		return nil, nil, errors.New("the file is not UTF-8")
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = csvSeparator(ctx, data, fields)
	reader.FieldsPerRecord = -1
	all, err := reader.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(all) == 0 {
		return nil, nil, errors.New("the file is empty")
	}
	var rows [][]string
	for _, row := range all[1:] {
		if strings.TrimSpace(strings.Join(row, "")) != "" {
			rows = append(rows, row)
		}
	}
	return all[0], rows, nil
}

// csvSeparator is the separator, a comma or a semicolon, under which more of
// the file's header names fields of the form: counting them would take
// "Name, full";Email for commas. When both name as many, it is the one that
// splits the header into more cells.
func csvSeparator(ctx context.Context, data []byte, fields []field.Field) rune {
	best, most, cells := ',', -1, 0
	for _, separator := range []rune{',', ';'} {
		reader := csv.NewReader(bytes.NewReader(data))
		reader.Comma = separator
		header, err := reader.Read()
		if err != nil {
			continue
		}
		named := 0
		for _, f := range matchHeader(ctx, fields, header) {
			if f != nil {
				named++
			}
		}
		if named > most || named == most && len(header) > cells {
			best, most, cells = separator, named, len(header)
		}
	}
	return best
}

// importable reports whether a CSV column can fill the field: files (Media
// ones too), repeaters, read-only and edit-only fields are never imported.
func importable(f def.Field) bool {
	return f.IsInput() && f.Type != "file" && f.Type != mediaType && f.Type != repeaterType && !f.ReadOnly && f.Only != "edit"
}

// importColumn is a form field a column of the file fills.
type importColumn struct {
	def.Field
	// labelled are a field's Options, their labels as written and then in
	// the user's language.
	labelled []def.Option
}

// value is what a cell stands for in a field with Options: a value as it is,
// or the one with that label.
func (c importColumn) value(cell string) string {
	if cell == "" || slices.ContainsFunc(c.Options, func(o def.Option) bool { return fmt.Sprint(o.Value) == cell }) {
		return cell
	}
	for _, same := range sameness {
		for _, o := range c.labelled {
			if same(cell, o.Label) {
				return fmt.Sprint(o.Value)
			}
		}
	}
	return cell
}

// sameness is how a file may name a field, an option or a record: in any
// case. The second way also pairs ı with I and i with İ (KAPALI for Kapalı,
// AKTİF for Aktif); it is tried only when the first finds nothing.
var sameness = []func(typed, name string) bool{strings.EqualFold, lg.SameText}

// matchHeader maps each header cell to the form field it names, by column
// name or label, as written or in ctx's language, ignoring case and spaces;
// nil for no match or for a field that is not importable.
func matchHeader(ctx context.Context, fields []field.Field, header []string) []*importColumn {
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	written, said := make([][]string, len(fields)), make([][]string, len(fields))
	for i, f := range fields {
		if s := fieldDef(f); importable(s) {
			written[i] = []string{norm(s.Name), norm(s.Label)}
			say(ctx, &s.Label)
			said[i] = []string{norm(s.Label)}
		}
	}
	out := make([]*importColumn, len(header))
	taken := map[string]bool{}
	// The names as written go first: a translation may be what another field
	// is called.
	for _, same := range sameness {
		for _, names := range [][][]string{written, said} {
			for i, cell := range header {
				if i == importMaxCells {
					break
				}
				if out[i] != nil || len(cell) > importMaxHeader {
					continue
				}
				want := norm(cell)
				if want == "" {
					continue
				}
				for at, f := range fields {
					if s := fieldDef(f); !taken[s.Name] && slices.ContainsFunc(names[at], func(name string) bool { return same(want, name) }) {
						out[i], taken[s.Name] = &importColumn{Field: s}, true
						break
					}
				}
			}
		}
	}
	return out
}

// labelValues fills in what the columns' options are called.
func labelValues(ctx context.Context, columns []*importColumn) {
	for _, c := range columns {
		if c != nil {
			c.labelled = slices.Concat(c.Options, sayOptions(ctx, c.Options, false))
		}
	}
}

// momentIn is a cell's date and time as a moment: one that names no zone is
// on the clock of zone, as an export writes it.
func momentIn(cell string, zone *time.Location) string {
	for _, layout := range dateLayouts {
		if t, err := time.ParseInLocation(layout, cell, zone); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return cell
}

// importBody turns one CSV row into a request body like the create form's,
// translating the cells people write into the values fields expect.
func (p *Panel) importBody(r *web.Request, columns []*importColumn, row []string, found *foundNames) (map[string]any, error) {
	body := map[string]any{}
	for i, spec := range columns {
		if spec == nil {
			continue
		}
		cell := ""
		if i < len(row) {
			cell = strings.TrimSpace(row[i])
		}
		switch spec.Type {
		case "toggle":
			named := func(word string) bool { return lg.SameText(cell, word) }
			switch {
			case slices.ContainsFunc([]string{"evet", "açık", "var"}, named):
				cell = "1"
			case slices.ContainsFunc([]string{"hayır", "kapalı", "yok"}, named):
				cell = "0"
			}
			body[spec.Name] = cell
		case "datetime":
			body[spec.Name] = momentIn(cell, viewerZone(r))
		case "select", "radio":
			body[spec.Name] = spec.value(cell)
		case "checkbox_list":
			if strings.HasPrefix(cell, "[") {
				body[spec.Name] = cell // the list as it is stored
				break
			}
			picked := []any{}
			for _, part := range names(cell) {
				picked = append(picked, spec.value(part))
			}
			body[spec.Name] = picked
		case "belongs_to":
			id, err := p.idByLabel(r, spec.Field, cell, found)
			if err != nil {
				return nil, err
			}
			body[spec.Name] = id
		case manyType:
			ids := []any{}
			for _, part := range names(cell) {
				id, err := p.idByLabel(r, spec.Field, part, found)
				if err != nil {
					return nil, err
				}
				ids = append(ids, id)
			}
			body[spec.Name] = ids
		case "key_value":
			pairs := []any{}
			for _, part := range strings.Split(cell, ";") {
				key, value, _ := strings.Cut(part, ":")
				pairs = append(pairs, map[string]any{"key": key, "value": value})
			}
			body[spec.Name] = pairs
		default:
			body[spec.Name] = cell
		}
	}
	return body, nil
}

// names are the names in a list's cell. Past importMaxNames the last is the
// rest of the cell as it is, which names nothing: the row gets an error.
func names(cell string) []string {
	var out []string
	for _, part := range strings.SplitN(cell, ",", importMaxNames) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// foundNames keeps the records a file's cells named, so that each is looked
// up once. A name not found is not kept: a row above may have just made it.
type foundNames struct {
	ids    map[string]any
	missed int
}

// maxLabel is the longest cell, in bytes, looked up as a record's name.
const maxLabel = 10_000

// idByLabel finds the related row whose display value is label (any case,
// the first by id if several share it);
// a cell that matches none is passed on as written, so an id still works
// and anything else fails the field's "exists" rule.
func (p *Panel) idByLabel(r *web.Request, spec def.Field, label string, found *foundNames) (any, error) {
	related, ok := p.bySlug[spec.Resource]
	if !ok || label == "" || len(label) > maxLabel || found.missed > importMaxMisses {
		return label, nil
	}
	key := spec.Name + "\x00" + label
	if id, ok := found.ids[key]; ok {
		return id, nil
	}
	opts, err := related.byLabel(r, related, spec.Display, label)
	if err != nil {
		return nil, err
	}
	for _, same := range sameness {
		for _, o := range opts {
			if same(label, o.Label) {
				found.ids[key] = fmt.Sprint(o.Value)
				return found.ids[key], nil
			}
		}
	}
	found.missed++
	return label, nil
}

// importTemplate answers GET {path}/api/r/{resource}/import/template: a CSV
// with just the header row, the form's importable fields by label.
func (p *Panel) importTemplate(r *web.Request) *web.Response {
	res, fields, resp := p.formTarget(r)
	if resp != nil {
		return resp
	}
	if !res.Meta().Import {
		return web.Abort(http.StatusNotFound)
	}
	// The template is the import's: it names the form's fields, so it needs
	// what the import does.
	if err := res.permits(r, res, OpImport); err != nil {
		return web.Fail(err)
	}
	if err := res.permits(r, res, OpCreate); err != nil {
		return web.Fail(err)
	}
	var header []string
	for _, f := range fields {
		s := fieldDef(f)
		if importable(s) && s.Type != "hidden" {
			say(r, &s.Label)
			header = append(header, s.Label)
		}
	}
	var out strings.Builder
	out.WriteString(bom)
	w := csv.NewWriter(&out)
	_ = w.Write(header)
	w.Flush()
	return web.Attachment(res.Meta().Slug+"-import.csv", strings.NewReader(out.String())).
		WithHeader("Content-Type", "text/csv; charset=utf-8")
}
