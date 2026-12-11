// Package install adds the admin panel to a Laravel for Go app: what
// admin/cmd/install runs. Every step
// leaves what is already there alone, so running it twice changes nothing
// the second time.
package install

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/tungstengo/tungsten/admin/internal/gen"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Options say where and what to install.
type Options struct {
	// Dir is the app's root, where go.mod is.
	Dir string
	// Admin is the panel package's import path.
	Admin string
	// Skill is the agent skill to copy into the app.
	Skill []byte
	// DryRun reports what would change and writes nothing.
	DryRun bool
}

// Report is what Run did (or, with DryRun, would do): one line a step,
// and the warnings that need the developer.
type Report struct {
	Changes  []string
	Warnings []string
}

// Run installs the panel into the app at o.Dir.
func Run(o Options) (Report, error) {
	var rep Report
	module, err := appModule(filepath.Join(o.Dir, "go.mod"))
	if err != nil {
		return rep, err
	}

	models, err := gen.Models(filepath.Join(o.Dir, "models"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return rep, err
	}
	write := func(rel string, src []byte) error {
		rep.Changes = append(rep.Changes, "write "+filepath.ToSlash(rel))
		if o.DryRun {
			return nil
		}
		path := filepath.Join(o.Dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, src, 0o644)
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(o.Dir, rel))
		return err == nil
	}

	// 1. A resource for each model.
	var types []string
	for _, m := range models {
		types = append(types, gen.Plural(m.Name))
		rel := filepath.Join("panel", lg.SnakeCase(gen.Plural(m.Name))+".go")
		if exists(rel) {
			continue
		}
		src, err := gen.Resource(m, gen.Options{Package: "panel", ModelsImport: module + "/models"})
		if err != nil {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("models.%s: no resource written (%v)", m.Name, err))
			types = types[:len(types)-1]
			continue
		}
		if err := write(rel, src); err != nil {
			return rep, err
		}
	}

	// 2. panel/panel.go: the resources and who may use the panel.
	panelFile := filepath.Join("panel", "panel.go")
	if !exists(panelFile) {
		src, err := panelSource(module, o.Admin, types, userOf(models))
		if err != nil {
			return rep, err
		}
		if err := write(panelFile, src); err != nil {
			return rep, err
		}
		if user := userOf(models); user == nil || !user.has("email") {
			rep.Warnings = append(rep.Warnings, "no models.User with an Email field: the panel stays locked until you write CanAccess in panel/panel.go")
		}
	} else {
		rep.Warnings = append(rep.Warnings, "panel/panel.go exists and was left as it is: add any new resources to it yourself")
	}

	// 3. bootstrap/app.go: the panel among the app's packages.
	bootstrap := filepath.Join(o.Dir, "bootstrap", "app.go")
	src, err := os.ReadFile(bootstrap)
	if err != nil {
		return rep, fmt.Errorf("install: %w (run it from a Laravel for Go app's root)", err)
	}
	edited, changed, err := register(src, o.Admin, module+"/panel")
	if err != nil {
		return rep, err
	}
	if changed {
		if err := write(filepath.Join("bootstrap", "app.go"), edited); err != nil {
			return rep, err
		}
	}
	if !bytes.Contains(src, []byte("auth.Session[")) {
		rep.Warnings = append(rep.Warnings, "bootstrap/app.go has no auth.Session middleware: the panel's sign-in needs it (m.Web.Append(auth.Session[models.User]{}))")
	}

	// 4. ADMIN_EMAILS in the env files.
	for _, name := range []string{".env", ".env.example"} {
		path := filepath.Join(o.Dir, name)
		text, err := os.ReadFile(path)
		if err != nil || hasEnvLine(text, "ADMIN_EMAILS") {
			continue
		}
		if len(text) > 0 && !bytes.HasSuffix(text, []byte("\n")) {
			text = append(text, '\n')
		}
		text = append(text, "\n# Who may use the admin panel (comma-separated emails).\nADMIN_EMAILS=\n"...)
		if err := write(name, text); err != nil {
			return rep, err
		}
	}

	// 5. The agent skill.
	skill := filepath.Join(".agents", "skills", "admin-panel", "SKILL.md")
	if len(o.Skill) > 0 && !exists(skill) {
		if err := write(skill, o.Skill); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// appModule reads the module path of a Laravel for Go app's go.mod.
func appModule(goMod string) (string, error) {
	text, err := os.ReadFile(goMod)
	if err != nil {
		return "", fmt.Errorf("install: %w (run it from a Laravel for Go app's root)", err)
	}
	module := ""
	lines := bufio.NewScanner(bytes.NewReader(text))
	for lines.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(lines.Text()), "module "); ok {
			module = strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	if module == "" {
		return "", errors.New("install: go.mod has no module line")
	}
	if !bytes.Contains(text, []byte("go.laravel.com ")) {
		return "", errors.New("install: go.mod does not require go.laravel.com: this is not a Laravel for Go app")
	}
	return module, nil
}

func hasEnvLine(text []byte, key string) bool {
	for line := range strings.SplitSeq(string(text), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), key+"=") {
			return true
		}
	}
	return false
}

type user struct{ fields []string }

func (u *user) has(column string) bool { return u != nil && slices.Contains(u.fields, column) }

// userOf is the User model's columns, or nil without one.
func userOf(models []gen.Model) *user {
	for _, m := range models {
		if m.Name == "User" {
			u := &user{}
			for _, f := range m.Fields {
				if f.GoType == "string" {
					u.fields = append(u.fields, f.Column)
				}
			}
			return u
		}
	}
	return nil
}

