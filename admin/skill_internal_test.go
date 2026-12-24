package admin

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The agent skill is how AI agents learn the panel, so it must name only
// what exists and must name everything a user builds with. These tests
// read the packages' source and hold SKILL.md to both.

// skillPackages are the packages whose API the skill teaches, by the name
// an app writes before the dot.
var skillPackages = map[string]string{
	"admin":  ".",
	"field":  "field",
	"column": "column",
	"filter": "filter",
	"action": "action",
	"widget": "widget",
	"page":   "page",
}

// notTaught are exported functions an app does not write itself.
var notTaught = map[string]bool{
	"admin.AgentSkill":      true, // what admin:skills copies: this file
	"admin.TOTPCode":        true, // for tests that sign in with two-factor
	"admin.PassedTwoFactor": true, // called by the panel's own sign-in
	"admin.MediaOfMany":     true, // MediaOf for a list; the docs have it
	"admin.TagsOf":          true, // shared tags from code; the docs have it
	"column.BadgeTones":     true, // the tones Tones takes; the skill names them
}

// otherMethods are methods the skill calls on Laravel for Go's types and
// on the official plugins, which live in other modules.
var otherMethods = map[string]bool{
	"WhereEq": true, "WhereIn": true, "Update": true, // model.Builder
	"AssertOK": true, "AssertJSONPath": true, "AssertUnprocessable": true, // tests client
	"GetJSON": true, "PostJSON": true,
	"Skip": true, "Allow": true, "Action": true, // health, impersonate
	"Show": true, "Until": true, "Title": true, "Tone": true, // calendar
	"Listeners": true, // laravel.Registrar
	"New":       true,
}

type goAPI struct {
	names   map[string]map[string]bool // package → its exported top-level names
	funcs   map[string][]string        // package → its exported functions
	methods map[string]bool            // every exported method name
	in      map[string]map[string]bool // package → its exported method names
	fields  map[string]map[string]bool // admin type → its fields
	of      map[string][]string        // admin type → its exported methods
	options map[string][]string        // package → methods that return their own type: a field's or an action's options
}

func readAPI(t *testing.T) goAPI {
	t.Helper()
	api := goAPI{names: map[string]map[string]bool{}, funcs: map[string][]string{}, methods: map[string]bool{}, in: map[string]map[string]bool{}, fields: map[string]map[string]bool{}, of: map[string][]string{}, options: map[string][]string{}}
	for pkg, dir := range skillPackages {
		api.names[pkg] = map[string]bool{}
		api.in[pkg] = map[string]bool{}
		fset := token.NewFileSet()
		paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if !d.Name.IsExported() {
						continue
					}
					if d.Recv != nil {
						api.methods[d.Name.Name] = true
						api.in[pkg][d.Name.Name] = true
						if res := d.Type.Results; res != nil && len(res.List) == 1 && receiver(res.List[0].Type) == receiver(d.Recv.List[0].Type) {
							api.options[pkg] = append(api.options[pkg], d.Name.Name)
						}
						if pkg == "admin" {
							api.of[receiver(d.Recv.List[0].Type)] = append(api.of[receiver(d.Recv.List[0].Type)], d.Name.Name)
						}
						continue
					}
					api.names[pkg][d.Name.Name] = true
					api.funcs[pkg] = append(api.funcs[pkg], d.Name.Name)
				case *ast.GenDecl:
					for _, s := range d.Specs {
						switch s := s.(type) {
						case *ast.TypeSpec:
							api.names[pkg][s.Name.Name] = true
							st, ok := s.Type.(*ast.StructType)
							if pkg != "admin" || !ok {
								continue
							}
							api.fields[s.Name.Name] = map[string]bool{}
							for _, fl := range st.Fields.List {
								for _, n := range fl.Names {
									api.fields[s.Name.Name][n.Name] = true
								}
							}
						case *ast.ValueSpec:
							for _, n := range s.Names {
								api.names[pkg][n.Name] = true
							}
						}
					}
				}
			}
		}
	}
	return api
}

