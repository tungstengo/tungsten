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
	"sort"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Field is one model field as the generator sees it.
type Field struct {
	Column string
	GoType string // e.g. "string", "*time.Time", "int64"
}

// Model is a parsed model struct.
type Model struct {
	Name   string
	Fields []Field
}

// Models parses the Go files in dir and returns every model struct in
// them: a struct with an ID field, in the order the files declare them.
func Models(dir string) ([]Model, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var out []Model
	for _, path := range files {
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
				m, _ := structIn(file, ts.Name.Name)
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
	fset := token.NewFileSet()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return Model{}, err
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return Model{}, err
		}
		file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
		if err != nil {
			return Model{}, err
		}
		if m, ok := structIn(file, name); ok {
			return m, nil
		}
	}
	return Model{}, fmt.Errorf("no struct %s in %s", name, dir)
}

func structIn(file *ast.File, name string) (Model, bool) {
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
			m := Model{Name: name}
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
				for _, n := range f.Names {
					if !n.IsExported() {
						continue
					}
					col := dbName
					if col == "" {
						col = lg.SnakeCase(n.Name)
					}
					m.Fields = append(m.Fields, Field{Column: col, GoType: typeString(f.Type)})
				}
			}
			return m, true
		}
	}
	return Model{}, false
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
	}
	return "?"
}

// Options shape the generated file.
type Options struct {
	// Package is the generated file's package name, e.g. "panel".
	Package string
	// ModelsImport is the models package's import path, e.g. "app/models".
	ModelsImport string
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
	}

	searchable := false
	for _, f := range m.Fields {
		kind := classify(f)
		col, input, filter := kind.column, kind.field, kind.filter
		if f.Column == "created_at" {
			data.DefaultSort = "-created_at"
		}
		if kind.text && !searchable {
			col += ".Sortable().Searchable()"
			searchable = true
		}
		if col != "" {
			data.Columns = append(data.Columns, fmt.Sprintf(col, f.Column))
		}
		if input != "" {
			required := !strings.HasPrefix(f.GoType, "*") && kind.required
			if required {
				input += ".Required()"
			}
			input = fmt.Sprintf(input, f.Column)
			// A user's email signs them in: two accounts may not share it.
			if m.Name == "User" && f.Column == "email" {
				input += fmt.Sprintf(".Unique(%q, %q)", data.Slug, f.Column)
			}
			data.Fields = append(data.Fields, input)
		}
		if filter != "" {
			data.Filters = append(data.Filters, fmt.Sprintf(filter, f.Column))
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

type kind struct {
	column, field, filter string // format strings taking the column name
	text, required        bool
	imports               string
}

// classify guesses a field's column, input and filter from its column name
// and Go type. An empty part means "leave it out".
func classify(f Field) kind {
	name, typ := f.Column, strings.TrimPrefix(f.GoType, "*")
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
		return kind{}
	case name == "created_at":
		return kind{column: `column.Date(%q).Since().Sortable()`, filter: `filter.DateRange(%q)`}
	case name == "updated_at" || name == "deleted_at" || name == "remember_token":
		return kind{}
	case strings.HasSuffix(name, "_id") && isInt(typ):
		related := Plural(strings.TrimSuffix(name, "_id"))
		return kind{
			column:   `column.BelongsTo(%q, "` + related + `")`,
			field:    `field.BelongsTo(%q, "` + related + `")`,
			filter:   `filter.BelongsTo(%q, "` + related + `")`,
			required: true,
		}
	case typ == "bool":
		return kind{column: `column.Boolean(%q)`, field: `field.Toggle(%q)`, filter: `filter.Boolean(%q)`}
	case typ == "time.Time":
		if strings.HasSuffix(name, "_on") || has("date", "birthday") {
			return kind{column: `column.Date(%q).Sortable()`, field: `field.Date(%q)`, filter: `filter.DateRange(%q)`, required: true}
		}
		return kind{column: `column.Date(%q).Sortable()`, field: `field.DateTime(%q)`, filter: `filter.DateRange(%q)`, required: true}
	case isInt(typ) || typ == "float64" || typ == "float32":
		return kind{column: `column.Number(%q).Sortable()`, field: `field.Number(%q)`, required: true}
	case typ == "string":
		switch {
		case has("password"):
			// Asked for on create; an edit left blank keeps the stored one.
			return kind{field: `field.Password(%q).Min(8)`, required: true}
		case has("secret", "token"):
			return kind{field: `field.Password(%q)`}
		case has("email"):
			return kind{column: `column.Text(%q)`, field: `field.Email(%q)`, required: true}
		case has("logo", "image", "photo", "avatar", "picture", "thumbnail", "cover"):
			return kind{column: `column.Image(%q)`, field: `field.File(%q).Image()`}
		case has("file", "attachment", "document"):
			return kind{field: `field.File(%q)`}
		case has("body", "content", "description", "notes", "bio", "summary", "excerpt", "address"):
			return kind{field: `field.Textarea(%q)`, required: true}
		default:
			return kind{column: `column.Text(%q)`, field: `field.Text(%q).Max(255)`, text: true, required: true}
		}
	}
	// Unknown types (JSON, embedded structs, …) are left for the developer...
	return kind{}
}

func isInt(t string) bool {
	switch t {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return true
	}
	return false
}

// Plural makes a simple English plural, enough for resource names:
// Company → Companies, Category → Categories, Box → Boxes, Post → Posts.
func Plural(s string) string {
	lower := strings.ToLower(s)
	switch {
	case strings.HasSuffix(lower, "y") && len(s) > 1 && !strings.ContainsRune("aeiou", rune(lower[len(lower)-2])):
		return s[:len(s)-1] + matchCase(s, "ies")
	case strings.HasSuffix(lower, "s"), strings.HasSuffix(lower, "x"), strings.HasSuffix(lower, "z"),
		strings.HasSuffix(lower, "ch"), strings.HasSuffix(lower, "sh"):
		return s + matchCase(s, "es")
	}
	return s + matchCase(s, "s")
}

func matchCase(s, suffix string) string {
	if r := []rune(s); len(r) > 1 && unicode.IsUpper(r[len(r)-1]) && unicode.IsUpper(r[len(r)-2]) {
		return strings.ToUpper(suffix)
	}
	return suffix
}

func humanize(snake string) string {
	s := strings.ReplaceAll(snake, "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

type view struct {
	Package, ModelsImport, Model, Type, Slug, Label, Singular, DefaultSort string
	Columns, Fields, Filters, Imports                                      []string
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

// {{.Type}} is the admin panel resource for models.{{.Model}}. Generated by
// admin:resource: review the guesses, then list {{.Package}}.{{.Type}}{} in
// admin.Config.Resources.
type {{.Type}} struct{ admin.Base[models.{{.Model}}] }

func ({{.Type}}) Meta() admin.Meta {
	return admin.Meta{
		Slug:     "{{.Slug}}",
		Label:    "{{.Label}}",
		Singular: "{{.Singular}}",
{{- if .DefaultSort}}
		DefaultSort: "{{.DefaultSort}}",
{{- end}}
	}
}

func ({{.Type}}) Table() []column.Column {
	return []column.Column{
{{- range .Columns}}
		{{.}},
{{- end}}
	}
}

func ({{.Type}}) Form() []field.Field {
	return []field.Field{
{{- range .Fields}}
		{{.}},
{{- end}}
	}
}
{{- if .Filters}}

func ({{.Type}}) Filters() []filter.Filter {
	return []filter.Filter{
{{- range .Filters}}
		{{.}},
{{- end}}
	}
}
{{- end}}
`))
