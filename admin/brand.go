package admin

import (
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The panel's look follows the app's brand: Config.Color replaces the
// accent (links, toggles, focus rings, the selected menu item's icon), and
// Config.Logo the letter tile in the header and on the sign-in page.

// panelLocales are the languages the panel's own text is written in (the
// interface's ui/src/i18n.ts, which a test keeps in step), and "auto" for
// the browser's choice among them.
var panelLocales = []string{"en", "ar", "de", "es", "fr", "pt-BR", "tr", "auto"}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// checkBrand rejects a colour or an image address the shell could not use
// safely, at startup rather than as a broken page.
func (p *Panel) checkBrand() error {
	if c := p.cfg.Color; c != "" && !hexColor.MatchString(c) {
		return fmt.Errorf("admin: Color %q is not a #rrggbb colour", c)
	}
	for name, v := range map[string]string{"Logo": p.cfg.Logo, "LogoDark": p.cfg.LogoDark, "Favicon": p.cfg.Favicon} {
		if v != "" && !imageAddress(v) {
			return fmt.Errorf("admin: %s %q must be an absolute path (/brand/logo.svg) or an http(s) URL", name, v)
		}
	}
	if !slices.Contains(panelLocales, p.cfg.Locale) {
		return fmt.Errorf("admin: Locale %q must be one of %s", p.cfg.Locale, strings.Join(panelLocales, ", "))
	}
	for _, s := range p.cfg.Scripts {
		if !scriptAddress(s) {
			return fmt.Errorf("admin: script %q must be an absolute path (/js/admin.js) or an https URL", s)
		}
	}
	for _, s := range p.cfg.ImageSources {
		// It goes into the policy as written: a space or ; would add a
		// source or a directive of its own.
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "https" || u.Host == "" || strings.ContainsAny(s, " \t;,'\"") {
			return fmt.Errorf("admin: ImageSources %q must be an https origin, such as https://cdn.example.com", s)
		}
	}
	return nil
}

// favicon is the tab's icon: the app's, or the letter tile the header
// shows, so that a browser does not ask the app for a /favicon.ico it may
// not have.
func (p *Panel) favicon() template.URL {
	if p.cfg.Favicon != "" {
		return template.URL(p.cfg.Favicon) // checked by checkBrand
	}
	letter := "A"
	for _, r := range p.cfg.Brand {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letter = string(unicode.ToUpper(r))
			break
		}
	}
	fill := "#1c1b19"
	if p.cfg.Color != "" {
		fill = p.cfg.Color
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="` + fill +
		`"/><text x="16" y="22" font-family="system-ui,sans-serif" font-size="17" font-weight="700" fill="#fff" text-anchor="middle">` + letter + `</text></svg>`
	return template.URL("data:image/svg+xml," + url.PathEscape(svg))
}

// scriptAddress is imageAddress without plain http: a script fetched in
// the clear could be swapped on the way.
func scriptAddress(v string) bool {
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func imageAddress(v string) bool {
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// brandCSS makes the brand colour the accent of the Classic theme, the
// panel's own look. Other themes bring their own palette, which is what a
// user picks one for. Dark mode gets a lighter mix of the colour, so it
// reads on dark surfaces; the soft tints are mixed from it in both, faint
// enough in light mode for text in the colour to read on them. The colour
// is checked by checkBrand.
func (p *Panel) brandCSS() template.CSS {
	c := strings.ToLower(p.cfg.Color)
	if c == "" {
		return ""
	}
	// light-dark() picks by the mode, as the panel's own tokens do; the
	// selector also reaches Classic's card on the Appearance page.
	accent := fmt.Sprintf("light-dark(%[1]s,color-mix(in oklab,%[1]s 62%%,#ffffff))", c)
	soft := fmt.Sprintf("light-dark(color-mix(in oklab,%[1]s 8%%,#ffffff),color-mix(in oklab,%[1]s 24%%,#1c1b1a))", c)
	return template.CSS("[data-theme='classic']{--color-accent:" + accent + ";--color-accent-soft:" + soft + "}")
}

// htmlDir is the shell's writing direction before the app picks the
// user's language: Arabic reads right to left.
func htmlDir(locale string) string {
	if locale == "ar" {
		return "rtl"
	}
	return "ltr"
}

// htmlLang is the shell's <html lang> before the app picks the user's
// language; the app sets the final one.
func htmlLang(locale string) string {
	if locale == "auto" {
		return "en"
	}
	return locale
}
