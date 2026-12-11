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
	for _, want := range []string{"write panel/posts.go", "write panel/users.go", "write panel/panel.go", "write bootstrap/app.go", "write .env.example", "write .agents/skills/admin-panel/SKILL.md"} {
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
	if env := read(t, dir, ".env.example"); !strings.Contains(env, "\nADMIN_EMAILS=\n") || !strings.HasPrefix(env, "APP_NAME=App\n") {
		t.Errorf(".env.example:\n%s", env)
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
