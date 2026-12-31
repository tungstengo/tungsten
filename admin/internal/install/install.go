// Package install adds the admin panel to a Laravel for Go app: what
// admin/cmd/install runs. Every step
// leaves what is already there alone, so running it twice changes nothing
// the second time.
package install

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"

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
	// SQLite moves a new app from PostgreSQL to a SQLite file, for a
	// computer with no PostgreSQL: the driver in bootstrap/app.go and
	// DATABASE_URL in .env.
	SQLite bool
}

// Report is what Run did (or, with DryRun, would do): one line a step,
// and the warnings that need the developer.
type Report struct {
	Changes  []string
	Warnings []string
	// MakeUser says the app has the admin:make-user command.
	MakeUser bool
}

// Unbuilt reports whether the app has a front end of its own that was never
// built: its pages come up empty then, which looks like the panel's fault.
func Unbuilt(dir string) bool {
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
		return err == nil
	}
	return has("package.json") && (has("vite.config.ts") || has("vite.config.js")) && !has("public/build/manifest.json") && !has("public/build/.vite/manifest.json")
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

	// 0. The database: a new app expects PostgreSQL on this computer.
	if err := database(o, &rep, write); err != nil {
		return rep, err
	}

	// 1. A resource for each model.
	var types []string
	slugs := gen.Slugs(models)
	linked := func(slug string) bool { return slices.Contains(slugs, slug) }
	declared := typesIn(filepath.Join(o.Dir, "panel"))
	panelFile := filepath.Join("panel", "panel.go")
	listed := !exists(panelFile) // step 2 writes it, with every resource in it
	for _, m := range models {
		types = append(types, gen.Plural(m.Name))
		rel := filepath.Join("panel", lg.SnakeCase(gen.Plural(m.Name))+".go")
		if exists(rel) || slices.Contains(declared, gen.Plural(m.Name)) {
			continue
		}
		src, err := gen.Resource(m, gen.Options{Package: "panel", ModelsImport: module + "/models", Linked: linked, Models: models, Listed: listed})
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
	if listed {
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

	// 5. The agent skill, and its line in AGENTS.md, whose list of skills
	// tells agents which to load.
	skill := filepath.Join(".agents", "skills", "admin-panel", "SKILL.md")
	if len(o.Skill) > 0 && !exists(skill) {
		if err := write(skill, o.Skill); err != nil {
			return rep, err
		}
	}
	if text, err := os.ReadFile(filepath.Join(o.Dir, "AGENTS.md")); err == nil && len(o.Skill) > 0 {
		if listed, changed := ListSkill(text); changed {
			if err := write("AGENTS.md", listed); err != nil {
				return rep, err
			}
		}
	}

	// 6. admin:make-user, to create the first account the panel lets in.
	if u := userOf(models); u.has("email") && u.has("password") {
		if err := makeUserCommand(o, module, u, &rep, write, exists); err != nil {
			return rep, err
		}
		rep.MakeUser = exists(filepath.Join("commands", "admin_user.go")) || o.DryRun
	}
	return rep, nil
}

// typesIn lists the types the Go files of dir declare: a resource moved to
// another file is still there. A file that does not parse tells nothing.
func typesIn(dir string) []string {
	var out []string
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, name := range files {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, decl := range file.Decls {
			if g, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range g.Specs {
					if t, ok := spec.(*ast.TypeSpec); ok {
						out = append(out, t.Name.Name)
					}
				}
			}
		}
	}
	return out
}

// sqliteURL is where a SQLite app keeps its database.
const sqliteURL = "sqlite:storage/database.sqlite"

