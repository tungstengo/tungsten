// Package field describes the inputs of a resource's create and edit form.
//
//	field.Text("name").Label("Company").Required().Max(160)
//	field.Select("city").Options(cities).Required()
//	field.BelongsTo("category_id", "categories").Display("name").Required()
//	field.Toggle("published")
//
// A field's name is the database column it writes. Only columns listed in a
// resource's Form are ever written, whatever the request sends.
package field

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Field is one form input. Build it with Text, Textarea, Markdown, Number,
// Money, Email, Password, Select, Radio, CheckboxList, Tags, Toggle, Color,
// Slug, Date, DateTime, Time, File, BelongsTo, BelongsToMany or Hidden;
// Section groups the fields after it.
type Field struct {
	spec  Spec
	regex *regexp.Regexp
	// children are a Repeater's sub-fields.
	children []Field
}

// Spec is the field as the panel's frontend receives it in the schema.
type Spec struct {
	Type string `json:"type"`
	// Component names a React component the app registered with
	// window.Admin.register("field", name, ...), drawn instead of the
	// built-in input.
	Component   string   `json:"component,omitempty"`
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Help        string   `json:"help,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Searchable  bool     `json:"searchable,omitempty"`
	// Resource and Display are set on BelongsTo and BelongsToMany fields.
	Resource string `json:"resource,omitempty"`
	Display  string `json:"display,omitempty"`
	// Pivot is set on BelongsToMany fields; the browser never needs it.
	Pivot *def.Pivot `json:"-"`
	// Image, Disk and MaxKB are set on File fields; Multiple and MaxFiles
	// on a File field that holds a list of files.
	Multiple bool   `json:"multiple,omitempty"`
	MaxFiles int    `json:"max_files,omitempty"`
	Image    bool   `json:"image,omitempty"`
	Disk     string `json:"disk,omitempty"`
	MaxKB    int    `json:"max_kb,omitempty"`
	// Keys are a KeyValue field's suggested keys, filled in on create.
	Keys []string `json:"keys,omitempty"`
	// KeyLabel and ValueLabel head a KeyValue field's two columns.
	KeyLabel   string `json:"key_label,omitempty"`
	ValueLabel string `json:"value_label,omitempty"`
	// From is the field a Slug field is generated from.
	From string `json:"from,omitempty"`
	// Translatable fields keep one value per Config.ContentLocales language.
	Translatable bool `json:"translatable,omitempty"`
	// Shared is a Tags field's tag pool when the panel keeps its tags; see
	// Shared.
	Shared string `json:"shared,omitempty"`
	// Currency is a Money field's ISO 4217 code.
	Currency string `json:"currency,omitempty"`
	// Width is "half" for a field that shares its row with its neighbour.
	Width string `json:"width,omitempty"`
	// Columns is a Section's grid, 1 to 4 columns on wide screens.
	Columns int `json:"columns,omitempty"`
	// Span is how many of its section's columns a field takes.
	Span int `json:"span,omitempty"`
	// Fields are a Repeater's sub-fields; MinItems and MaxItems bound how
	// many items it holds; AddLabel names its add button; ItemLabel is the
	// sub-field whose value titles each item.
	Fields    []Spec `json:"fields,omitempty"`
	MinItems  int    `json:"min_items,omitempty"`
	MaxItems  int    `json:"max_items,omitempty"`
	AddLabel  string `json:"add_label,omitempty"`
	ItemLabel string `json:"item_label,omitempty"`
	// Default fills the field on the create form, and is written when a
	// create request leaves the field out.
	Default any `json:"default,omitempty"`
	// ReadOnly fields are shown but never written; on create a read-only
	// field with a Default writes it.
	ReadOnly bool `json:"read_only,omitempty"`
	// When shows the field, and accepts its value, only while another
	// field holds one of the listed values.
	When *Condition `json:"when,omitempty"`
	// Only is "create" or "edit" for a field shown on one form only.
	Only string `json:"only,omitempty"`
	// Visible, when set, decides per request whether the user may see and
	// write the field at all.
	Visible func(r *web.Request) bool `json:"-"`
	Rules   Rules                     `json:"rules"`
}

// File uploads a file to a storage disk; the column stores its path.
func File(name string) Field {
	f := newField("file", name)
	f.spec.Disk, f.spec.MaxKB = "public", 5*1024
	return f
}

// Image accepts only images (checked from the file's bytes, not its name)
// and shows a preview.
func (f Field) Image() Field { f.spec.Image = true; return f }

// Multiple lets a File field hold a list of files, e.g. a gallery of
// photos, at most max of them. The column stores the paths as a JSON array
// (["admin/companies/a.jpg", ...]) in a text column; their order is the
// order the user arranged.
func (f Field) Multiple(max int) Field {
	f.spec.Multiple, f.spec.MaxFiles = true, max
	return f
}

// RichText is a formatted text editor (bold, italic, headings, lists,
// links, quotes). The column stores HTML, which the panel cleans on every
// save and every display, so only those tags survive; Max counts the
// HTML's characters.
func RichText(name string) Field { return newField("rich_text", name) }

// Disk names the storage disk a File field stores uploads on.
func (f Field) Disk(name string) Field { f.spec.Disk = name; return f }

// MaxKB caps a File field's upload size in kilobytes.
func (f Field) MaxKB(kb int) Field { f.spec.MaxKB = kb; return f }

// Option is one choice of a Select, Radio or CheckboxList field: the same
// type as filter.Option.
type Option = column.Option

// Rules are the field's validation rules; the frontend uses them for hints,
// and the server checks them on every save.
type Rules struct {
	Required bool     `json:"required,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Email    bool     `json:"email,omitempty"`
	Regex    string   `json:"regex,omitempty"`
	// Unique is "table.column": no other row may hold the same value.
	Unique string `json:"unique,omitempty"`
}

