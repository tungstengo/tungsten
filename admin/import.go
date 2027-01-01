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
	"unicode"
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
	// importTimeout is how long an import may take: each row is checked and
	// created by itself, and with the database on another machine 5,000 of
	// them pass the 30 seconds Laravel for Go gives a route.
	importTimeout = 10 * time.Minute
	// importLogBatch is how many entries of the activity log go in at once.
	importLogBatch = 500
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
// or in the user's language, or by the label of the list's column, as an
// export does. Each row goes through the form's rules, as if typed into the
// create form, and is created through the resource (so Can and Query apply).
// It is all or nothing: one broken row and nothing is written. ?dry_run=1
// checks the file the same way and writes nothing. ?tz= names the zone of its
// times.
//
// Cells are read as a person types them: a BelongsTo column may hold the
// related row's label ("Cafe") instead of its id, and a Select or a
// CheckboxList its options' labels; BelongsToMany labels are joined by
// commas, one with a comma of its own in quotes, a KeyValue cell is
// "Monday: 09–18; Tuesday: 09–18",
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
	headings := columnHeadings(r, res)
	header, rows, err := readCSV(r, form.File, fields, headings)
	if err != nil {
		errs.add("file", "csv", nil)
		return invalid(errs)
	}
	if len(rows) > importMaxRows {
		errs.add("file", "max_rows", importMaxRows)
		return invalid(errs)
	}

	columns := matchHeader(r, fields, headings, header)
	labelValues(r, columns, columnWords(r, res))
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
	limits, err := lg.ColumnBounds(r, res.tableName(r))
	if err != nil {
		return web.Fail(err)
	}

	// Rows are checked and created one by one inside the transaction, so a
	// Unique rule sees the rows above it in the same file.
	err = db.Transaction(r, func(ctx context.Context) error {
		tr := r.WithContext(ctx)
		found := &foundNames{ids: map[string]any{}}
		for _, row := range rows {
			// Nothing is created: there are errors already. A miss alone is
			// none, as in a field its own condition hides: the file is read on.
			if found.missed > importMaxMisses && len(out.Errors) > 0 {
				break
			}
			line := row.line
			body, err := p.importBody(tr, res, columns, row.cells, found)
			if err != nil {
				return err
			}
			values, rowErrs, err := p.recordInput(tr, res, fields, body, "")
			if err != nil {
				return err
			}
			// Asked before the write here: on PostgreSQL one that is refused
			// ends the transaction, and the rows after it would go untold.
			if len(rowErrs) == 0 {
				rowErrs = overLimits(limits, fields, values)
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
			if lg.IsTooLarge(err) {
				out.add(importError{line, "", messageRule, tooLargeText(r)})
				break
			}
			// A write the database refuses ends the transaction, so the
			// rows after this one are not looked at.
			if lg.IsUniqueViolation(err) {
				if name := takenField(err, fields); name != "" {
					out.add(importError{line, name, "unique", nil})
				} else {
					out.add(importError{line, "", messageRule, takenText(r)})
				}
				break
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
		// The records are there: each is logged and heard, whether the
		// browser still waits for the answer or not.
		lr := r.WithContext(context.WithoutCancel(r))
		for some := range slices.Chunk(made, importLogBatch) {
			var rows []db.Values
			for _, m := range some {
				rows = append(rows, p.tellListeners(lr, res, m.id, p.titleFor(lr, res, fmt.Sprint(m.id)), activityImported, loggedValues(res.modelType(), fields, m.values))...)
			}
			p.insertActivity(lr, res, activityImported, rows...)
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

// csvRow is one record of an uploaded file.
type csvRow struct {
	// line is where a spreadsheet shows it: blank lines count, and a cell of
	// several lines is one.
	line  int
	cells []string
}

// readCSV reads an uploaded CSV: UTF-8 with or without a BOM, comma or
// semicolon separated (Excel in many locales writes semicolons). Blank
// lines are skipped.
func readCSV(ctx context.Context, file *web.Upload, fields []field.Field, headings listHeadings) ([]string, []csvRow, error) {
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
	reader.Comma = csvSeparator(ctx, data, fields, headings)
	reader.FieldsPerRecord = -1
	var header []string
	var rows []csvRow
	// folded are the lines that stood within a cell so far.
	for folded := 0; ; {
		cells, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		start, _ := reader.FieldPos(0)
		line := start - folded
		for _, cell := range cells {
			folded += strings.Count(cell, "\n")
		}
		if header == nil {
			header = cells
		} else if strings.TrimSpace(strings.Join(cells, "")) != "" {
			rows = append(rows, csvRow{line, cells})
		}
	}
	if header == nil {
		return nil, nil, errors.New("the file is empty")
	}
	return header, rows, nil
}

// csvSeparator is the separator, a comma or a semicolon, under which more of
// the file's header names fields of the form: counting them would take
// "Name, full";Email for commas. When both name as many, it is the one that
// splits the header into more cells.
func csvSeparator(ctx context.Context, data []byte, fields []field.Field, headings listHeadings) rune {
	best, most, cells := ',', -1, 0
	for _, separator := range []rune{',', ';'} {
		reader := csv.NewReader(bytes.NewReader(data))
		reader.Comma = separator
		header, err := reader.Read()
		if err != nil {
			continue
		}
		named := 0
		for _, f := range matchHeader(ctx, fields, headings, header) {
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
	// the user's language, and then the words its column shows for them.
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

// listHeadings are what an export writes over the columns that the user sees
// in the list.
type listHeadings struct {
	// of are a column's, by its name: its label, as written and in the
	// user's language. It need not be what the form calls the field.
	of map[string][]string
	// shared are those that stand over two columns, which are not in of: they
	// do not say which is meant.
	shared []string
}

// sameWords reports whether an import could take one for the other (sameness).
func sameWords(a, b string) bool { return strings.EqualFold(a, b) || lg.SameText(a, b) }

// unclear reports whether the header's cell i is one of two that a list
// calls the same: an export of it, where the first need not be the field of
// that name.
func (l listHeadings) unclear(header []string, i int) bool {
	heading := headingText(header[i])
	if !slices.ContainsFunc(l.shared, func(s string) bool { return sameWords(s, heading) }) {
		return false
	}
	for j, cell := range header[:min(len(header), importMaxCells)] {
		if j != i && len(cell) <= importMaxHeader && sameWords(headingText(cell), heading) {
			return true
		}
	}
	return false
}

// columnHeadings are the headings of the resource's list.
func columnHeadings(r *web.Request, res Resource) listHeadings {
	all := map[string][]string{}
	for _, c := range exportColumns(tableFor(r, res), "") {
		written := c.Label
		sayColumn(r, &c)
		all[c.Name] = append(all[c.Name], headingText(written), headingText(c.Label))
	}
	shared := func(name, heading string) bool {
		for other, headings := range all {
			if other != name && slices.ContainsFunc(headings, func(h string) bool { return sameWords(h, heading) }) {
				return true
			}
		}
		return false
	}
	out := listHeadings{of: map[string][]string{}}
	for name, headings := range all {
		for _, heading := range headings {
			if shared(name, heading) {
				out.shared = append(out.shared, heading)
			} else {
				out.of[name] = append(out.of[name], heading)
			}
		}
	}
	return out
}

// headingText is a heading without what does not tell it from another.
func headingText(s string) string { return strings.Join(strings.Fields(s), " ") }

// columnWords are the words an export writes for the values of each column
// with a Map, by the column's name, as written and in the user's language. A
// word for two values is left out, as it does not say which is meant.
func columnWords(r *web.Request, res Resource) map[string][]def.Option {
	out := map[string][]def.Option{}
	for _, c := range tableFor(r, res) {
		written := c.Map
		sayColumn(r, &c)
		for _, words := range []map[string]string{written, c.Map} {
			for value, word := range words {
				shared := false
				for other, w := range words {
					shared = shared || other != value && sameWords(w, word)
				}
				if !shared {
					out[c.Name] = append(out[c.Name], def.Option{Value: value, Label: word})
				}
			}
		}
	}
	return out
}

// matchHeader maps each header cell to the form field it names, by column
// name or label, as written or in ctx's language, or else by the heading of
// the field's column in the list (listHeadings), ignoring case and spaces;
// nil for no match or for a field that is not importable.
func matchHeader(ctx context.Context, fields []field.Field, headings listHeadings, header []string) []*importColumn {
	written, said, listed := make([][]string, len(fields)), make([][]string, len(fields)), make([][]string, len(fields))
	for i, f := range fields {
		if s := fieldDef(f); importable(s) {
			written[i] = []string{headingText(s.Name), headingText(s.Label)}
			say(ctx, &s.Label)
			said[i] = []string{headingText(s.Label)}
			listed[i] = headings.of[s.Name]
		}
	}
	out := make([]*importColumn, len(header))
	taken := map[string]bool{}
	// The names as written go first: a translation, or a column's heading,
	// may be what another field is called.
	for _, same := range sameness {
		for _, names := range [][][]string{written, said, listed} {
			for i, cell := range header {
				if i == importMaxCells {
					break
				}
				if out[i] != nil || len(cell) > importMaxHeader {
					continue
				}
				want := headingText(cell)
				if want == "" || headings.unclear(header, i) {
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

// labelValues fills in what the columns' options are called, in the form and
// in the list (words, by the field's name).
func labelValues(ctx context.Context, columns []*importColumn, words map[string][]def.Option) {
	for _, c := range columns {
		if c == nil {
			continue
		}
		c.labelled = slices.Concat(c.Options, sayOptions(ctx, c.Options, false))
		for _, word := range words[c.Name] {
			if slices.ContainsFunc(c.Options, func(o def.Option) bool { return fmt.Sprint(o.Value) == word.Value }) {
				c.labelled = append(c.labelled, word)
			}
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
func (p *Panel) importBody(r *web.Request, res Resource, columns []*importColumn, row []string, found *foundNames) (map[string]any, error) {
	body := map[string]any{}
	for i, spec := range columns {
		if spec == nil {
			continue
		}
		cell := ""
		if i < len(row) {
			cell = strings.TrimSpace(csvPlain(strings.TrimSpace(row[i])))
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
			for _, part := range names(cell, max(importMaxNames, mostItems(spec.Field)+1)) {
				picked = append(picked, spec.value(part))
			}
			body[spec.Name] = picked
		case "belongs_to":
			id, err := p.idByLabel(r, spec.Field, cell, found)
			if err != nil {
				return nil, err
			}
			body[spec.Name] = id
		case "tags":
			tags := []any{}
			// All of them, for the field's own limit to count.
			for _, part := range names(cell, len(cell)+1) {
				tags = append(tags, part)
			}
			body[spec.Name] = tags
		case manyType:
			ids := []any{}
			for _, part := range names(cell, importMaxNames) {
				id, err := p.idByLabel(r, spec.Field, part, found)
				if err != nil {
					return nil, err
				}
				ids = append(ids, id)
			}
			body[spec.Name] = ids
		case "key_value":
			if strings.HasPrefix(cell, "[") {
				body[spec.Name] = cell // the pairs as they are stored
				break
			}
			pairs := []any{}
			for _, part := range strings.Split(cell, ";") {
				key, value, _ := strings.Cut(part, ":")
				pairs = append(pairs, map[string]any{"key": key, "value": value})
			}
			body[spec.Name] = pairs
		case "number":
			if lg.IsInteger(res.modelType(), spec.Name) {
				cell = ungrouped(cell)
			}
			body[spec.Name] = cell
		default:
			body[spec.Name] = cell
		}
	}
	return body, nil
}

// ungrouped is a whole number without the marks that set its thousands
// apart, as a spreadsheet writes them: "25.000" in a column of whole numbers
// is twenty-five thousand, not 25. In one that takes decimals it could be
// either, and an export writes 480.447 kilos so: there the mark stays the
// decimal one.
func ungrouped(cell string) string {
	digits := strings.TrimLeft(cell, "+-")
	for _, sep := range []string{".", ","} {
		if grouped(digits, sep) {
			return strings.ReplaceAll(cell, sep, "")
		}
	}
	return cell
}

// names are the names in a list's cell, as namesText writes them or a person
// does, most of them at the most: the last is then the rest of the cell as it
// is, which names nothing, and the row gets an error.
func names(cell string, most int) []string {
	var out []string
	for n, more := 1, true; more; n++ {
		name := cell
		if n < most {
			name, cell, more = cutName(cell)
		} else {
			more = false
		}
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// cutName is the first name of a list's cell and what follows its comma. A
// name in quotes may hold commas, and a quote in it is written twice. Quotes
// that do not go around the whole name are its own: "Best" view.
func cutName(cell string) (name, rest string, more bool) {
	if quoted, ok := strings.CutPrefix(strings.TrimLeftFunc(cell, unicode.IsSpace), `"`); ok {
		for i := 0; i < len(quoted); i++ {
			if quoted[i] != '"' {
				continue
			}
			if strings.HasPrefix(quoted[i+1:], `"`) {
				i++ // a quote of the name's own
				continue
			}
			after := strings.TrimLeftFunc(quoted[i+1:], unicode.IsSpace)
			if after == "" || after[0] == ',' {
				rest, more = strings.CutPrefix(after, ",")
				return strings.ReplaceAll(quoted[:i], `""`, `"`), rest, more
			}
			break
		}
	}
	return strings.Cut(cell, ",")
}

// foundNames keeps the records a file's cells named, by name or by id, so
// that each is looked up once. A name not found is not kept: a row above may
// have just made it.
type foundNames struct {
	ids    map[string]any
	missed int
}

// maxLabel is the longest cell, in bytes, looked up as a record's name.
const maxLabel = 10_000

// idByLabel finds the related row whose display value is label (any case,
// the first by id if several share it);
// a cell that matches none is passed on as written, an id for the field to
// take, and anything else for its "exists" rule to refuse.
func (p *Panel) idByLabel(r *web.Request, spec def.Field, label string, found *foundNames) (any, error) {
	related, ok := p.bySlug[spec.Resource]
	if !ok || label == "" || len(label) > maxLabel {
		return label, nil
	}
	key := spec.Name + "\x00" + label
	if id, ok := found.ids[key]; ok {
		return id, nil
	}
	if found.missed > importMaxMisses {
		return label, nil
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
	// An id is no miss, however many rows give one: past importMaxMisses the
	// file is not read on.
	isID, err := related.exists(r, related, lg.CleanText(label))
	if err != nil {
		return nil, err
	}
	if isID {
		found.ids[key] = label
	} else {
		found.missed++
	}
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
