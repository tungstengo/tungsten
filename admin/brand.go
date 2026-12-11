package admin

import (
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// The panel's look follows the app's brand: Config.Color replaces the
// accent (links, toggles, focus rings, the selected menu item's icon), and
// Config.Logo the letter tile in the header and on the sign-in page.

// panelLocales are the languages the panel's own text is written in, and
// "auto" for the browser's choice among them.
var panelLocales = []string{"en", "tr", "auto"}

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
	return nil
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
// reads on dark surfaces; the soft tints are mixed from it in both. The
// colour is checked by checkBrand.
func (p *Panel) brandCSS() template.CSS {
	c := strings.ToLower(p.cfg.Color)
	if c == "" {
		return ""
	}
	// light-dark() picks by the mode, as the panel's own tokens do; the
	// selector also reaches Classic's card on the Appearance page.
	accent := fmt.Sprintf("light-dark(%[1]s,color-mix(in oklab,%[1]s 62%%,#ffffff))", c)
	soft := fmt.Sprintf("light-dark(color-mix(in oklab,%[1]s 12%%,#ffffff),color-mix(in oklab,%[1]s 24%%,#1c1b1a))", c)
	return template.CSS("[data-theme='classic']{--color-accent:" + accent + ";--color-accent-soft:" + soft + "}")
}

// htmlLang is the shell's <html lang> before the app picks the user's
// language; the app sets the final one.
func htmlLang(locale string) string {
	if locale == "auto" {
		return "en"
	}
	return locale
}
