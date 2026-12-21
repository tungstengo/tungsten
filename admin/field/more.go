package field

import (
	"strings"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Money is an amount of a currency, stored in an integer column in minor
// units (cents), so no amount is ever rounded by floating point: the user
// types 12.50, the column gets 1250. Min and Max are in whole amounts
// (Min(0) refuses a negative price). Show it with column.Money.
//
// Through the JSON API a number is minor units and a string is an amount
// as written ("12.50"), which is also how a CSV import reads it.
func Money(name string) Field {
	f := newField("money", name)
	f.spec.Currency = "USD"
	return f
}

// Currency sets a Money field's ISO 4217 code, "USD" by default; it decides
// how many digits follow the point (def.MinorDigits).
func (f Field) Currency(code string) Field { f.spec.Currency = strings.ToUpper(code); return f }

// MinorDigits is how many digits a Money field's currency has after the
// point.
func (s Spec) MinorDigits() int { return def.MinorDigits(s.Currency) }

// Time picks a time of day, stored as text: "09:30".
func Time(name string) Field { return newField("time", name) }

// CheckboxList picks any number of fixed Options, all shown as checkboxes,
// stored in a text column as a JSON array of the values (["wifi","parking"]).
// Every value must be one of the options. Show it with column.Tags, and
// Map for the options' labels.
func CheckboxList(name string) Field { return newField("checkbox_list", name) }

// Media attaches files to the record in a collection named after the
// field, kept by the panel (its admin_media table) rather than in a model
// column, so any resource can have one without a schema change. Image()
// takes pictures only and makes their thumbnails; Multiple(n) allows up to
// n files (one without it); MaxKB (10 MB unless set) and Disk as on File.
// Each file keeps its name, size, order and, for a picture, its alt text
// and size in pixels. Show it with column.Media; read it in the app with
// admin.MediaOf.
func Media(name string) Field {
	f := newField("media", name)
	// The public disk, as for File: a picture needs an address to show.
	f.spec.Disk, f.spec.MaxKB = "public", 10*1024
	return f
}

// Shared keeps a Tags field's tags in the panel's tag tables instead of a
// model column (the model needs no field for it): the form suggests the
// pool's tags as the user types, most used first, a Tags filter finds
// records by tag, and "Vegan" and " vegan" are one tag. The pool is the
// field's name, or the type given, which fields of other resources may
// share. Under tenancy each tenant has its own pool. Show it with
// column.Tags(name).Shared(); read it in the app with admin.TagsOf.
func (f Field) Shared(pool ...string) Field {
	f.spec.Shared = f.spec.Name
	if len(pool) > 0 && pool[0] != "" {
		f.spec.Shared = pool[0]
	}
	return f
}

// Translatable keeps one value per content language (Config.ContentLocales) in
// the field's column, as JSON: {"en": "Tea", "tr": "Çay"}. The form shows
// a language switcher; Required asks for the first (default) language
// only, the other rules apply to each. Text, Textarea, Markdown and
// RichText fields may be Translatable. Read a value in the app with
// admin.Translation(value, "tr").
func (f Field) Translatable() Field { f.spec.Translatable = true; return f }

// WithoutUnique is the field without its Unique rule.
func (f Field) WithoutUnique() Field { f.spec.Rules.Unique = ""; return f }