// database moves the app to SQLite when asked to, and otherwise warns when
// the app expects a PostgreSQL that does not answer: a new Laravel for Go
// app does, and on a computer without one the first migrate fails.
func database(o Options, rep *Report, write func(string, []byte) error) error {
	bootstrap := filepath.Join("bootstrap", "app.go")
	src, err := os.ReadFile(filepath.Join(o.Dir, bootstrap))
	if err != nil {
		return nil // Run says so below
	}
	usesPostgres := bytes.Contains(src, []byte(`"go.laravel.com/db/postgres"`))
	envPath := filepath.Join(o.Dir, ".env")
	env, _ := os.ReadFile(envPath)
	dbURL := envValue(env, "DATABASE_URL")

	if !o.SQLite {
		if usesPostgres && strings.HasPrefix(dbURL, "postgres") && !answers(dbURL) {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("DATABASE_URL in .env points at PostgreSQL on %s, which does not answer. With no PostgreSQL on this computer, run the installer again with --sqlite: the database becomes a file and there is nothing to install.", hostOf(dbURL)))
		}
		return nil
	}

	usesSQLite := bytes.Contains(src, []byte(`"go.laravel.com/db/sqlite"`))
	if !usesPostgres && !usesSQLite {
		// Its address stays too: a SQLite one does not open with another driver.
		rep.Warnings = append(rep.Warnings, "--sqlite: bootstrap/app.go names neither the PostgreSQL nor the SQLite driver, so the database was left as it is: set the driver and DATABASE_URL yourself")
		return nil
	}
	if usesPostgres {
		edited := bytes.Replace(src, []byte(`"go.laravel.com/db/postgres"`), []byte(`"go.laravel.com/db/sqlite"`), 1)
		edited = bytes.ReplaceAll(edited, []byte("postgres.Driver"), []byte("sqlite.Driver"))
		if formatted, err := format.Source(edited); err == nil {
			edited = formatted
		}
		if err := write(bootstrap, edited); err != nil {
			return err
		}
	}
	// An app that has a SQLite file already keeps it, wherever it is.
	if strings.HasPrefix(dbURL, "sqlite:") && dbURL != sqliteURL {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("--sqlite: DATABASE_URL in .env already names a SQLite database, %s, and was left as it is", dbURL))
		return nil
	}
	if len(env) > 0 && dbURL != sqliteURL {
		if err := write(".env", setEnvValue(env, "DATABASE_URL", sqliteURL)); err != nil {
			return err
		}
	}
	// The example a teammate copies to start: still PostgreSQL, it would
	// not open with the SQLite driver alone. One that names another
	// database on purpose is left as it is.
	example, _ := os.ReadFile(filepath.Join(o.Dir, ".env.example"))
	if exampleURL := envValue(example, "DATABASE_URL"); strings.HasPrefix(exampleURL, "postgres") {
		if err := write(".env.example", setEnvValue(example, "DATABASE_URL", sqliteURL)); err != nil {
			return err
		}
	}
	// The database is a file of the project now, with the accounts and all
	// they enter: git must not take it along.
	if ignore, err := os.ReadFile(filepath.Join(o.Dir, ".gitignore")); err == nil && !ignoresDatabase(ignore) {
		if len(ignore) > 0 && !bytes.HasSuffix(ignore, []byte("\n")) {
			ignore = append(ignore, '\n')
		}
		if err := write(".gitignore", append(ignore, "/storage/*.sqlite*\n"...)); err != nil {
			return err
		}
	}
	if !o.DryRun {
		return os.MkdirAll(filepath.Join(o.Dir, "storage"), 0o755)
	}
	return nil
}

// ignoresDatabase reports whether a .gitignore keeps the SQLite file out,
// and the -wal file beside it, which holds the newest rows.
func ignoresDatabase(text []byte) bool {
	covered := func(file string) bool {
		out := false
		for line := range strings.Lines(string(text)) {
			line, again := strings.CutPrefix(strings.TrimSpace(line), "!")
			pattern := strings.TrimSuffix(strings.TrimPrefix(line, "/"), "/")
			name := file
			if !strings.Contains(line, "/") {
				name = path.Base(file) // a pattern without a slash fits in any folder
			}
			fits, _ := path.Match(pattern, name)
			if fits || pattern == "storage" || pattern == "storage/*" {
				out = !again
			}
		}
		return out
	}
	return covered("storage/database.sqlite") && covered("storage/database.sqlite-wal")
}