// Text is a one-line text input.
func Text(name string) Field { return newField("text", name) }

// Textarea is a multi-line text input.
func Textarea(name string) Field { return newField("textarea", name) }

// Number is a numeric input; Min and Max bound the value.
func Number(name string) Field { return newField("number", name) }

// Email is a text input that must hold an email address.
func Email(name string) Field {
	f := newField("email", name)
	f.spec.Rules.Email = true
	return f
}

// Password is a masked input. It is never sent back to the browser, and an
// empty value on edit leaves the stored value unchanged.
func Password(name string) Field { return newField("password", name) }

// Select picks one of fixed Options.
func Select(name string) Field { return newField("select", name) }

// Toggle is an on/off switch for a boolean column.
func Toggle(name string) Field { return newField("toggle", name) }

// Date picks a calendar date.
func Date(name string) Field { return newField("date", name) }

// DateTime picks a date and time.
func DateTime(name string) Field { return newField("datetime", name) }

// Radio picks one of fixed Options, all shown at once: best for two to
// five choices.
func Radio(name string) Field { return newField("radio", name) }

// Tags is a list of short words, stored in one column joined by commas
// ("vegan, wifi, terrace"). A tag cannot hold a comma itself.
func Tags(name string) Field { return newField("tags", name) }

// Markdown is a multi-line text input with formatting buttons and a
// preview. The column stores the Markdown source.
func Markdown(name string) Field { return newField("markdown", name) }

