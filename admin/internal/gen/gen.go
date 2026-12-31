// Package gen writes a starting admin resource for a model struct, guessing
// each field's input, column and filter from its Go type and name.
package gen

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/str"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Field is one model field as the generator sees it.
type Field struct {
	Column string
	GoType string // e.g. "string", "*time.Time", "int64"
	// Kind is the basic type behind a type the models package names itself
	// (type Cents int64), else "".
	Kind string
	// Choices are the constants of a named string type, in order.
	Choices []Choice
	// Hidden says that the model's author keeps the field out of its JSON.
	Hidden bool
}

// Choice is one constant of a named string type: ProductDraft = "draft".
type Choice struct{ Const, Value string }

// Model is a parsed model struct.
type Model struct {
	Name   string
	Fields []Field
	// Table is the name its TableName method answers. ownTable is set when
	// it has one, even one whose answer only the running app knows.
	Table    string
	ownTable bool
}

// Models parses the Go files in dir and returns every model struct in
// them: a struct with an ID field, in the order the files declare them.
func Models(dir string) ([]Model, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	parsed, err := parseAll(files)
	if err != nil {
		return nil, err
	}
	named := namedTypes(parsed)
	var out []Model
	for _, file := range parsed {
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts := spec.(*ast.TypeSpec)
				if _, isStruct := ts.Type.(*ast.StructType); !isStruct || !ts.Name.IsExported() {
					continue
				}
				m, _ := structIn(file, ts.Name.Name, named)
				if named.shared(m) {
					continue
				}
				named.resolve(&m)
				for _, f := range m.Fields {
					if f.Column == "id" {
						out = append(out, m)
						break
					}
				}
			}
		}
	}
	return out, nil
}

// FindModel parses the Go files in dir and returns the struct named name.
func FindModel(dir, name string) (Model, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return Model{}, err
	}
	parsed, err := parseAll(files)
	if err != nil {
		return Model{}, err
	}
	named := namedTypes(parsed)
	for _, file := range parsed {
		if m, ok := structIn(file, name, named); ok {
			named.resolve(&m)
			return m, nil
		}
	}
	return Model{}, fmt.Errorf("no struct %s in %s", name, dir)
}

// parseAll parses the files that are not tests.
func parseAll(paths []string) ([]*ast.File, error) {
	fset := token.NewFileSet()
	var out []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	return out, nil
}

// named is what the models package says about its own types.
type named struct {
	kinds    map[string]string // ProductStatus → string
	choices  map[string][]Choice
	structs  map[string]*ast.StructType
	embedded map[string]bool   // the structs that another one embeds
	tables   map[string]string // what TableName answers, "" when it is worked out
	texts    map[string]string // the string constants, for a TableName that names one
}

// namedTypes finds the types declared over a basic one, the string constants
// of each and the structs, whichever file holds them.
func namedTypes(files []*ast.File) named {
	out := named{
		kinds: map[string]string{}, choices: map[string][]Choice{}, structs: map[string]*ast.StructType{},
		embedded: map[string]bool{}, tables: map[string]string{}, texts: map[string]string{},
	}
	var tableNames []*ast.FuncDecl
	for _, file := range files {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "TableName" && fn.Recv != nil && len(fn.Recv.List) == 1 {
				tableNames = append(tableNames, fn)
			}
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gd.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if id, ok := s.Type.(*ast.Ident); ok && isBasic(id.Name) {
						out.kinds[s.Name.Name] = id.Name
					}
					if st, ok := s.Type.(*ast.StructType); ok {
						out.structs[s.Name.Name] = st
						for _, f := range st.Fields.List {
							if len(f.Names) == 0 {
								out.embedded[typeString(f.Type)] = true
							}
						}
					}
				case *ast.ValueSpec:
					if gd.Tok == token.CONST {
						out.addConstants(s)
					}
				}
			}
		}
	}
	for _, fn := range tableNames {
		out.tables[strings.TrimPrefix(typeString(fn.Recv.List[0].Type), "*")] = out.answer(fn)
	}
	return out
}

