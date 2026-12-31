package install

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const adminPath = "github.com/tungstengo/tungsten/admin"

// freshApp copies testdata/app, a new Laravel for Go app with a User and a
// Post model, into a temporary directory.
func freshApp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir("testdata/app", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("testdata/app", path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, rel), src, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallIntoAFreshApp(t *testing.T) {
	dir := freshApp(t)
	opts := Options{Dir: dir, Admin: adminPath, Skill: []byte("# skill\n")}

	// A dry run writes nothing.
	dry := opts
	dry.DryRun = true
	rep, err := Run(dry)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Changes) == 0 {
		t.Fatal("a dry run reported nothing to do")
	}
	if _, err := os.Stat(filepath.Join(dir, "panel")); err == nil {
		t.Fatal("a dry run wrote panel/")
	}

	rep, err = Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"write panel/posts.go", "write panel/users.go", "write panel/panel.go", "write bootstrap/app.go", "write .env.example", "write .agents/skills/admin-panel/SKILL.md", "write AGENTS.md"} {
		if !strings.Contains(strings.Join(rep.Changes, "\n"), want) {
			t.Errorf("changes lack %q: %v", want, rep.Changes)
		}
	}
	if len(rep.Warnings) != 0 {
		t.Errorf("warnings: %v", rep.Warnings)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel", "drafts.go")); err == nil {
		t.Error("a struct without an ID got a resource")
	}

	panel := read(t, dir, "panel/panel.go")
	for _, want := range []string{"c.Resources = []admin.Resource{Posts{}, Users{}}", "c.AdminEmails", "auth.User[models.User](r)", "c.User = func"} {
		if !strings.Contains(panel, want) {
			t.Errorf("panel.go lacks %q:\n%s", want, panel)
		}
	}
	boot := read(t, dir, "bootstrap/app.go")
	for _, want := range []string{"Packages: []laravel.Package{admin.New(panel.Configure)}", `"` + adminPath + `"`, `"app/panel"`} {
		if !strings.Contains(boot, want) {
			t.Errorf("bootstrap/app.go lacks %q:\n%s", want, boot)
		}
	}
	// strings.EqualFold takes ſ for s: who signs up as boſs@example.com would
	// be let in as boss@example.com.
	if panel := read(t, dir, "panel/panel.go"); !strings.Contains(panel, "slices.Contains(emails, u.Email)") || strings.Contains(panel, "EqualFold") {
		t.Errorf("the access rule does not compare emails letter for letter:\n%s", panel)
	}

	if env := read(t, dir, ".env.example"); !strings.Contains(env, "\nADMIN_EMAILS=\n") || !strings.HasPrefix(env, "APP_NAME=App\n") {
		t.Errorf(".env.example:\n%s", env)
	}

	if agents := read(t, dir, "AGENTS.md"); !strings.Contains(agents, "- `database-and-models` — Models, queries and migrations.\n"+skillLine+"\n\n## Notes") {
		t.Errorf("AGENTS.md does not list the skill last among the skills:\n%s", agents)
	}

	// Again: nothing to change.
	rep, err = Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Changes) != 0 {
		t.Errorf("a second run changed %v", rep.Changes)
	}

	// The app builds with the panel in it.
	if testing.Short() {
		return
	}
	adminDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	mod := read(t, dir, "go.mod") + "\nrequire " + adminPath + " v0.0.0\n\nreplace " + adminPath + " => " + filepath.ToSlash(adminDir) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	// Checksums from the panel's own go.sum and the demo app's, so the
	// build needs no network.
	var sums []byte
	for _, f := range []string{filepath.Join(adminDir, "go.sum"), filepath.Join(adminDir, "..", "demo-app", "go.sum")} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sums = append(sums, b...)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), sums, 0o644); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", os.DevNull, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off", "GOSUMDB=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the installed app does not build: %v\n%s\nbootstrap/app.go:\n%s\npanel/panel.go:\n%s", err, out, boot, panel)
	}
}