// envValue reads key's value from an env file, without quotes.
func envValue(text []byte, key string) string {
	for line := range strings.SplitSeq(string(text), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// setEnvValue sets key in an env file, in place when it is there.
func setEnvValue(text []byte, key, value string) []byte {
	lines := strings.Split(string(text), "\n")
	for i, line := range lines {
		if k, _, ok := strings.Cut(strings.TrimSpace(line), "="); ok && strings.TrimSpace(k) == key {
			lines[i] = key + "=" + value
			return []byte(strings.Join(lines, "\n"))
		}
	}
	if len(text) > 0 && !bytes.HasSuffix(text, []byte("\n")) {
		text = append(text, '\n')
	}
	return append(text, key+"="+value+"\n"...)
}

// hostOf is a database URL's host and port, 5432 when it names none.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "127.0.0.1:5432"
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// answers reports whether something listens at the database URL's host.
func answers(raw string) bool {
	conn, err := net.DialTimeout("tcp", hostOf(raw), 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// makeUserCommand writes commands/admin_user.go and lists it in
// commands/commands.go, as make:command would.
func makeUserCommand(o Options, module string, u *user, rep *Report, write func(string, []byte) error, exists func(string) bool) error {
	rel := filepath.Join("commands", "admin_user.go")
	text, err := os.ReadFile(filepath.Join(o.Dir, "commands", "commands.go"))
	if err != nil {
		return nil // an app without commands/: nothing to list it in
	}
	if !exists(rel) {
		var b bytes.Buffer
		if err := makeUserTemplate.Execute(&b, map[string]any{"Module": module, "Name": u.has("name")}); err != nil {
			return err
		}
		src, err := format.Source(b.Bytes())
		if err != nil {
			return fmt.Errorf("install: admin_user.go: %w\n%s", err, b.Bytes())
		}
		if err := write(rel, src); err != nil {
			return err
		}
	}
	if bytes.Contains(text, []byte("&MakeAdminUser{}")) {
		return nil
	}
	const open = "var All = []laravel.Command{"
	i := bytes.Index(text, []byte(open))
	if i < 0 {
		rep.Warnings = append(rep.Warnings, "commands/commands.go has no list of commands: add &MakeAdminUser{} to it yourself")
		return nil
	}
	at := i + len(open)
	listed := append([]byte{}, text[:at]...)
	listed = append(listed, "\n\t&MakeAdminUser{},"...)
	listed = append(listed, text[at:]...)
	if src, err := format.Source(listed); err == nil {
		listed = src
	}
	return write(filepath.Join("commands", "commands.go"), listed)
}

// makeUserTemplate is commands/admin_user.go. It takes its answers from
// options too, since an AI agent cannot answer a prompt.
var makeUserTemplate = template.Must(template.New("user").Parse(makeUserSource))

//go:embed makeuser.go.tmpl
var makeUserSource string

// skillLine is the panel skill's entry in an app's AGENTS.md.
const skillLine = "- `admin-panel` — The admin panel at /admin: resources (tables, forms, filters, actions), who sees what, widgets, pages, plugins and their tests."

// ListSkill adds the panel's skill to the list of skills in an app's
// AGENTS.md: as the last item of its "## Skills" section, or in a section
// of its own when there is none. A file that names it already is returned
// unchanged, with false.
func ListSkill(agents []byte) ([]byte, bool) {
	text := strings.ReplaceAll(string(agents), "\r\n", "\n")
	if strings.Contains(text, "`admin-panel`") {
		return agents, false
	}
	lines := strings.Split(text, "\n")
	section := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "## Skills" })
	if section < 0 {
		text = strings.TrimRight(text, "\n") + "\n\n## Skills\n\nLoad the relevant skill under `.agents/skills/` when working on these areas:\n\n" + skillLine + "\n"
	} else {
		at := section + 1
		for i := section + 1; i < len(lines) && !strings.HasPrefix(lines[i], "#"); i++ {
			if strings.HasPrefix(lines[i], "- ") {
				at = i + 1
			}
		}
		lines = slices.Insert(lines, at, skillLine)
		text = strings.Join(lines, "\n")
	}
	if strings.Contains(string(agents), "\r\n") {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return []byte(text), true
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
	// The email must be the same letter for letter: to a looser comparison
	// someone else's address can pass for yours.
	// Replace this with your own rule, a role say, once you have one.
	emails := c.AdminEmails
	c.CanAccess = func(r *web.Request) error {
		u := auth.User[models.User](r)
		return auth.Allow(u != nil && slices.Contains(emails, u.Email))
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
