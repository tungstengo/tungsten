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
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/internal/install"
)

const adminPath = "github.com/tungstengo/tungsten/admin"

func main() {
	dir := flag.String("dir", ".", "the app's root, where go.mod is")
	dryRun := flag.Bool("dry-run", false, "show what would change; write nothing")
	noGet := flag.Bool("no-get", false, "do not run go get (the app requires the package already)")
	sqlite := flag.Bool("sqlite", false, "use a SQLite file instead of PostgreSQL (DATABASE_URL and the driver)")
	migrate := flag.Bool("migrate", false, "run go run . migrate when done (it changes the database: leave it off for an app already in use)")
	flag.Parse()

	if err := run(*dir, *dryRun, *noGet, *sqlite, *migrate); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string, dryRun, noGet, sqlite, migrate bool) error {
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
		fmt.Println("Downloading the panel and what it needs; the first time can take a minute...")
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
	// Nothing changed: the steps after an install are for the first one.
	if len(rep.Changes) == 0 && !migrate {
		fmt.Println("To run it: go run . serve, then open " + panelURL(dir) + ". The docs: https://tungstengo.com/docs/")
		return nil
	}
	if !noGet {
		fmt.Println("go mod tidy...")
		tidy := exec.Command("go", "mod", "tidy")
		tidy.Dir, tidy.Stdout, tidy.Stderr = dir, os.Stdout, os.Stderr
		if err := tidy.Run(); err != nil {
			return fmt.Errorf("go mod tidy: %w", err)
		}
	}
	migrated := false
	if migrate {
		fmt.Println("go run . migrate...")
		m := exec.Command("go", "run", ".", "migrate")
		m.Dir, m.Stdin, m.Stdout, m.Stderr = dir, os.Stdin, os.Stdout, os.Stderr
		if err := m.Run(); err != nil {
			return fmt.Errorf("go run . migrate: %w", err)
		}
		migrated = true
	}
	fmt.Println()
	fmt.Println("Next:")
	step := 1
	if !migrated {
		fmt.Printf("  %d. go run . migrate          the tables your screens need, if any\n", step)
		step++
	}
	if rep.MakeUser {
		fmt.Printf("  %d. go run . admin:make-user  your account; it adds your email to ADMIN_EMAILS\n", step)
	} else {
		fmt.Printf("  %d. Put your email in ADMIN_EMAILS in .env (comma-separated for more)\n", step)
	}
	step++
	fmt.Printf("  %d. go run . serve, then open %s and sign in\n", step, panelURL(dir))
	fmt.Println("Review the guessed fields in panel/*.go; the docs: https://tungstengo.com/docs/")
	return nil
}

// panelURL is where the panel will be: APP_URL in .env, and /admin.
func panelURL(dir string) string {
	base := "http://localhost:8000"
	if text, err := os.ReadFile(filepath.Join(dir, ".env")); err == nil {
		for _, line := range strings.Split(string(text), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == "APP_URL" && strings.TrimSpace(v) != "" {
				base = strings.TrimRight(strings.Trim(strings.TrimSpace(v), `"'`), "/")
			}
		}
	}
	return base + "/admin"
}