// answer is the text a function without a condition returns: written there,
// or a constant of the package.
func (n named) answer(fn *ast.FuncDecl) string {
	if fn.Body == nil || len(fn.Body.List) != 1 {
		return ""
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return ""
	}
	switch v := ret.Results[0].(type) {
	case *ast.BasicLit:
		text, _ := strconv.Unquote(v.Value)
		return text
	case *ast.Ident:
		return n.texts[v.Name]
	}
	return ""
}

// shared tells a struct that only holds what several models have in common,
// such as their ID and CreatedAt, from a model: another struct embeds it, and
// it has nothing of its own to show.
func (n named) shared(m Model) bool {
	return n.embedded[m.Name] && !slices.ContainsFunc(m.Fields, func(f Field) bool {
		return f.Column != "id" && !strings.HasSuffix(f.Column, "_id") && !strings.HasSuffix(f.Column, "_at")
	})
}

// addConstants keeps a constant written as A T = "a" or A = T("a").
func (n named) addConstants(s *ast.ValueSpec) {
	for i, name := range s.Names {
		if i >= len(s.Values) {
			continue
		}
		if lit, ok := s.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			n.texts[name.Name], _ = strconv.Unquote(lit.Value)
		}
		if !name.IsExported() {
			continue
		}
		typ, value := s.Type, s.Values[i]
		if call, ok := value.(*ast.CallExpr); ok && typ == nil && len(call.Args) == 1 {
			typ, value = call.Fun, call.Args[0]
		}
		id, isNamed := typ.(*ast.Ident)
		lit, isLit := value.(*ast.BasicLit)
		if !isNamed || !isLit || lit.Kind != token.STRING {
			continue
		}
		// A second name for a value, as DefaultRole for RoleMember, is no
		// second choice, and no second key of the labels.
		taken := func(c Choice) bool { v, _ := strconv.Unquote(lit.Value); return c.Value == v }
		if v, err := strconv.Unquote(lit.Value); err == nil && v != "" && !slices.ContainsFunc(n.choices[id.Name], taken) {
			n.choices[id.Name] = append(n.choices[id.Name], Choice{Const: name.Name, Value: v})
		}
	}
}

func (n named) resolve(m *Model) {
	for i, f := range m.Fields {
		typ := strings.TrimPrefix(f.GoType, "*")
		if kind := n.kinds[typ]; kind != "" {
			m.Fields[i].Kind = kind
			if kind == "string" {
				m.Fields[i].Choices = n.choices[typ]
			}
		}
	}
}

func isBasic(t string) bool {
	return t == "string" || t == "bool" || t == "float64" || t == "float32" || isInt(t)
}

// structIn reads the struct named name, with the columns of the package's
// structs it embeds.
func structIn(file *ast.File, name string, all named) (Model, bool) {
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts := spec.(*ast.TypeSpec)
			st, ok := ts.Type.(*ast.StructType)
			if !ok || ts.Name.Name != name {
				continue
			}
			table, own := all.tables[name]
			return Model{Name: name, Table: table, ownTable: own, Fields: all.columns(st, []string{name})}, true
		}
	}
	return Model{}, false
}

// columns are the struct's columns. within are the structs it stands in: a
// type cannot embed itself, but what does not compile is parsed all the same.
func (n named) columns(st *ast.StructType, within []string) []Field {
	var out []Field
	for _, f := range st.Fields.List {
		tag := ""
		if f.Tag != nil {
			tag, _ = strconv.Unquote(f.Tag.Value)
		}
		st := reflect.StructTag(tag)
		if st.Get("model") != "" {
			continue // a relationship, not a column
		}
		dbName, _, _ := strings.Cut(st.Get("db"), ",")
		if dbName == "-" {
			continue
		}
		if id, ok := f.Type.(*ast.Ident); ok && len(f.Names) == 0 && st.Get("db") == "" && id.IsExported() {
			if inner := n.structs[id.Name]; inner != nil && !slices.Contains(within, id.Name) {
				out = append(out, n.columns(inner, append(slices.Clone(within), id.Name))...)
			}
		}
		for _, name := range f.Names {
			if !name.IsExported() {
				continue
			}
			col := dbName
			if col == "" {
				col = lg.SnakeCase(name.Name)
			}
			out = append(out, Field{Column: col, GoType: typeString(f.Type), Hidden: st.Get("json") == "-"})
		}
	}
	return out
}

