package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Translatable fields keep one value per content language as JSON in
// their column.

// translatableTypes are the fields that may be Translatable.
var translatableTypes = []string{"text", "textarea", "markdown", "rich_text"}

// translations is a Translatable value: locale → text.
type translations map[string]string

// Translation reads one language of a Translatable column's value, falling
// back to the first language it has in order of preference, or to the
// value itself when it was stored as plain text.
//
//	title := admin.Translation(post.Title, "tr", "en")
func Translation(value any, locales ...string) string {
	t, ok := value.(translations)
	if !ok {
		t = translationsOf(value, "")
	}
	for _, l := range locales {
		if s := t[l]; s != "" {
			return s
		}
	}
	if s := t[""]; s != "" {
		return s
	}
	// Then any other language in name order: never a different one from
	// one call to the next.
	for _, l := range slices.Sorted(maps.Keys(t)) {
		if t[l] != "" {
			return t[l]
		}
	}
	return ""
}

// Translations returns the languages a Translatable column's value has a text
// in, with their texts: what Translation, which falls back to another
// language, cannot tell. A language left empty, or holding only spaces, is
// not in it. defaultLocale, the first of Config.ContentLocales, is the
// language of a value stored as plain text.
//
//	if _, ok := admin.Translations(post.Title, "en")["tr"]; !ok {
//		// the post has no Turkish title yet
//	}
//
// The map is the caller's own, and never nil.
func Translations(value any, defaultLocale string) map[string]string {
	t, ok := value.(translations)
	if !ok {
		t = translationsOf(value, defaultLocale)
	}
	out := make(map[string]string, len(t))
	for l, s := range t {
		if strings.TrimSpace(s) != "" {
			out[l] = s
		}
	}
	return out
}

// localesKey carries Config.ContentLocales in a panel request's context, for the
// code that names a record (titles, pickers, search, chart labels). It is
// the request's, not the package's, so two panels in one process, or tests
// side by side, never see each other's languages.
type localesKey struct{}

func withContentLocales(ctx context.Context, locales []string) context.Context {
	return context.WithValue(ctx, localesKey{}, locales)
}

func contentLocalesOf(ctx context.Context) []string {
	l, _ := ctx.Value(localesKey{}).([]string)
	return l
}

// displayText is a value as one line of text: a Translatable value in the
// panel's languages in order (the default first), a time to the minute with
// its zone, which the reader cannot know, anything else as it is.
func displayText(ctx context.Context, v any) string {
	v = deref(v)
	if s, ok := v.(string); ok && strings.HasPrefix(strings.TrimSpace(s), "{") {
		if t := translationsOf(s, ""); len(t) > 0 && t[""] == "" {
			return Translation(t, contentLocalesOf(ctx)...)
		}
	}
	switch t := v.(type) {
	case nil:
		return ""
	case calendarDate:
		return time.Time(t).Format(time.DateOnly)
	case time.Time:
		return t.Format("2006-01-02 15:04 MST")
	}
	return def.Text(v)
}

// translationsOf reads a stored value: its JSON object, or plain text (a
// value written before the field was Translatable), which belongs to the
// default locale.
func translationsOf(value any, defaultLocale string) translations {
	s, _ := deref(value).(string)
	out := translations{}
	if s == "" {
		return out
	}
	if strings.HasPrefix(strings.TrimSpace(s), "{") {
		var m map[string]string
		if json.Unmarshal([]byte(s), &m) == nil {
			return m
		}
	}
	out[defaultLocale] = s
	return out
}

func (p *Panel) defaultLocale() string {
	if len(p.cfg.ContentLocales) > 0 {
		return p.cfg.ContentLocales[0]
	}
	return ""
}