var panelTemplate = template.Must(template.New("panel").Parse(`// Package panel is the app's admin panel: its resources and who may use
// it. admin/cmd/install wrote it; it is yours to change.
package panel

import (
{{- if .Emails}}
	"slices"
	"strings"
{{end}}
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"{{.Admin}}"
{{- if .Emails}}

	"{{.Module}}/models"
{{- end}}
)

// Configure sets up the panel: admin.New(panel.Configure) in
// bootstrap/app.go.
func Configure(c *admin.Config) {
{{- if .Emails}}
	// Only signed-in users whose email is in ADMIN_EMAILS (.env,
	// comma-separated) may use the panel; with none listed it stays locked.
	// Replace this with your own rule, a role say, once you have one.
	emails := c.AdminEmails
	c.CanAccess = func(r *web.Request) error {
		u := auth.User[models.User](r)
		return auth.Allow(u != nil && slices.ContainsFunc(emails, func(e string) bool {
			return strings.EqualFold(strings.TrimSpace(e), u.Email)
		}))
	}
{{- if .Name}}
	c.User = func(r *web.Request) admin.UserInfo {
		u := auth.User[models.User](r)
		if u == nil {
			return admin.UserInfo{}
		}
		return admin.UserInfo{Name: u.Name, Email: u.Email}
	}
{{- end}}
{{- else}}
	// The app has no models.User with an Email field to check, so the panel
	// stays locked: return nil for the users who may use it.
	c.CanAccess = func(r *web.Request) error {
		return auth.Deny("The admin panel is locked: write CanAccess in panel/panel.go.")
	}
{{- end}}
	c.Resources = []admin.Resource{ {{- range $i, $t := .Types}}{{if $i}}, {{end}}{{$t}}{}{{end -}} }
}
`))

func panelSource(module, adminPath string, types []string, u *user) ([]byte, error) {
	var b bytes.Buffer
	err := panelTemplate.Execute(&b, map[string]any{
		"Module": module, "Admin": adminPath, "Types": types,
		"Emails": u.has("email"), "Name": u.has("name"),
	})
	if err != nil {
		return nil, err
	}
	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("install: panel.go: %w\n%s", err, b.Bytes())
	}
	return src, nil
}

// register adds admin.New(panel.Configure) to the Packages of the
// laravel.Options literal in a bootstrap/app.go, and the imports it needs.
// It reports false when the panel is already there.
func register(src []byte, adminPath, panelPath string) ([]byte, bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "app.go", src, parser.ParseComments)
	if err != nil {
		return nil, false, fmt.Errorf("install: bootstrap/app.go: %w", err)
	}
	for _, imp := range file.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path == adminPath {
			return src, false, nil // registered already, or by hand
		}
	}
	laravelName := ""
	for _, imp := range file.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path == "go.laravel.com" {
			laravelName = "laravel"
			if imp.Name != nil {
				laravelName = imp.Name.Name
			}
		}
	}
	if laravelName == "" {
		return nil, false, errors.New("install: bootstrap/app.go does not import go.laravel.com")
	}

	var options *ast.CompositeLit
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok || options != nil {
			return options == nil
		}
		if sel, ok := lit.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Options" {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == laravelName {
				options = lit
				return false
			}
		}
		return true
	})
	if options == nil {
		return nil, false, errors.New("install: no laravel.Options literal in bootstrap/app.go")
	}

	offset := func(p token.Pos) int { return fset.Position(p).Offset }
	type insert struct {
		at   int
		text string
	}
	var inserts []insert
	// after adds text as the last element of lit, with the comma the
	// element before it may lack.
	after := func(lit *ast.CompositeLit, text string) {
		if len(lit.Elts) == 0 {
			inserts = append(inserts, insert{offset(lit.Rbrace), "\n" + text + ",\n"})
			return
		}
		end := offset(lit.Elts[len(lit.Elts)-1].End())
		if strings.Contains(string(src[end:offset(lit.Rbrace)]), ",") {
			inserts = append(inserts, insert{offset(lit.Rbrace), text + ",\n"})
		} else {
			inserts = append(inserts, insert{end, ",\n" + text + ",\n"})
		}
	}
	entry := "admin.New(panel.Configure)"
	found := false
	for _, e := range options.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if key, isIdent := kv.Key.(*ast.Ident); !ok || !isIdent || key.Name != "Packages" {
			continue
		}
		list, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			return nil, false, errors.New("install: Packages in bootstrap/app.go is not a list literal; add admin.New(panel.Configure) to it yourself")
		}
		after(list, entry)
		found = true
	}
	if !found {
		after(options, "Packages: []"+laravelName+".Package{"+entry+"}")
	}

	// The imports: the panel's next to the framework's, the app's panel
	// package after the app's last import; gofmt sorts each group.
	var laravelImport, last *ast.ImportSpec
	for _, imp := range file.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path == "go.laravel.com" {
			laravelImport = imp
		}
		last = imp
	}
	inserts = append(inserts,
		insert{offset(laravelImport.End()), "\n\t" + strconv.Quote(adminPath)},
		insert{offset(last.End()), "\n\t" + strconv.Quote(panelPath)})

	slices.SortFunc(inserts, func(a, b insert) int { return b.at - a.at })
	out := append([]byte(nil), src...)
	for _, in := range inserts {
		out = append(out[:in.at], append([]byte(in.text), out[in.at:]...)...)
	}
	formatted, err := format.Source(out)
	if err != nil {
		return nil, false, fmt.Errorf("install: editing bootstrap/app.go: %w", err)
	}
	return formatted, true, nil
}