func typeString(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + typeString(t.X)
	case *ast.SelectorExpr:
		return typeString(t.X) + "." + t.Sel.Name
	case *ast.ArrayType:
		return "[]" + typeString(t.Elt)
	case *ast.IndexExpr: // a generic type, such as crypt.Encrypted[string]
		return typeString(t.X) + "[" + typeString(t.Index) + "]"
	}
	return "?"
}

// Options shape the generated file.
type Options struct {
	// Package is the generated file's package name, e.g. "panel".
	Package string
	// ModelsImport is the models package's import path, e.g. "app/models".
	ModelsImport string
	// Linked tells whether the panel will have a resource with the slug,
	// for a parent_id or author_id that no model is named after: a picker
	// of a resource that is not there stops the app. Nil takes every guess.
	Linked func(slug string) bool
	// Models are all the app's models, whose resources share a package with
	// this one: no two may give their options one name.
	Models []Model
	// Listed says that the caller lists the resource in the panel itself,
	// as the installer does; the file otherwise asks the developer to.
	Listed bool
}

// Slugs are the slugs the models' resources get.
func Slugs(models []Model) []string {
	var out []string
	for _, m := range models {
		if len(m.Fields) > 0 {
			out = append(out, Plural(lg.SnakeCase(m.Name)))
		}
	}
	return out
}

// Resource returns the Go source of a resource for m.
func Resource(m Model, opts Options) ([]byte, error) {
	if len(m.Fields) == 0 {
		return nil, errors.New("the model has no columns")
	}

	data := view{
		Package:      opts.Package,
		ModelsImport: opts.ModelsImport,
		Model:        m.Name,
		Type:         Plural(m.Name),
		Slug:         Plural(lg.SnakeCase(m.Name)),
		Label:        humanize(Plural(lg.SnakeCase(m.Name))),
		Singular:     strings.ToLower(humanize(lg.SnakeCase(m.Name))),
		Icon:         iconFor(lg.SnakeCase(m.Name)),
		Listed:       opts.Listed,
	}

	searchable := false
	source := slugSource(m)
	for _, f := range m.Fields {
		kind := classify(f)
		// A password is asked for and never shown, whatever its tag.
		hidden := f.Hidden && !kind.password
		switch {
		case kind.related != "" && opts.Linked != nil && !opts.Linked(kind.related):
			kind = plainLink(f.Column, data.Slug)
		case len(f.Choices) > 0 && !hidden:
			kind = data.addChoices(f, optionsName(m, f, opts.Models))
		case f.Column == "slug" && kind.text && source != "":
			// An address names one record, and follows the name until edited.
			kind = kindOf{
				column: `column.Text(%q)`, required: true,
				field: unique(m, "slug", `field.Slug(%q, "`+source+`").Max(255)`),
			}
		case kind.unknown:
			// Never left out in silence: the developer would not know.
			note := fmt.Sprintf("// %s (%s): no guess for this type; add it by hand.", f.Column, f.GoType)
			data.Columns = append(data.Columns, note)
			data.Fields = append(data.Fields, note)
			continue
		}
		col, input, filter := kind.column, kind.field, kind.filter
		switch {
		case f.Column == "created_at":
			data.DefaultSort = "-created_at"
		case f.Column == "deleted_at" && f.GoType == "*time.Time":
			// The app keeps what it deletes: so does the panel, which would
			// otherwise list those rows and delete the others for good.
			data.SoftDeletes = true
		}
		if hidden {
			// The model's author keeps it from readers: so do the list and
			// the filters, and the form until the developer says otherwise.
			if input != "" {
				guess := input[strings.LastIndex(input, "\n")+1:]
				data.Fields = append(data.Fields, fmt.Sprintf("// %s is json:\"-\" in the model, so the panel leaves it out. For the form to set it: %s", f.Column, fmt.Sprintf(strings.TrimSpace(guess), f.Column)))
			}
			continue
		}
		if kind.text && !searchable {
			col += ".Sortable().Searchable()"
			searchable = true
		}
		if col != "" {
			data.Columns = append(data.Columns, fmt.Sprintf(col, f.Column)+",")
		}
		if input != "" {
			required := !strings.HasPrefix(f.GoType, "*") && kind.required
			if required {
				input += ".Required()"
			}
			input = fmt.Sprintf(input, f.Column)
			// A user's email signs them in: two accounts may not share it.
			if m.Name == "User" && f.Column == "email" {
				input = unique(m, f.Column, input)
			}
			data.Fields = append(data.Fields, input+",")
		}
		if filter != "" {
			data.Filters = append(data.Filters, fmt.Sprintf(filter, f.Column)+",")
		}
		if kind.imports != "" {
			data.addImport(kind.imports)
		}
	}
	if len(data.Filters) > 0 {
		data.addImport("filter")
	}
	sort.Strings(data.Imports)

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	src, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("formatting generated code: %w\n%s", err, buf.Bytes())
	}
	return src, nil
}

