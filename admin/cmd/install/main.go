// Command install adds the admin panel to a Laravel for Go app. Run it in
// the app's root:
//
//	go get github.com/tungstengo/tungsten/admin@latest
//	go run github.com/tungstengo/tungsten/admin/cmd/install
//
// (or in one line, go run github.com/tungstengo/tungsten/admin/cmd/install@latest).
// --sqlite moves a new app from PostgreSQL to a SQLite file, for a computer
// with no PostgreSQL.
// It adds the package, writes a resource for each model in models/ and
// panel/panel.go, registers the panel in bootstrap/app.go, adds
// ADMIN_EMAILS to .env and copies the panel's agent skill. It leaves what
// is already there alone, so it is safe to run again. --dry-run shows what
// it would do.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/internal/install"
)

const adminPath = "github.com/tungstengo/tungsten/admin"

func main() {
	dir := flag.String("dir", ".", "the app's root, where go.mod is")
	dryRun := flag.Bool("dry-run", false, "show what would change; write nothing")
	noGet := flag.Bool("no-get", false, "do not run go get (the app requires the package already)")
	sqlite := flag.Bool("sqlite", false, "use a SQLite file instead of PostgreSQL (DATABASE_URL and the driver)")
	flag.Parse()

	if err := run(*dir, *dryRun, *noGet, *sqlite); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string, dryRun, noGet, sqlite bool) error {
	if !noGet && !dryRun {
		// The version of the panel this installer came with.
		version := "latest"
		if info, ok := debug.ReadBuildInfo(); ok {
			// Run as go run …/install@v…, the panel is the main module; run
			// from the app after go get, it is one of the app's.
			mod := &info.Main
			for _, dep := range info.Deps {
				if dep.Path == adminPath {
					mod = dep
				}
			}
			if mod.Path == adminPath && mod.Version != "" && mod.Version != "(devel)" {
				version = mod.Version
			}
		}
		get := exec.Command("go", "get", adminPath+"@"+version)
		get.Dir, get.Stdout, get.Stderr = dir, os.Stdout, os.Stderr
		if err := get.Run(); err != nil {
			return fmt.Errorf("go get %s@%s: %w", adminPath, version, err)
		}
	}

	rep, err := install.Run(install.Options{Dir: dir, Admin: adminPath, Skill: admin.AgentSkill(), DryRun: dryRun, SQLite: sqlite})
	if err != nil {
		return err
	}
	verb := ""
	if dryRun {
		verb = "would "
	}
	if len(rep.Changes) == 0 {
		fmt.Println("The admin panel is installed already; nothing to change.")
	}
	for _, c := range rep.Changes {
		fmt.Println("  " + verb + c)
	}
	for _, w := range rep.Warnings {
		fmt.Println("  ! " + w)
	}
	if dryRun {
		return nil
	}
	if !noGet {
		tidy := exec.Command("go", "mod", "tidy")
		tidy.Dir, tidy.Stdout, tidy.Stderr = dir, os.Stdout, os.Stderr
		if err := tidy.Run(); err != nil {
			return fmt.Errorf("go mod tidy: %w", err)
		}
	}
	fmt.Print(`
Next:
  1. Put your email in ADMIN_EMAILS in .env (comma-separated for more).
  2. go run . migrate        (tables the panel needs, if any)
  3. go run . serve, then open /admin and sign in.
No user yet? A new app's seeder makes test@example.com with the password
"password": go run . db:seed, and put that email in ADMIN_EMAILS.
Review the guessed fields in panel/*.go; the README covers the rest.
`)
	return nil
}
