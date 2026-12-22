// Package column describes the columns of a resource's list table.
//
//	column.Text("name").Sortable().Searchable()
//	column.Badge("published").Map(map[any]string{true: "Live", false: "Draft"})
//	column.Date("created_at").Since()
//
// A column's name is the database column it shows.
package column

import (
	"fmt"
	"slices"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Column is one column of a list table. Build it with Text, Number, Money,
// Badge, Boolean, Toggle, Date, BelongsTo, BelongsToMany, Image, Tags, Color
// or Markdown, then chain the options.
type Column struct {
	spec def.Column
}

// BelongsToMany shows the Display values of the rows of another resource
// linked to each record through a pivot table, as chips. Through names the
// table; the column's name is free (it is not a column of the model):
//
//	column.BelongsToMany("features", "features").Through("company_feature", "company_id", "feature_id")
func BelongsToMany(name, resource string) Column {
	c := newColumn("belongs_to_many", name)
	c.spec.Resource = resource
	return c
}

// Through names a BelongsToMany column's pivot table and its two columns.
func (c Column) Through(table, own, related string) Column {
	c.spec.Pivot = &def.Pivot{Table: table, Own: own, Related: related}
	return c
}

// Image shows a thumbnail of the image whose path the column holds; for a
// field.File(...).Multiple(n) column, the first one and how many more, and
// on the detail page all of them.
func Image(name string) Column {
	c := newColumn("image", name)
	c.spec.Disk = "public"
	return c
}

// Disk names the storage disk an Image column's paths are on.
func (c Column) Disk(name string) Column { c.spec.Disk = name; return c }

// BelongsTo shows the Display column of the row another resource's id points
// to, e.g. a company's category name instead of its category_id.
func BelongsTo(name, resource string) Column {
	c := newColumn("relation", name)
	c.spec.Resource = resource
	return c
}

// Display names the column a BelongsTo or BelongsToMany column shows, e.g.
// "title".
// Without it the panel uses the first of name, title, label, number, code and email the other model has, else its id; a Display that is not a column stops the app at startup.
func (c Column) Display(col string) Column { c.spec.Display = col; return c }

// Text shows a value as plain text.
func Text(name string) Column { return newColumn("text", name) }

// Number shows a value right-aligned with digit grouping.
func Number(name string) Column { return newColumn("number", name) }

// Tags shows a comma-joined list ("wifi, terrace") as chips.
func Tags(name string) Column { return newColumn("tags", name) }

// Color shows a "#rrggbb" value as a swatch beside its code.
func Color(name string) Column { return newColumn("color", name) }

// Markdown shows Markdown source: tables show its first line as plain text,
// the detail page the whole of it rendered.
func Markdown(name string) Column { return newColumn("markdown", name) }

// Toggle shows a boolean as a switch the user can flip in the table. The
// resource's Form must have a field of the same name, so the change goes
// through its rules and the user's update permission; otherwise the switch
// is read-only.
func Toggle(name string) Column { return newColumn("toggle", name) }

// KeyValue shows a field.KeyValue column: tables show the first pair and
// how many more there are, the detail page all of them as a list.
func KeyValue(name string) Column { return newColumn("key_value", name) }

// Repeater shows a field.Repeater column: tables show how many items it
// holds, the detail page every item as a row of a small table, headed by
// the form's sub-field labels.
func Repeater(name string) Column { return newColumn("repeater", name) }

// RichText shows a field.RichText column: tables show its first line as
// plain text, the detail page the formatted text.
func RichText(name string) Column { return newColumn("rich_text", name) }

// Badge shows a value as a small coloured label; Map renames values.
func Badge(name string) Column { return newColumn("badge", name) }

// Boolean shows a true/false value as a check mark or a dash.
func Boolean(name string) Column { return newColumn("boolean", name) }

// Date shows a date or time; Since shows it as "3 days ago".
func Date(name string) Column { return newColumn("date", name) }

// Section starts a titled card on the detail page: every column after it,
// up to the next Section, shows in it as a label above its value, on a grid
// of two columns unless Columns says otherwise. Use it in Detail(), not in
// Table().
//
//	column.Section("Contact").Columns(3), column.Text("phone"), column.Text("email").Span(2),
func Section(title string) Column {
	return Column{def.Column{Type: "section", Label: title}}
}

// Columns lays a detail Section out on a grid of n columns (1 to 4).
func (c Column) Columns(n int) Column { c.spec.Columns = n; return c }

// Span makes the value n columns wide in its detail Section.
func (c Column) Span(n int) Column { c.spec.Span = n; return c }

// Help adds a line under a Section's title.
func (c Column) Help(text string) Column { c.spec.Help = text; return c }

// Component draws the column's values (in the list, on the detail page and
// on custom pages) with the app's own React component, registered with
// window.Admin.register("column", name, fn). CSV export, search and sort
// still use the column's type. If the component is missing or throws, the
// built-in cell is shown.
func (c Column) Component(name string) Column { c.spec.Component = name; return c }

func newColumn(kind, name string) Column {
	return Column{def.Column{Type: kind, Name: name, Label: def.Humanize(name)}}
}

// Label replaces the header, which defaults to the humanized name.
func (c Column) Label(label string) Column { c.spec.Label = label; return c }

// Editable lets the user change the value right in the table: a click
// opens an input, Enter or leaving it saves, Escape cancels. It saves
// through the form field of the same name (a Text, Email, Number, Money or
// Select field), with that field's rules and the resource's Can, as the
// edit form would; without such a field the app refuses to start.
func (c Column) Editable() Column { c.spec.Editable = true; return c }

// Sortable lets the user sort the table by this column.
func (c Column) Sortable() Column { c.spec.Sortable = true; return c }

// Searchable includes this column in the table's search box.
func (c Column) Searchable() Column { c.spec.Searchable = true; return c }

// Since shows a date relative to now. Only for Date columns.
func (c Column) Since() Column { c.spec.Since = true; return c }

// VisibleTo shows the column only to users for whom allow returns true,
// e.g. only admins see a cost column. To others the panel neither sends
// nor sorts, searches or filters by it, CSV exports leave it out, and the
// form goes without its field.
func (c Column) VisibleTo(allow func(r *web.Request) bool) Column { c.spec.Visible = allow; return c }

// HiddenByDefault starts the column switched off; the user can show it from the
// table's column picker.
func (c Column) HiddenByDefault() Column { c.spec.Hidden = true; return c }

// Map shows each value as the label it maps to, e.g. true → "Live".
func (c Column) Map(labels map[any]string) Column {
	c.spec.Map = make(map[string]string, len(labels))
	for k, v := range labels {
		c.spec.Map[fmt.Sprint(k)] = v
	}
	return c
}

// BadgeTones are the tones a Badge value may take, each from the theme's
// tokens: neutral (grey), accent, positive, warning and danger. Each call
// returns a list of its own.
func BadgeTones() []string { return slices.Clone(badgeTones) }

var badgeTones = []string{"neutral", "accent", "positive", "warning", "danger"}

// Tones colours a Badge's values by what they mean, so "Draft" is grey and
// "On sale" green in every theme:
//
//	column.Badge("status").Tones(map[any]string{"active": "positive", "draft": "neutral", "archived": "warning"})
//
// Values without a tone keep a colour derived from the value itself. A tone
// outside BadgeTones stops the app at startup.
func (c Column) Tones(tones map[any]string) Column {
	c.spec.Tones = make(map[string]string, len(tones))
	for k, v := range tones {
		c.spec.Tones[fmt.Sprint(k)] = v
	}
	return c
}

// The summaries Sum and Avg add to the definition's Summary.
const (
	sumSummary = "sum"
	avgSummary = "avg"
)

// Sum shows the column's total over every row the list holds (all pages,
// after filters and search) under the table.
func (c Column) Sum() Column { c.spec.Summary = append(c.spec.Summary, sumSummary); return c }

// Avg shows the column's average, like Sum. Empty values are left out.
func (c Column) Avg() Column { c.spec.Summary = append(c.spec.Summary, avgSummary); return c }

// The panel reads a column through def.Bridges; it is not the apps' API.
func init() {
	def.Bridges.Column = func(c Column) def.Column { return c.spec }
}