func readSkill(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(".agents", "skills", "admin-panel", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSkillNamesOnlyWhatExists(t *testing.T) {
	api, skill := readAPI(t), readSkill(t)

	for _, m := range regexp.MustCompile(`\b(admin|field|column|filter|action|widget|page)\.([A-Z]\w*)`).FindAllStringSubmatch(skill, -1) {
		if !api.names[m[1]][m[2]] {
			t.Errorf("SKILL.md names %s.%s, which package %s does not have", m[1], m[2], m[1])
		}
	}
	// A chain on a package's constructor, column.Text("name").Sortable(),
	// calls methods of that package's types.
	for _, m := range regexp.MustCompile(`\b(field|column|filter|action|widget|page)\.[A-Z]\w*\(`).FindAllStringSubmatchIndex(skill, -1) {
		pkg := skill[m[2]:m[3]]
		for _, method := range chain(skill[m[1]-1:]) {
			if !api.in[pkg][method] {
				t.Errorf("SKILL.md calls .%s() on a %s value; package %s has no such method", method, pkg, pkg)
			}
		}
	}
	// Any other method chained on a call.
	for _, m := range regexp.MustCompile(`\)\.([A-Z]\w*)\(`).FindAllStringSubmatch(skill, -1) {
		if !api.methods[m[1]] && !otherMethods[m[1]] {
			t.Errorf("SKILL.md calls .%s(), which no type of the panel has", m[1])
		}
	}
	// Config fields, set as c.Name = … or written admin.Config.Name.
	for _, m := range regexp.MustCompile(`(?:\bc\.([A-Z]\w*)\s*=[^=]|admin\.Config\.([A-Z]\w*))`).FindAllStringSubmatch(skill, -1) {
		if name := m[1] + m[2]; !api.fields["Config"][name] {
			t.Errorf("SKILL.md sets Config.%s, which admin.Config does not have", name)
		}
	}
	for _, m := range regexp.MustCompile(`\bMeta\{(\w+):`).FindAllStringSubmatch(skill, -1) {
		if !api.fields["Meta"][m[1]] {
			t.Errorf("SKILL.md sets Meta.%s, which admin.Meta does not have", m[1])
		}
	}
}

// The fields of a struct the skill writes out, as an agent would copy it.
func TestSkillStructsHaveTheirFields(t *testing.T) {
	api, skill := readAPI(t), readSkill(t)
	for _, m := range regexp.MustCompile(`admin\.([A-Z]\w*)\{+([^{}]*)`).FindAllStringSubmatch(skill, -1) {
		fields, ok := api.fields[m[1]]
		if !ok {
			continue
		}
		for _, f := range regexp.MustCompile(`(?:^|, )([A-Z]\w*):`).FindAllStringSubmatch(m[2], -1) {
			if !fields[f[1]] {
				t.Errorf("SKILL.md writes admin.%s{%s: ...}, a field it does not have", m[1], f[1])
			}
		}
	}
}

func TestSkillTeachesEveryPart(t *testing.T) {
	api, skill := readAPI(t), readSkill(t)

	for pkg, funcs := range api.funcs {
		for _, f := range funcs {
			name := pkg + "." + f
			if notTaught[name] || regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).MatchString(skill) {
				continue
			}
			t.Errorf("SKILL.md does not mention %s; teach it there, or list it in notTaught with the reason", name)
		}
	}
	for _, typ := range []string{"Config", "Meta"} {
		var missing []string
		for f := range api.fields[typ] {
			if !regexp.MustCompile(`\b` + f + `\b`).MatchString(skill) {
				missing = append(missing, f)
			}
		}
		slices.Sort(missing)
		if len(missing) > 0 {
			t.Errorf("SKILL.md does not mention admin.%s's %s", typ, strings.Join(missing, ", "))
		}
	}
	for pkg, names := range api.options {
		for _, name := range names {
			if !regexp.MustCompile(`\b` + name + `\b`).MatchString(skill) {
				t.Errorf("SKILL.md does not mention .%s(), an option of package %s", name, pkg)
			}
		}
	}
	for _, name := range api.of["Registry"] {
		if !regexp.MustCompile(`\b` + name + `\b`).MatchString(skill) {
			t.Errorf("SKILL.md does not mention the plugin Registry's %s", name)
		}
	}
}

// receiver is the type name of a method's receiver: Registry for
// *Registry, Base for Base[T].
func receiver(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.StarExpr:
		return receiver(e.X)
	case *ast.IndexExpr:
		return receiver(e.X)
	case *ast.IndexListExpr:
		return receiver(e.X)
	case *ast.Ident:
		return e.Name
	}
	return ""
}

// chain returns the methods called one after another on the call that
// opens s: for (a, b(c)).X().Y(d) it is X and Y.
func chain(s string) []string {
	var methods []string
	for {
		depth := 0
		end := -1
		for i, r := range s {
			if r == '(' {
				depth++
			} else if r == ')' {
				depth--
				if depth == 0 {
					end = i
					break
				}
			}
		}
		if end < 0 {
			return methods
		}
		m := regexp.MustCompile(`^\.([A-Z]\w*)\(`).FindStringSubmatch(s[end+1:])
		if m == nil {
			return methods
		}
		methods = append(methods, m[1])
		s = s[end+1+len(m[0])-1:]
	}
}
