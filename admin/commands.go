package admin

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/tungstengo/tungsten/admin/internal/gen"
	"github.com/tungstengo/tungsten/admin/internal/install"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

//go:embed .agents/skills/admin-panel/SKILL.md
var skill []byte

// AgentSkill is the panel's agent skill, the SKILL.md that admin:skills and
// admin/cmd/install copy into an app so AI agents follow the panel's rules.
func AgentSkill() []byte { return append([]byte(nil), skill...) }

// resourceCommand is admin:resource: it writes a starting resource for a
// model struct, guessing inputs, columns and filters from its fields.
type resourceCommand struct {
	models, out string
	force       bool
}

func (*resourceCommand) Name() string { return "admin:resource" }

func (*resourceCommand) Description() string {
	return "Generate an admin panel resource from a model struct"
}

func (c *resourceCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.models, "models", "models", "Directory of the model structs")
	flags.StringVar(&c.out, "out", "panel", "Directory (and package) to write the resource to")
	flags.BoolVar(&c.force, "force", false, "Overwrite the file if it exists")
}

func (*resourceCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "Model", Description: "The model struct's name, e.g. Company", Required: true}}
}

func (c *resourceCommand) Run(ctx context.Context, con *console.Console) error {
	name := con.Args[0]
	m, err := gen.FindModel(c.models, name)
	if err != nil {
		return err
	}

	module, err := modulePath("go.mod")
	if err != nil {
		return err
	}
	models, err := gen.Models(c.models)
	if err != nil {
		return err
	}
	slugs := gen.Slugs(models)
	src, err := gen.Resource(m, gen.Options{
		Linked:       func(slug string) bool { return slices.Contains(slugs, slug) },
		Models:       models,
		Package:      filepath.Base(c.out),
		ModelsImport: module + "/" + filepath.ToSlash(filepath.Clean(c.models)),
	})
	if err != nil {
		return err
	}

	path := filepath.Join(c.out, lg.SnakeCase(gen.Plural(name))+".go")
	if _, err := os.Stat(path); err == nil && !c.force {
		return fmt.Errorf("%s exists; pass --force to overwrite it", path)
	}
	if err := os.MkdirAll(c.out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return err
	}

	con.Successf("Created %s", path)
	con.Linef("Review the guessed fields, then add %s.", registerHint(c.out, gen.Plural(name)))
	return nil
}

// registerHint says where the new resource is listed: the panel.go the
// installer writes beside it, or the app's own admin.New.
func registerHint(out, typ string) string {
	file := filepath.Join(out, "panel.go")
	if src, err := os.ReadFile(file); err == nil && strings.Contains(string(src), ".Resources") {
		return fmt.Sprintf("%s{} to c.Resources in %s", typ, filepath.ToSlash(file))
	}
	return fmt.Sprintf("%s.%s{} to admin.Config.Resources in bootstrap/app.go", filepath.Base(out), typ)
}

// modulePath reads the module path from a go.mod file.
func modulePath(goMod string) (string, error) {
	f, err := os.Open(goMod)
	if err != nil {
		return "", fmt.Errorf("run admin:resource from the application's root: %w", err)
	}
	defer f.Close()

	lines := bufio.NewScanner(f)
	for lines.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(lines.Text()), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", errors.New("go.mod has no module line")
}

// skillsCommand is admin:skills: it copies the panel's agent skill into the
// application, so AI agents working on the app follow the panel's rules,
// and lists it in AGENTS.md, which tells agents which skills to load.
type skillsCommand struct {
	dir   string
	force bool
}

func (*skillsCommand) Name() string { return "admin:skills" }

func (*skillsCommand) Description() string {
	return "Copy the admin panel's agent skill into .agents/skills/admin-panel"
}

func (c *skillsCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "dir", ".agents/skills", "Skills directory")
	flags.BoolVar(&c.force, "force", false, "Overwrite an existing copy")
}

func (c *skillsCommand) Run(ctx context.Context, con *console.Console) error {
	path := filepath.Join(c.dir, "admin-panel", "SKILL.md")
	if _, err := os.Stat(path); err == nil && !c.force {
		return fmt.Errorf("%s exists; pass --force to update it", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, skill, 0o644); err != nil {
		return err
	}
	con.Successf("Copied the admin-panel skill to %s", path)
	if text, err := os.ReadFile("AGENTS.md"); err == nil {
		if listed, changed := install.ListSkill(text); changed {
			if err := os.WriteFile("AGENTS.md", listed, 0o644); err != nil {
				return err
			}
			con.Successf("Listed it in AGENTS.md")
		}
	}
	return nil
}