// plainLink is the guess for an id with no model of its name: the number it
// is, and in the form what to write for a picker.
func plainLink(column, own string) kindOf {
	resource := "users" // author_id, created_by_id
	if column == "parent_id" {
		resource = own
	}
	return kindOf{
		column:   `column.Number(%q)`,
		field:    "// No model is named after " + column + ". If it is one of the " + resource + ", say: field.BelongsTo(\"" + column + "\", \"" + resource + "\")\n\t\t" + `field.Number(%q)`,
		required: true,
	}
}

type kindOf struct {
	column, field, filter string // format strings taking the column name
	related               string // the resource a BelongsTo guess picks from
	text, required        bool
	password              bool // the user's own: asked for in the form
	imports               string
	unknown               bool
}

// moneyNote goes above a Money guess, which is wrong for whole amounts.
const moneyNote = "// Integer cents shown as money, in dollars by guess: name your currency, or use Number for whole amounts.\n\t\t"

// statusNote goes above a status that is any text: what it may hold is not
// in its type.
const statusNote = "// One of a few words? Say so with field.Select and .Options here, and column.Badge in the list.\n\t\t"

// slugSource is the text column a slug is made from.
func slugSource(m Model) string {
	for _, name := range []string{"name", "title"} {
		for _, f := range m.Fields {
			if f.Column == name && strings.TrimPrefix(f.GoType, "*") == "string" {
				return name
			}
		}
	}
	return ""
}

// classify guesses a field's column, input and filter from its column name
// and Go type. An empty part means "leave it out".
func classify(f Field) kindOf {
	name, typ := f.Column, strings.TrimPrefix(f.GoType, "*")
	if f.Kind != "" {
		typ = f.Kind
	}
	has := func(words ...string) bool {
		for _, w := range words {
			if name == w || strings.HasSuffix(name, "_"+w) || strings.HasPrefix(name, w+"_") {
				return true
			}
		}
		return false
	}

	switch {
	case name == "id":
		return kindOf{}
	case name == "created_at":
		return kindOf{column: `column.Date(%q).Since().Sortable()`, filter: `filter.DateRange(%q)`}
	case name == "updated_at" || name == "deleted_at" || name == "remember_token",
		strings.HasSuffix(typ, "[auth.TwoFactorCredentials]"): // Laravel's two-factor secret
		return kindOf{}
	case strings.HasSuffix(name, "_id") && isInt(typ):
		related := Plural(strings.TrimSuffix(name, "_id"))
		return kindOf{
			column:   `column.BelongsTo(%q, "` + related + `")`,
			field:    `field.BelongsTo(%q, "` + related + `")`,
			filter:   `filter.BelongsTo(%q, "` + related + `")`,
			related:  related,
			required: true,
		}
	case typ == "bool":
		return kindOf{column: `column.Boolean(%q)`, field: `field.Toggle(%q)`, filter: `filter.Boolean(%q)`}
	case typ == "time.Time" || typ == "date.Date": // the second is Laravel's calendar day
		if typ == "date.Date" || strings.HasSuffix(name, "_on") || has("date", "birthday") {
			return kindOf{column: `column.Date(%q).Sortable()`, field: `field.Date(%q)`, filter: `filter.DateRange(%q)`, required: true}
		}
		return kindOf{column: `column.Date(%q).Sortable()`, field: `field.DateTime(%q)`, filter: `filter.DateRange(%q)`, required: true}
	case isInt(typ) && has("price", "amount", "cost", "fee", "subtotal", "cents"):
		return kindOf{
			column:   moneyNote + `column.Money(%q).Currency("USD").Sortable()`,
			field:    moneyNote + `field.Money(%q).Currency("USD")`,
			required: true,
		}
	case isInt(typ) || typ == "float64" || typ == "float32" || typ == "numeric.Decimal":
		return kindOf{column: `column.Number(%q).Sortable()`, field: `field.Number(%q)`, required: true}
	case typ == "string":
		switch {
		case has("password"):
			// Asked for on create; an edit left blank keeps the stored one.
			// The one a user signs in with goes by these names.
			own := name == "password" || name == "password_hash" || name == "hashed_password"
			return kindOf{field: `field.Password(%q).Min(8)`, required: true, password: own}
		case has("secret", "token"):
			return kindOf{field: `field.Password(%q)`}
		case has("email"):
			return kindOf{column: `column.Text(%q)`, field: `field.Email(%q)`, required: true}
		case has("logo", "image", "photo", "avatar", "picture", "thumbnail", "cover"):
			return kindOf{column: `column.Image(%q)`, field: `field.File(%q).Image()`}
		case has("file", "attachment", "document"):
			return kindOf{field: `field.File(%q)`}
		case has("status"):
			return kindOf{column: `column.Text(%q)`, field: statusNote + `field.Text(%q).Max(255)`, text: true, required: true}
		case has("body", "content", "description", "notes", "bio", "summary", "excerpt", "address"):
			return kindOf{field: `field.Textarea(%q)`, required: true}
		default:
			return kindOf{column: `column.Text(%q)`, field: `field.Text(%q).Max(255)`, text: true, required: true}
		}
	}
	// Unknown types (JSON, embedded structs, …) are left for the developer, with
	// a comment in their place.
	return kindOf{unknown: true}
}

