package admin

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/web"
)

// panelLocales are the languages the panel's own text is written in: the
// interface's ui/src/i18n.ts, which a test keeps in step.
var panelLocales = []string{"en", "ar", "de", "es", "fr", "pt-BR", "tr"}

// answers are a switch's two values where the server names them, in a chart.
// They are not in sentences/*.json: a translation there would reach the app's
// labels too, and a column "No" is a number, not a refusal.
var answers = map[string]struct{ yes, no string }{
	"en":    {"Yes", "No"},
	"ar":    {"نعم", "لا"},
	"de":    {"Ja", "Nein"},
	"es":    {"Sí", "No"},
	"fr":    {"Oui", "Non"},
	"pt-BR": {"Sim", "Não"},
	"tr":    {"Evet", "Hayır"},
}

// localeCookie is the language a user picked in the user menu. The interface
// writes it and the server reads it, so that what the server says is in that
// language too, from the first page on.
const localeCookie = "admin_locale"

// inLanguage is r in its user's language, as lang.Get reads it: the one they
// picked, else Config.Locale. Without either it stays in the app's own,
// APP_LOCALE or what the app's middleware chose.
func (p *Panel) inLanguage(r *web.Request) *web.Request {
	locale := p.cfg.Locale
	if locale == "auto" {
		locale = preferredLocale(r.Header.Get("Accept-Language"))
	}
	// Read as the browser sent it: r.Cookie leaves out what the server did
	// not encrypt itself. Anyone may write it, so only a known language counts.
	if c, err := r.Request.Cookie(localeCookie); err == nil && slices.Contains(panelLocales, c.Value) {
		locale = c.Value
	}
	ctx := p.words.With(r.Context())
	if locale != "" {
		// Laravel for Go writes a region with an underscore, as in pt_BR.json.
		ctx = lang.WithLocale(ctx, strings.ReplaceAll(locale, "-", "_"))
	}
	return r.WithContext(ctx)
}

// interfaceLocale is the language of the panel's own text for ctx: the
// request's, or English when the panel does not speak it.
func interfaceLocale(ctx context.Context) string {
	if l := matchLocale(lang.Locale(ctx)); l != "" {
		return l
	}
	return "en"
}

// matchLocale is the panel's language for a language tag, or "" when it has
// none that fits: the same tag first (pt-BR), then the same language in
// another region (de-AT is de, pt is pt-BR). language.ts matches alike.
func matchLocale(tag string) string {
	want := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"))
	base := func(l string) string { b, _, _ := strings.Cut(strings.ToLower(l), "-"); return b }
	for _, l := range panelLocales {
		if strings.ToLower(l) == want {
			return l
		}
	}
	for _, l := range panelLocales {
		if base(l) == base(want) {
			return l
		}
	}
	return ""
}

// preferredLocale is the panel's language an Accept-Language header asks for
// first, or "" when it names none the panel speaks.
func preferredLocale(header string) string {
	best, weight, read := "", 0.0, 0
	for part := range strings.SplitSeq(header, ",") {
		// A browser sends a handful; anyone can send a million.
		if read++; read > 20 {
			break
		}
		tag, params, _ := strings.Cut(part, ";")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			var err error
			if q, err = strconv.ParseFloat(v, 64); err != nil {
				continue
			}
		}
		if l := matchLocale(tag); l != "" && q > weight {
			best, weight = l, q
		}
	}
	return best
}

// htmlDir is a language's writing direction: Arabic reads right to left.
func htmlDir(locale string) string {
	if locale == "ar" {
		return "rtl"
	}
	return "ltr"
}