func TestRegisterKeepsOtherPackages(t *testing.T) {
	for name, packages := range map[string]string{
		"empty":      "Packages: []laravel.Package{},",
		"one line":   "Packages: []laravel.Package{other.New()},",
		"multi line": "Packages: []laravel.Package{\n\t\t\tother.New(),\n\t\t},",
	} {
		src := "package bootstrap\n\nimport (\n\tlaravel \"go.laravel.com\"\n\n\t\"app/other\"\n)\n\nfunc Options() laravel.Options {\n\treturn laravel.Options{\n\t\t" + packages + "\n\t}\n}\n"
		out, changed, err := register([]byte(src), adminPath, "app/panel")
		if err != nil || !changed {
			t.Fatalf("%s: %v, changed %v", name, err, changed)
		}
		got := string(out)
		if !strings.Contains(got, "admin.New(panel.Configure)") || (name != "empty" && !strings.Contains(got, "other.New()")) {
			t.Errorf("%s:\n%s", name, got)
		}
		if strings.Count(got, "Packages:") != 1 {
			t.Errorf("%s: Packages twice:\n%s", name, got)
		}
	}
}

func TestRefusesWhatIsNotALaravelApp(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module other\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Dir: dir, Admin: adminPath}); err == nil || !strings.Contains(err.Error(), "not a Laravel for Go app") {
		t.Fatalf("err = %v", err)
	}
}

func TestListSkill(t *testing.T) {
	// No section: one of its own at the end.
	got, changed := ListSkill([]byte("# App\n\nNotes.\n"))
	if want := "# App\n\nNotes.\n\n## Skills\n\nLoad the relevant skill under `.agents/skills/` when working on these areas:\n\n" + skillLine + "\n"; !changed || string(got) != want {
		t.Errorf("without a section:\n%s", got)
	}
	// The last section of the file, in CRLF.
	got, changed = ListSkill([]byte("# App\r\n\r\n## Skills\r\n\r\n- `a` — A.\r\n"))
	if want := "# App\r\n\r\n## Skills\r\n\r\n- `a` — A.\r\n" + skillLine + "\r\n"; !changed || string(got) != want {
		t.Errorf("in CRLF: %q", got)
	}
	// Listed already: unchanged.
	if again, changed := ListSkill(got); changed || string(again) != string(got) {
		t.Errorf("a second run changed it: %q", again)
	}
}