func isInt(t string) bool {
	switch t {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return true
	}
	return false
}

// Plural is a resource's name for a model's: Company → Companies. It is
// Laravel for Go's plural, which names the model's table too: Person →
// People, Feedback → Feedback.
func Plural(s string) string { return str.Plural(s) }

func humanize(snake string) string {
	s := strings.ReplaceAll(snake, "_", " ")
	if s == "" {
		return s
	}
	first, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(first)) + s[size:]
}

// icons guesses a menu icon from a word of the model's name; the panel's
// icon set has them all.
var icons = []struct{ words, icon string }{
	{"user member customer client staff employee author person account admin", "users"},
	{"post article page blog story", "file-text"},
	{"product item variant", "package"},
	{"order sale purchase", "receipt"},
	{"category", "tags"},
	{"tag label", "tag"},
	{"company organization organisation business team", "building"},
	{"invoice bill", "invoice"},
	{"payment transaction charge refund", "credit-card"},
	{"comment message chat reply", "message-square"},
	{"event booking appointment reservation meeting schedule", "calendar"},
	{"task todo issue ticket", "list-checks"},
	{"project", "folder"},
	{"image photo picture media gallery", "image"},
	{"file document attachment upload", "file"},
	{"setting preference option", "settings"},
	{"coupon voucher discount promotion", "coupon"},
	{"course lesson student school", "graduation-cap"},
	{"car vehicle", "car"},
	{"location address place store branch shop", "map-pin"},
	{"job position vacancy", "briefcase"},
	{"review rating", "star"},
	{"notification alert", "bell"},
	{"subscription plan", "wallet"},
	{"shipment delivery", "truck"},
	{"log", "file-text"},
}

// iconFor is the icon for a model's snake-case name: the first table row
// with a word the name holds, else layers.
func iconFor(name string) string {
	parts := strings.Split(name, "_")
	for _, row := range icons {
		for _, w := range strings.Fields(row.words) {
			if slices.Contains(parts, w) {
				return row.icon
			}
		}
	}
	return "layers"
}

type view struct {
	Package, ModelsImport, Model, Type, Slug, Label, Singular, Icon, DefaultSort string
	Columns, Fields, Filters, Imports                                            []string
	Choices                                                                      []choiceList
	SoftDeletes, Listed                                                          bool
}

// choiceList is the options of one named string type, which its badge,
// Select and filter share.
type choiceList struct {
	Var     string
	Choices []labelled
}

type labelled struct{ Const, Label string }