// Color picks a colour, stored as "#rrggbb".
func Color(name string) Field {
	f := newField("color", name)
	f.spec.Rules.Regex = colorPattern.String()
	f.regex = colorPattern
	return f
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Slug is a URL-safe name ("kardesler-berber"). While creating, the form
// fills it from the field named by from until the user edits it.
func Slug(name, from string) Field {
	f := newField("slug", name)
	f.spec.From = from
	f.spec.Rules.Regex = slugPattern.String()
	f.regex = slugPattern
	return f
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Section starts a titled group of fields: every field after it, up to the
// next Section, belongs to it. It writes no column.
//
//	field.Section("Contact").Help("Shown on the public page"),
//	field.Text("phone").Half(), field.Email("email").Half(),
func Section(title string) Field {
	return Field{spec: Spec{Type: "section", Label: title}}
}

// Tab starts a tab of the form: every field and Section after it, up to the
// next Tab, shows under it. A form uses Tabs or Steps, not both, and its
// first field comes after its first Tab.
//
//	field.Tab("General"), field.Text("name"), ...,
//	field.Tab("Contact"), field.Section("Phone"), field.Text("phone"), ...
func Tab(title string) Field {
	return Field{spec: Spec{Type: "tab", Label: title}}
}

// Step starts a step of a wizard: the form shows one step at a time, with
// Back and Next, and saves on the last. Next checks the step's required
// fields; every rule is checked again on save, and a refused save opens the
// first step with an error.
func Step(title string) Field {
	return Field{spec: Spec{Type: "step", Label: title}}
}

// Repeater is a list of small forms, stored as JSON in one text column:
// a company's branches, a product's variants, an invoice's lines. Schema
// sets the sub-fields; each item is checked with their rules.
//
//	field.Repeater("branches").Label("Branches").Schema(
//		field.Text("name").Required().Half(),
//		field.Text("phone").Half(),
//	).ItemLabel("name").MaxItems(10)
//
// Sub-fields may be Text, Textarea, Markdown, Number, Email, Select, Radio,
// Toggle, Date, DateTime, Color, Tags, Hidden and Section, without Unique.
func Repeater(name string) Field { return newField("repeater", name) }

// Schema sets a Repeater's sub-fields, in order.
func (f Field) Schema(fields ...Field) Field {
	f.children = fields
	f.spec.Fields = make([]Spec, len(fields))
	for i, c := range fields {
		f.spec.Fields[i] = c.spec
	}
	return f
}

// Children returns a Repeater's sub-fields.
func (f Field) Children() []Field { return f.children }

// MinItems and MaxItems bound how many items a Repeater holds.
func (f Field) MinItems(n int) Field { f.spec.MinItems = n; return f }

// MaxItems caps how many items a Repeater holds, or pairs a KeyValue.
func (f Field) MaxItems(n int) Field { f.spec.MaxItems = n; return f }

// AddLabel names a Repeater's add button, e.g. "Add branch".
func (f Field) AddLabel(label string) Field { f.spec.AddLabel = label; return f }

// ItemLabel titles each Repeater item with one sub-field's value, e.g. the
// branch's name.
func (f Field) ItemLabel(sub string) Field { f.spec.ItemLabel = sub; return f }

// Columns lays a Section's fields out on a grid of n columns (1 to 4) on
// wide screens; fields take one column unless Span says more.
//
//	field.Section("Address").Columns(3), field.Text("street").Span(2), field.Text("zip"),
func (f Field) Columns(n int) Field { f.spec.Columns = n; return f }

// Span makes the field n columns wide in a Section with Columns.
func (f Field) Span(n int) Field { f.spec.Span = n; return f }

// Condition is a VisibleWhen rule: Field must hold one of Values.
type Condition struct {
	Field  string `json:"field"`
	Values []any  `json:"values"`
}

// Default pre-fills the field on the create form, e.g. Default("Ankara") or
// Default(true); a create request that leaves the field out gets it too.
func (f Field) Default(v any) Field { f.spec.Default = v; return f }

// ReadOnly shows the field disabled. The server never writes it from a
// request, so it is safe for values set by code, such as an external id.
func (f Field) ReadOnly() Field { f.spec.ReadOnly = true; return f }

// VisibleWhen shows the field only while another field of the form holds
// one of values, e.g. VisibleWhen("type", "company") or
// VisibleWhen("published", true). While hidden it is neither checked nor
// written, so its Required rule applies only when it shows.
func (f Field) VisibleWhen(field string, values ...any) Field {
	f.spec.When = &Condition{Field: field, Values: values}
	return f
}

// VisibleTo offers the field only to users for whom allow returns true.
// To others it is not sent, not shown, and never written, whatever the
// request holds; a VisibleWhen rule on it applies on top.
func (f Field) VisibleTo(allow func(r *web.Request) bool) Field { f.spec.Visible = allow; return f }

// OnlyOnCreate shows the field on the create form only; edits keep the
// value it was created with.
func (f Field) OnlyOnCreate() Field { f.spec.Only = "create"; return f }

// OnlyOnEdit shows the field on the edit form only.
func (f Field) OnlyOnEdit() Field { f.spec.Only = "edit"; return f }

// Half lets the field share its row with the next half-width field on wide
// screens.
func (f Field) Half() Field { f.spec.Width = "half"; return f }

// IsInput reports whether the field writes a column; layout markers
// (Section, Tab, Step) do not.
func (f Field) IsInput() bool {
	switch f.spec.Type {
	case "section", "tab", "step":
		return false
	}
	return true
}

// KeyValue is an ordered list of key and value pairs, e.g. opening hours
// ("Monday" → "09:00–18:00") or specifications. The column stores them as a
// JSON array, [{"key":"Monday","value":"09:00–18:00"}], so their order
// survives. Keys must be filled in and unique; Required asks for one pair,
// MaxItems caps the number of pairs (50 without it).
func KeyValue(name string) Field { return newField("key_value", name) }

// Keys suggests the pairs a new record starts with, e.g. the weekdays;
// users may remove them or add others.
func (f Field) Keys(keys ...string) Field { f.spec.Keys = keys; return f }

// Labels heads a KeyValue field's columns, e.g. "Day" and "Hours".
func (f Field) Labels(key, value string) Field {
	f.spec.KeyLabel, f.spec.ValueLabel = key, value
	return f
}

// Hidden is written by the form but not shown, e.g. a fixed value.
func Hidden(name string) Field { return newField("hidden", name) }

// BelongsTo picks a row of another registered resource, by its slug. The
// field's column holds that row's id; Display names the column the picker
// shows and searches.
func BelongsTo(name, resource string) Field {
	f := newField("belongs_to", name)
	f.spec.Resource = resource
	f.spec.Searchable = true
	return f
}

// BelongsToMany picks any number of rows of another registered resource.
// The links live in a pivot table, named by Through; the field's name is
// free (it is not a column of the model), and the model needs no field for
// it:
//
//	field.BelongsToMany("features", "features").Through("company_feature", "company_id", "feature_id")
//
// Saving replaces the record's links with the picked rows, in the same
// transaction as the record; links to rows the user may not see are kept.
func BelongsToMany(name, resource string) Field {
	f := newField("belongs_to_many", name)
	f.spec.Resource = resource
	f.spec.Searchable = true
	return f
}

// Through names a BelongsToMany field's pivot table: own holds this
// resource's id, related the picked row's.
func (f Field) Through(table, own, related string) Field {
	f.spec.Pivot = &def.Pivot{Table: table, Own: own, Related: related}
	return f
}

func newField(kind, name string) Field {
	return Field{spec: Spec{Type: kind, Name: name, Label: def.Humanize(name)}}
}

// Label replaces the field's label, which defaults to the humanized name.
func (f Field) Label(label string) Field { f.spec.Label = label; return f }

// Help adds a hint under the input.
func (f Field) Help(text string) Field { f.spec.Help = text; return f }

// Component draws the field with the app's own React component, registered
// in one of Config.Scripts with window.Admin.register("field", name, fn).
// The field keeps its type: the server reads and checks the value as that
// type (a Number stays a number with its Min and Max), so a component only
// changes how the value is picked. If the component is missing or throws,
// the built-in input is shown.
//
//	field.Number("rating").Min(1).Max(5).Component("stars")
func (f Field) Component(name string) Field { f.spec.Component = name; return f }

// Placeholder sets the input's placeholder text.
func (f Field) Placeholder(text string) Field { f.spec.Placeholder = text; return f }

// Required rejects an empty value.
func (f Field) Required() Field { f.spec.Rules.Required = true; return f }

// Min is the smallest number, or the shortest text in characters.
func (f Field) Min(n float64) Field { f.spec.Rules.Min = &n; return f }

// Max is the largest number, or the longest text in characters.
func (f Field) Max(n float64) Field { f.spec.Rules.Max = &n; return f }

// Regex requires text to match a Go regular expression. It panics on an
// invalid pattern, which is a programming error found at startup.
func (f Field) Regex(pattern string) Field {
	f.regex = regexp.MustCompile(pattern)
	f.spec.Rules.Regex = pattern
	return f
}

// Unique rejects a value another row of table already holds in column.
func (f Field) Unique(table, column string) Field {
	f.spec.Rules.Unique = table + "." + column
	return f
}

// Searchable lets a Select or BelongsTo picker filter its options by typing.
func (f Field) Searchable() Field { f.spec.Searchable = true; return f }

// Display names the column a BelongsTo or BelongsToMany picker shows and
// searches, e.g. "title".
// Without it the panel uses the first of name, title, label, number, code and email the other model has, else its id; a Display that is not a column stops the app at startup.
func (f Field) Display(column string) Field { f.spec.Display = column; return f }

// Options sets a Select's choices. It accepts a []string (value and label
// alike), a map[string]string (value → label, sorted by label), or a
// []field.Option.
func (f Field) Options(options any) Field {
	f.spec.Options = toOptions(options)
	return f
}

// Spec returns the field's description for the schema.
func (f Field) Spec() Spec { return f.spec }

// Pattern returns the compiled Regex rule, or nil.
func (f Field) Pattern() *regexp.Regexp { return f.regex }

func toOptions(options any) []Option {
	switch o := options.(type) {
	case []Option:
		return slices.Clone(o)
	case []string:
		out := make([]Option, len(o))
		for i, v := range o {
			out[i] = Option{Value: v, Label: v}
		}
		return out
	case map[string]string:
		out := make([]Option, 0, len(o))
		for v, l := range o {
			out = append(out, Option{Value: v, Label: l})
		}
		sortOptions(out)
		return out
	default:
		panic(fmt.Sprintf("field: Options takes []string, map[string]string or []field.Option, not %T", options))
	}
}

func sortOptions(opts []Option) {
	// By label, then value: two equal labels must not swap places between
	// loads, as a map's order would make them.
	slices.SortFunc(opts, func(a, b Option) int {
		return cmp.Or(strings.Compare(a.Label, b.Label), strings.Compare(fmt.Sprint(a.Value), fmt.Sprint(b.Value)))
	})
}