// checkTranslatable refuses a Translatable field of a type that cannot be,
// and one in a panel with fewer than two content languages.
func (p *Panel) checkTranslatable(form string, fields []field.Field) error {
	for _, f := range fields {
		s := fieldDef(f)
		if !s.Translatable {
			continue
		}
		if !slices.Contains(translatableTypes, s.Type) {
			return fmt.Errorf("admin: field %s of %s is Translatable, but a %s field cannot be; Text, Textarea, Markdown and RichText can", s.Name, form, s.Type)
		}
		if s.Rules.Unique != "" {
			// It would compare the languages together with every other
			// record's, and find no two alike.
			return fmt.Errorf("admin: field %s of %s is Translatable and Unique, which cannot be checked for one language; take Unique off, or keep the unique name in a field of its own", s.Name, form)
		}
		if len(p.cfg.ContentLocales) < 2 {
			return fmt.Errorf("admin: field %s of %s is Translatable; list the content languages in Config.ContentLocales, the default first", s.Name, form)
		}
	}
	return nil
}

// openValues turns the stored values a form opens with into what it shows:
// a Translatable one into its languages. Rich text goes into the editor as
// HTML, so it is cleaned on the way out as on the detail page, in each
// language: a value written by another app or a job never reaches the panel's
// page as markup.
func (p *Panel) openValues(fields []field.Field, values map[string]any) {
	for _, f := range fields {
		if s := fieldDef(f); s.Translatable && values[s.Name] != nil {
			values[s.Name] = translationsOf(values[s.Name], p.defaultLocale())
		}
	}
	cleanRichFields(fields, values)
}

// translatableInput checks a Translatable value, one language at a time
// with the field's own rules, and returns it as the JSON the column keeps.
// A plain string is the default language's text; on an edit the other
// languages keep what they had, so an API call or an inline edit sending
// one string never erases the translations.
func (p *Panel) translatableInput(r *web.Request, res Resource, f field.Field, raw any, currentKey string, saved func([]string) (map[string]any, error), errs fieldErrors) (any, error) {
	spec := fieldDef(f)
	var in map[string]any
	switch v := raw.(type) {
	case nil:
		in = map[string]any{}
	case string:
		in = map[string]any{}
		if saved != nil {
			row, err := saved([]string{spec.Name})
			if err != nil {
				return nil, err
			}
			for locale, text := range translationsOf(row[spec.Name], p.defaultLocale()) {
				in[locale] = text
			}
		}
		in[p.defaultLocale()] = v
	case map[string]any:
		in = v
	default:
		errs.add(spec.Name, "string", nil)
		return nil, nil
	}
	out := translations{}
	for _, locale := range p.cfg.ContentLocales {
		value, rule := normalize(spec, in[locale])
		if rule != "" {
			errs.add(spec.Name, rule, nil)
			return nil, nil
		}
		if value == nil {
			if spec.Rules.Required && locale == p.defaultLocale() {
				errs.add(spec.Name, "required", nil)
				return nil, nil
			}
			continue
		}
		if ok, err := p.checkRules(r, res, f, value, currentKey, true, errs); err != nil || !ok {
			return nil, err
		}
		out[locale] = fmt.Sprint(value)
	}
	if len(out) == 0 {
		return nil, nil
	}
	text, err := json.Marshal(out)
	return string(text), err
}

// translatableNames are a form's Translatable fields.
func translatableNames(fields []field.Field) []string {
	var out []string
	for _, f := range fields {
		if fieldDef(f).Translatable {
			out = append(out, fieldDef(f).Name)
		}
	}
	return out
}

// expandTranslations turns Translatable values on rows into objects, so the
// browser shows each user's language; plain text becomes the default's.
func (p *Panel) expandTranslations(res Resource, cols []def.Column, rows []map[string]any) {
	names := translatableNames(formOf(res))
	if len(names) == 0 {
		return
	}
	for _, c := range cols {
		if !slices.Contains(names, c.Name) {
			continue
		}
		for _, row := range rows {
			if v, ok := row[c.Name]; ok && deref(v) != nil {
				row[c.Name] = translationsOf(v, p.defaultLocale())
			}
		}
	}
}