// postgresApp is a fresh app as `laravel new --go` makes it: PostgreSQL in
// bootstrap/app.go and in .env, at url.
func postgresApp(t *testing.T, url string) string {
	t.Helper()
	dir := freshApp(t)
	boot := strings.NewReplacer(`"go.laravel.com/db/sqlite"`, `"go.laravel.com/db/postgres"`, "sqlite.Driver", "postgres.Driver").Replace(read(t, dir, "bootstrap/app.go"))
	if err := os.WriteFile(filepath.Join(dir, "bootstrap", "app.go"), []byte(boot), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/node_modules\n.env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := "APP_NAME=Laravel\nDATABASE_URL=" + url + "\nDB_STICKY=true\n"
	for _, name := range []string{".env", ".env.example"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(env), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// With no PostgreSQL answering where .env points, the installer says how
// to go on without one.
func TestInstallWarnsOfAMissingPostgres(t *testing.T) {
	dir := postgresApp(t, "postgres://postgres@127.0.0.1:1/laravel") // nothing listens on port 1
	rep, err := Run(Options{Dir: dir, Admin: adminPath})
	if err != nil {
		t.Fatal(err)
	}
	if !slicesContain(rep.Warnings, "run the installer again with --sqlite") {
		t.Errorf("no word of --sqlite: %q", rep.Warnings)
	}
	if !strings.Contains(read(t, dir, "bootstrap/app.go"), "postgres.Driver") {
		t.Error("the driver changed without --sqlite")
	}
}

// --sqlite moves a new app to a SQLite file: the driver and DATABASE_URL,
// leaving the rest of .env alone.
func TestInstallMovesAnAppToSQLite(t *testing.T) {
	dir := postgresApp(t, "postgres://postgres@127.0.0.1:1/laravel")
	if _, err := Run(Options{Dir: dir, Admin: adminPath, SQLite: true}); err != nil {
		t.Fatal(err)
	}
	boot := read(t, dir, "bootstrap/app.go")
	if !strings.Contains(boot, `"go.laravel.com/db/sqlite"`) || !strings.Contains(boot, "sqlite.Driver") || strings.Contains(boot, "postgres") {
		t.Errorf("bootstrap/app.go still names PostgreSQL:\n%s", boot)
	}
	env := read(t, dir, ".env")
	if !strings.Contains(env, "DATABASE_URL=sqlite:storage/database.sqlite\n") || !strings.Contains(env, "DB_STICKY=true") || strings.Contains(env, "postgres://") {
		t.Errorf(".env:\n%s", env)
	}
	if _, err := os.Stat(filepath.Join(dir, "storage")); err != nil {
		t.Error("no storage folder for the database file")
	}
	// A teammate who copies the example gets the same database.
	if example := read(t, dir, ".env.example"); !strings.Contains(example, "DATABASE_URL=sqlite:storage/database.sqlite\n") || strings.Contains(example, "postgres://") {
		t.Errorf(".env.example:\n%s", example)
	}
	// The file stays out of git, with the newest rows' file beside it.
	if ignore := read(t, dir, ".gitignore"); ignore != "/node_modules\n.env\n/storage/*.sqlite*\n" {
		t.Errorf(".gitignore:\n%s", ignore)
	}
	// Running it again changes nothing more.
	rep, err := Run(Options{Dir: dir, Admin: adminPath, SQLite: true})
	if err != nil {
		t.Fatal(err)
	}
	if slicesContain(rep.Changes, "bootstrap/app.go") || slicesContain(rep.Changes, ".env") || slicesContain(rep.Changes, ".gitignore") {
		t.Errorf("a second run changed the database again: %q", rep.Changes)
	}
}

// --sqlite is for an app that has no database yet. One with a SQLite file
// elsewhere, or another driver, had its address changed all the same: it
// opened an empty file, or did not start.
func TestInstallLeavesAnotherDatabaseAlone(t *testing.T) {
	const sqliteFile = "storage/"
	for name, app := range map[string]struct{ driver, url, warning string }{
		"mysql":        {"mysql", "mysql://root@127.0.0.1:3306/shop", "names neither the PostgreSQL nor the SQLite driver"},
		"another file": {"sqlite", "sqlite:database/live.sqlite", "sqlite:database/live.sqlite, and was left as it is"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := postgresApp(t, app.url)
			path := filepath.Join(dir, "bootstrap", "app.go")
			boot := strings.NewReplacer("db/postgres", "db/"+app.driver, "postgres.Driver", app.driver+".Driver").Replace(read(t, dir, "bootstrap/app.go"))
			if err := os.WriteFile(path, []byte(boot), 0o644); err != nil {
				t.Fatal(err)
			}
			kept := map[string]string{}
			for _, file := range []string{".env", ".env.example", ".gitignore"} {
				kept[file] = read(t, dir, file)
			}
			rep, err := Run(Options{Dir: dir, Admin: adminPath, SQLite: true})
			if err != nil {
				t.Fatal(err)
			}
			for file, was := range kept {
				// The line for ADMIN_EMAILS is added after what was there.
				if now := read(t, dir, file); !strings.HasPrefix(now, was) || strings.Contains(now, sqliteFile) {
					t.Errorf("%s was changed:\n%s", file, now)
				}
			}
			if now := read(t, dir, "bootstrap/app.go"); !strings.Contains(now, app.driver+".Driver") {
				t.Errorf("the driver was changed:\n%s", now)
			}
			if !slicesContain(rep.Warnings, app.warning) {
				t.Errorf("no word of it: %q", rep.Warnings)
			}
		})
	}
}

func TestIgnoresDatabase(t *testing.T) {
	for text, want := range map[string]bool{
		"":                                       false,
		".env\n/node_modules\n":                  false,
		"/storage/*.sqlite\n":                    false, // not the -wal file
		"# /storage\n":                           false,
		"/storage/*.sqlite*\n":                   true,
		"*.sqlite*":                              true,
		"*.sqlite\r\n*.sqlite-*\r\n":             true,
		"/storage/\n":                            true,
		"storage/*\n!storage/public\n":           true,
		"*.sqlite*\n!/storage/database.sqlite\n": false,
	} {
		if got := ignoresDatabase([]byte(text)); got != want {
			t.Errorf("ignoresDatabase(%q) = %v", text, got)
		}
	}
}

func slicesContain(list []string, part string) bool {
	for _, s := range list {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

// An app with commands/ gets admin:make-user, listed with its commands,
// once: running the installer again leaves both alone.
func TestInstallWritesMakeUser(t *testing.T) {
	dir := freshApp(t)
	if err := os.MkdirAll(filepath.Join(dir, "commands"), 0o755); err != nil {
		t.Fatal(err)
	}
	list := "package commands\n\nimport laravel \"go.laravel.com\"\n\nvar All = []laravel.Command{\n\t&Inspire{},\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "commands", "commands.go"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(Options{Dir: dir, Admin: adminPath})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.MakeUser {
		t.Error("the report does not say admin:make-user is there")
	}
	cmd := read(t, dir, "commands/admin_user.go")
	for _, want := range []string{`return "admin:make-user"`, `"--email"`, "addAdminEmail", "hash.Make", "/models\""} {
		if want == `"--email"` {
			want = `"email", ""`
		}
		if !strings.Contains(cmd, want) {
			t.Errorf("commands/admin_user.go lacks %s:\n%s", want, cmd)
		}
	}
	if got := read(t, dir, "commands/commands.go"); !strings.Contains(got, "&MakeAdminUser{},") || !strings.Contains(got, "&Inspire{},") {
		t.Errorf("commands/commands.go:\n%s", got)
	}
	again, err := Run(Options{Dir: dir, Admin: adminPath})
	if err != nil {
		t.Fatal(err)
	}
	if slicesContain(again.Changes, "commands/") {
		t.Errorf("a second run changed the commands again: %q", again.Changes)
	}
	if strings.Count(read(t, dir, "commands/commands.go"), "&MakeAdminUser{}") != 1 {
		t.Error("the command is listed twice")
	}
}

// A resource moved to another file is known by its type, so a second run
// does not write it again: the package would not compile.
func TestInstallKnowsAResourceThatMoved(t *testing.T) {
	dir := freshApp(t)
	opts := Options{Dir: dir, Admin: adminPath}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	panel := func(name string) string { return filepath.Join(dir, "panel", name) }
	if err := os.Rename(panel("posts.go"), panel("blog.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(panel("half.go"), []byte("package panel\n\nfunc ("), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Changes) != 0 {
		t.Errorf("a second run changed %v", rep.Changes)
	}
}

// An app whose own pages were never built is told so: they come up empty.
func TestAnAppWithoutItsBuild(t *testing.T) {
	dir := t.TempDir()
	add := func(name string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if Unbuilt(dir) {
		t.Error("an app with no front end has nothing to build")
	}
	add("package.json")
	add("vite.config.ts")
	if !Unbuilt(dir) {
		t.Error("a front end that was never built is not told")
	}
	add("public/build/manifest.json")
	if Unbuilt(dir) {
		t.Error("a built front end is told to build")
	}
}