// addChoices declares the field's options and returns its badge, Select and
// filter. name is what the options are called.
func (v *view) addChoices(f Field, name string) kindOf {
	list := choiceList{Var: name}
	for _, c := range f.Choices {
		list.Choices = append(list.Choices, labelled{Const: c.Const, Label: humanize(strings.ReplaceAll(c.Value, "-", "_"))})
	}
	v.Choices = append(v.Choices, list)
	return kindOf{
		column:   `column.Badge(%q).Map(` + name + `Labels)`,
		field:    `field.Select(%q).Options(` + name + `Options)`,
		filter:   `filter.Select(%q).Options(` + name + `Options)`,
		required: true,
	}
}

// optionsName is the start of the variables that hold a column's options:
// orderStatus. Order's item_status and OrderItem's status would both be
// orderItemStatus, and are itemStatusOfOrder and statusOfOrderItem.
func optionsName(m Model, f Field, models []Model) string {
	name := m.Name + camel(f.Column)
	for _, other := range models {
		if other.Name != m.Name && slices.ContainsFunc(other.Fields, func(o Field) bool {
			return len(o.Choices) > 0 && other.Name+camel(o.Column) == name
		}) {
			name = camel(f.Column) + "Of" + m.Name
			break
		}
	}
	return strings.ToLower(name[:1]) + name[1:]
}

// unique adds the rule that no other record has the column's value. A table
// the model names in code that is not plain text is not known here, and is
// left for the developer.
func unique(m Model, column, input string) string {
	table := m.Table
	if !m.ownTable {
		table = Plural(lg.SnakeCase(m.Name))
	}
	if table == "" {
		return "// Two records may share this until you add .Unique with the table that TableName answers.\n\t\t" + input
	}
	return input + fmt.Sprintf(".Unique(%q, %q)", table, column)
}

// camel is a column's name in Go: order_status → OrderStatus.
func camel(snake string) string {
	var b strings.Builder
	for _, part := range strings.Split(snake, "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

func (v *view) addImport(pkg string) {
	for _, p := range v.Imports {
		if p == pkg {
			return
		}
	}
	v.Imports = append(v.Imports, pkg)
}

var tmpl = template.Must(template.New("resource").Parse(`package {{.Package}}

import (
	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
{{- range .Imports}}
	"github.com/tungstengo/tungsten/admin/{{.}}"
{{- end}}

	"{{.ModelsImport}}"
)
{{range .Choices}}
var {{.Var}}Options = []field.Option{
{{- range .Choices}}
	{Value: string(models.{{.Const}}), Label: {{printf "%q" .Label}}},
{{- end}}
}

var {{.Var}}Labels = map[any]string{
{{- range .Choices}}
	models.{{.Const}}: {{printf "%q" .Label}},
{{- end}}
}
{{end}}
{{if .Listed -}}
// {{.Type}} is the admin panel resource for models.{{.Model}}. Written by the
// installer, which listed it in the panel's Resources: review the guesses.
{{- else -}}
// {{.Type}} is the admin panel resource for models.{{.Model}}. Generated by
// admin:resource: review the guesses, then list {{.Type}}{} in the panel's
// Resources.
{{- end}}
type {{.Type}} struct{ admin.Base[models.{{.Model}}] }

func ({{.Type}}) Meta() admin.Meta {
	return admin.Meta{
		Slug:     "{{.Slug}}",
		Label:    "{{.Label}}",
		Singular: "{{.Singular}}",
		Icon:     "{{.Icon}}",
{{- if .DefaultSort}}
		DefaultSort: "{{.DefaultSort}}",
{{- end}}
{{- if .SoftDeletes}}
		SoftDeletes: true,
{{- end}}
	}
}

func ({{.Type}}) Table() []column.Column {
	return []column.Column{
{{- range .Columns}}
		{{.}}
{{- end}}
	}
}

func ({{.Type}}) Form() []field.Field {
	return []field.Field{
{{- range .Fields}}
		{{.}}
{{- end}}
	}
}
{{- if .Filters}}

func ({{.Type}}) Filters() []filter.Filter {
	return []filter.Filter{
{{- range .Filters}}
		{{.}}
{{- end}}
	}
}
{{- end}}
`))
