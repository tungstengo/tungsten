package admin

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// langCommand is admin:lang: it adds every text the app gave its panel to a
// language file, as laravel lang:publish does with Laravel's own messages. A
// translation that is there stays, so it can run again after each change.
type langCommand struct {
	p   *Panel
	dir string // the app's lang folder
}

func (*langCommand) Name() string { return "admin:lang" }

func (*langCommand) Description() string {
	return "Add the admin panel's labels to a language file, for you to translate"
}

func (*langCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "LOCALE", Description: "The language to translate into, such as tr or pt_BR", Required: true}}
}

var localeCode = regexp.MustCompile(`^[A-Za-z]{2,3}([_-][A-Za-z0-9]{2,8})*$`)

// langGo embeds the language files, as lang:publish writes it.
const langGo = `package lang

import "embed"

//go:embed *.json
var Files embed.FS
`

func (c *langCommand) Run(ctx context.Context, con *console.Console) error {
	locale := con.Args[0]
	if !localeCode.MatchString(locale) {
		return fmt.Errorf("%q is not a language code, such as tr or pt_BR", locale)
	}
	name, embedded, err := languageFile(c.dir, locale)
	if err != nil {
		return err
	}
	path := filepath.Join(c.dir, name)
	lines := map[string]jsontext.Value{}
	switch data, err := os.ReadFile(path); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(data, &lines); err != nil {
			return fmt.Errorf("lang/%s is not valid JSON, and was left as it is: %w", name, err)
		}
	}

	labels := c.p.labels(ctx)
	added, open := 0, 0
	for _, label := range labels {
		if _, there := lines[label]; !there {
			lines[label] = jsontext.Value(`""`)
			added++
		}
		if string(lines[label]) == `""` {
			open++
		}
	}
	if added > 0 {
		data, err := languageJSON(lines)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(c.dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		con.Successf("Added %d of the panel's %d labels to lang/%s", added, len(labels), name)
	} else {
		con.Successf("lang/%s has all of the panel's %d labels", name, len(labels))
	}
	if open > 0 {
		con.Linef("Still to translate: %d. Until then a label shows as you wrote it.", open)
	}
	if !embedded {
		if err := os.WriteFile(filepath.Join(c.dir, "lang.go"), []byte(langGo), 0o644); err != nil {
			return err
		}
		con.Linef("Made lang/lang.go. Add `Translations: lang.Files` in bootstrap/app.go, for the app to read the file.")
	}
	return nil
}

// languageFile is the name of a language's file as the folder spells it,
// pt_BR.json for pt-br, and whether a Go file there embeds it.
func languageFile(dir, locale string) (name string, embedded bool, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}
	plain := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "-", "_")) }
	name = locale + ".json"
	for _, e := range entries {
		if plain(e.Name()) == plain(locale+".json") {
			name = e.Name()
		}
		if strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			embedded = true
		}
	}
	return name, embedded, nil
}

// languageJSON writes the file as lang:publish does, in the same order, so
// that neither command moves the other's lines.
func languageJSON(lines map[string]jsontext.Value) ([]byte, error) {
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out, jsontext.WithIndent("    "))
	texts := slices.SortedFunc(maps.Keys(lines), func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
	})
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, err
	}
	for _, text := range texts {
		if err := enc.WriteToken(jsontext.String(text)); err != nil {
			return nil, err
		}
		if err := enc.WriteValue(lines[text]); err != nil {
			return nil, err
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, err
	}
	return append(bytes.TrimSpace(out.Bytes()), '\n'), nil
}

// noting is a context in which say writes a text down instead of putting it
// into a language.
type noting struct {
	context.Context
	texts map[string]bool
}

// labels are the texts say puts into the user's language, for any user: what
// only some may see is in it too. It goes through the panel's definition with
// the functions the browser's answers use, so that a text those translate is
// not forgotten here.
func (p *Panel) labels(parent context.Context) []string {
	ctx := noting{parent, map[string]bool{}}

	for _, res := range p.cfg.Resources {
		meta := res.Meta()
		label := cmp.Or(meta.Label, def.Humanize(meta.Slug))
		say(ctx, &label, &meta.Singular, &meta.Group)
		sayAll(ctx, specs(res.Table()), sayColumn)
		sayAll(ctx, detailOf(res), sayColumn)
		fieldSpecs(ctx, formOf(res))
		sayAll(ctx, filtersOf(res), sayFilter)
		sayAll(ctx, tabSpecs(tabsOf(res)), sayTab)
		sayAll(ctx, relationsOf(p, res), sayRelation)
		for _, a := range actionsOf(res) {
			spec := readAction(a)
			say(ctx, &spec.Def.Label)
			sayConfirm(ctx, &spec.Def.Confirm)
			fieldSpecs(ctx, spec.Fields)
		}
	}
	for _, pg := range p.cfg.Pages {
		about := readPage(pg)
		sayPage(ctx, &about.Def)
		for _, b := range about.Blocks {
			block := readBlock(b)
			sayBlock(ctx, &block.Def)
			fieldSpecs(ctx, block.Fields)
			for _, c := range block.Columns {
				spec := columnDef(c)
				sayColumn(ctx, &spec)
			}
			for _, w := range block.Widgets {
				spec := widgetDef(w)
				sayWidget(ctx, &spec)
			}
		}
	}
	for _, w := range p.cfg.Widgets {
		spec := widgetDef(w)
		sayWidget(ctx, &spec)
	}
	fieldSpecs(ctx, p.cfg.Settings)
	if p.cfg.Profile != nil {
		fieldSpecs(ctx, p.cfg.Profile.fields)
	}
	if p.cfg.Tenancy != nil {
		label := p.cfg.Tenancy.Label
		say(ctx, &label)
	}
	if roles := p.cfg.Roles; roles != nil {
		super := cmp.Or(roles.SuperLabel, roles.Super)
		say(ctx, &super)
		for _, role := range roles.List {
			label := cmp.Or(role.Label, role.Name)
			say(ctx, &label)
		}
	}
	sayAll(ctx, p.cfg.DemoAccounts, sayAccount)
	p.themeSpecs(ctx)
	// "$$" and a phone number's example read the same in every language.
	maps.DeleteFunc(ctx.texts, func(text string, _ bool) bool { return !strings.ContainsFunc(text, unicode.IsLetter) })
	return slices.Sorted(maps.Keys(ctx.texts))
}
