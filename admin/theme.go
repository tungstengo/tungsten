package admin

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Theme is one look for the panel: colours (light and dark), corners,
// shadows, type and a signature touch, all from one CSS file. Layout,
// navigation and controls stay the same in every theme. Users pick a
// theme, light or dark mode and density in the user menu's Appearance
// dialog; Config.Theme and Config.Density are the defaults.
//
// The panel ships "classic" (its own look), "slate" and "contrast". An app
// adds its own with Config.Themes, a plugin with Registry.Themes.
//
// A theme's stylesheet sets the panel's tokens under its name, light and
// dark at once with light-dark():
//
//	[data-theme='forest'] {
//		--color-canvas: light-dark(#f4f6f1, #0f1410);
//		--color-accent: light-dark(#2f6b3a, #8fd19c);
//		--radius-md: 0.5rem;
//		--font-heading: 'Fraunces', Georgia, serif;
//	}
//	[data-theme='forest'] .adm-sidebar { --color-ink: #f4f6f1; background: #1f3a26; }
//
// Tokens: --color-canvas, -surface, -surface-sunken, -line, -line-strong,
// -ink, -ink-muted, -ink-faint, -accent, -accent-soft, -positive(-soft),
// -warning(-soft), -danger(-soft), -sidebar; --radius-md, -lg, -xl;
// --shadow-card, -lift, -pop; --font-sans, --font-heading, --font-mono.
// Hooks for the signature touch: .adm-sidebar, .adm-main, .adm-card,
// .adm-table, .adm-input. Redefining a token inside a hook (the sidebar's
// --color-ink, say) recolours everything in it.
type Theme struct {
	// Name is the theme's id in data-theme: lowercase letters, digits and
	// dashes ("forest").
	Name string
	// Label and Description show on its card in the Appearance dialog.
	Label       string
	Description string
	// Stylesheet is the theme's CSS. In Config.Themes an absolute path the
	// app serves ("/css/forest.css"); in a plugin's Registry.Themes a file
	// of its Assets ("forest.css"). Empty for the built-in themes.
	Stylesheet string
	// Pack names the collection the theme comes from, shown on its card
	// ("Woodland").
	Pack string
}

// themeSpec is a theme as the Appearance dialog receives it.
type themeSpec struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Pack        string `json:"pack,omitempty"`
}

// builtinThemes live in the panel's own stylesheet (ui/src/themes.css).
var builtinThemes = []Theme{
	{Name: "classic", Label: "Classic", Description: "Warm paper greys and a clear blue. The panel's own look."},
	{Name: "slate", Label: "Slate", Description: "Cool greys, indigo and crisp hairlines instead of shadows."},
	{Name: "contrast", Label: "Contrast", Description: "Strong contrast, visible lines and thick focus rings, for glare and for low vision."},
}

var themeName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Densities a user or Config.Density may pick.
var densities = []string{"comfortable", "compact"}

// themes are every theme on offer: the built-in ones, the app's, then the
// plugins'.
func (p *Panel) themes() []Theme {
	out := append([]Theme{}, builtinThemes...)
	out = append(out, p.cfg.Themes...)
	return append(out, p.pluginThemeList()...)
}

func (p *Panel) themeSpecs(ctx context.Context) []themeSpec {
	var out []themeSpec
	for _, t := range p.themes() {
		say(ctx, &t.Label, &t.Description)
		out = append(out, themeSpec{Name: t.Name, Label: t.Label, Description: t.Description, Pack: t.Pack})
	}
	return out
}

// themeStylesheets are the stylesheets to link, every theme's at once: a
// few kilobytes each, and the user can switch without a reload.
func (p *Panel) themeStylesheets() []string {
	var out []string
	for _, t := range p.themes() {
		if t.Stylesheet != "" {
			out = append(out, t.Stylesheet)
		}
	}
	return out
}

// checkThemes refuses a theme without a valid, unique name, an app
// stylesheet that is not an absolute path (the panel's style-src allows
// only its own origin), and a default theme or density that does not exist.
func (p *Panel) checkThemes() error {
	seen := map[string]bool{}
	for _, t := range p.themes() {
		if !themeName.MatchString(t.Name) {
			return fmt.Errorf("admin: theme name %q must be lowercase letters, digits and dashes", t.Name)
		}
		if seen[t.Name] {
			return fmt.Errorf("admin: two themes are named %q", t.Name)
		}
		seen[t.Name] = true
		if t.Label == "" {
			return fmt.Errorf("admin: theme %q has no Label", t.Name)
		}
	}
	for _, t := range p.cfg.Themes {
		if !strings.HasPrefix(t.Stylesheet, "/") || strings.HasPrefix(t.Stylesheet, "//") {
			return fmt.Errorf("admin: theme %q: Stylesheet must be an absolute path the app serves, such as /css/%s.css", t.Name, t.Name)
		}
	}
	if p.cfg.Theme != "" && !seen[p.cfg.Theme] {
		return fmt.Errorf("admin: Theme %q is not a theme; the panel has %s", p.cfg.Theme, strings.Join(slices.Sorted(keys(seen)), ", "))
	}
	if p.cfg.Density != "" && !slices.Contains(densities, p.cfg.Density) {
		return fmt.Errorf("admin: Density %q must be comfortable or compact", p.cfg.Density)
	}
	return nil
}

func keys(m map[string]bool) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// defaultTheme and defaultDensity are what the shell writes on <html>
// before the user's own pick, if any, replaces them.
func (p *Panel) defaultTheme() string {
	if p.cfg.Theme != "" {
		return p.cfg.Theme
	}
	return "classic"
}

func (p *Panel) defaultDensity() string {
	if p.cfg.Density != "" {
		return p.cfg.Density
	}
	return "comfortable"
}

// Themes adds themes to the Appearance dialog. Each Stylesheet is a file of
// the plugin's Assets.
//
//	r.Assets(files)
//	r.Themes(admin.Theme{Name: "forest", Label: "Forest", Stylesheet: "forest.css"})
func (r *Registry) Themes(themes ...Theme) {
	for _, t := range themes {
		r.panel.pluginThemes = append(r.panel.pluginThemes, pluginTheme{plugin: r.plugin, theme: t})
		r.panel.owners["theme "+t.Name] = append(r.panel.owners["theme "+t.Name], r.plugin)
	}
}

type pluginTheme struct {
	plugin string
	theme  Theme
}

// pluginThemeList is the plugins' themes with their stylesheets' URLs, once
// the plugins' assets are loaded (versioned, so they cache for good).
func (p *Panel) pluginThemeList() []Theme {
	base := p.prefix()
	out := make([]Theme, 0, len(p.pluginThemes))
	for _, pt := range p.pluginThemes {
		t := pt.theme
		if t.Stylesheet != "" {
			v := ""
			if a := p.pluginAssetSets[pt.plugin][t.Stylesheet]; a != nil {
				v = "?v=" + a.version
			}
			t.Stylesheet = base + "/plugins/" + pt.plugin + "/assets/" + t.Stylesheet + v
		}
		out = append(out, t)
	}
	return out
}
