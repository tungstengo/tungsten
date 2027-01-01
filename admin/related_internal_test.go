package admin

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// relatedItems names other resources in each of the places that can.
type relatedItems struct {
	editableItems
	filters   []filter.Filter
	actions   []action.Action
	relations []Relation
}

func (r relatedItems) Filters() []filter.Filter { return r.filters }
func (r relatedItems) Actions() []action.Action { return r.actions }
func (r relatedItems) Relations() []Relation    { return r.relations }
func (r relatedItems) Detail() []column.Column  { return r.table }

func TestRelatedResourcesMustBeRegistered(t *testing.T) {
	text := []column.Column{column.Text("name")}
	cases := map[string]struct {
		res      relatedItems
		settings []field.Field
		profile  []field.Field
		want     string
	}{
		"registered":   {res: relatedItems{editableItems: editableItems{table: []column.Column{column.BelongsTo("item_id", "items")}}}},
		"field":        {res: relatedItems{editableItems: editableItems{table: text, form: []field.Field{field.BelongsTo("tag_id", "tags")}}}, want: `field tag_id of "items" names resource "tags"`},
		"many field":   {res: relatedItems{editableItems: editableItems{table: text, form: []field.Field{field.BelongsToMany("tags", "tags")}}}, want: `names resource "tags"`},
		"column":       {res: relatedItems{editableItems: editableItems{table: []column.Column{column.BelongsTo("tag_id", "tags")}}}, want: `column tag_id of "items"`},
		"filter":       {res: relatedItems{editableItems: editableItems{table: text}, filters: []filter.Filter{filter.BelongsTo("tag_id", "tags")}}, want: `filter tag_id of "items"`},
		"action field": {res: relatedItems{editableItems: editableItems{table: text}, actions: []action.Action{action.Bulk("move", "Move").Form(field.BelongsTo("tag_id", "tags")).Handle(nil)}}, want: `action move's field tag_id`},
		"relation":     {res: relatedItems{editableItems: editableItems{table: text}, relations: []Relation{HasMany("tags", "item_id")}}, want: `relation item_id of "items"`},
		"setting":      {res: relatedItems{editableItems: editableItems{table: text}}, settings: []field.Field{field.BelongsTo("home_tag", "tags")}, want: `field home_tag of "settings"`},
		"profile":      {res: relatedItems{editableItems: editableItems{table: text}}, profile: []field.Field{field.BelongsTo("item_id", "tags")}, want: `field item_id of "profile"`},
	}
	for name, c := range cases {
		p := &Panel{cfg: Config{Resources: []Resource{c.res}, Settings: c.settings}, bySlug: map[string]Resource{"items": c.res}}
		if c.profile != nil {
			p.cfg.Profile = Profile[item](c.profile...)
		}
		err := p.checkRelated()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "not registered")):
			t.Errorf("%s: err = %v, want it to say %q", name, err, c.want)
		}
	}
}

// HasMany reads the related model's column: a typo there would fail the
// first page opened with it.
func TestHasManyMustNameAColumn(t *testing.T) {
	for key, want := range map[string]string{
		"name": "",
		"nmae": `HasMany("items", "nmae") of "items" names a column that item does not have`,
	} {
		res := relatedItems{editableItems: editableItems{table: []column.Column{column.Text("name")}}, relations: []Relation{HasMany("items", key)}}
		p := &Panel{cfg: Config{Resources: []Resource{res}}, bySlug: map[string]Resource{"items": res}}
		wantErr(t, key, p.checkRelated(), want)
	}
}

func TestFiltersMustNameModelColumns(t *testing.T) {
	cases := map[string]struct {
		filter filter.Filter
		want   string
	}{
		"column":      {filter.Text("name"), ""},
		"shared tags": {filter.Tags("topics"), ""},
		"its pool":    {filter.Tags("subjects", "topics"), ""},
		"no such tag": {filter.Tags("topisc"), `filter Tags("topisc") of "items" finds nothing`},
		"other pool":  {filter.Tags("topics", "all"), `keeps the pool "all"`},
		"no column":   {filter.Select("colour").Options([]string{"red"}), `filter colour of "items" is not a column of item`},
	}
	for name, c := range cases {
		res := relatedItems{editableItems: editableItems{table: []column.Column{column.Text("name")}, form: []field.Field{field.Tags("topics").Shared()}}, filters: []filter.Filter{c.filter}}
		err := (&Panel{cfg: Config{Resources: []Resource{res}}}).checkFilters()
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

// A table, detail or form name the model lacks, a typo included, stops the
// app at startup; parts kept elsewhere (layout, BelongsToMany, Media,
// shared Tags) need no column.
func TestColumnsMustNameModelColumns(t *testing.T) {
	text := []column.Column{column.Text("name")}
	cases := map[string]struct {
		res  relatedItems
		want string
	}{
		"columns":      {res: relatedItems{editableItems: editableItems{table: text, form: []field.Field{field.Text("name")}}}},
		"kept apart":   {res: relatedItems{editableItems: editableItems{table: append([]column.Column{column.Section("About"), column.BelongsToMany("tags", "items"), column.Media("photos"), column.Tags("topics").Shared()}, text...), form: []field.Field{field.Section("About"), field.Tab("More"), field.BelongsToMany("tags", "items"), field.Media("photos"), field.Tags("topics").Shared(), field.Text("name")}}}},
		"table typo":   {res: relatedItems{editableItems: editableItems{table: []column.Column{column.Text("nmae")}}}, want: `table column "nmae" of "items" is not a column of item`},
		"form typo":    {res: relatedItems{editableItems: editableItems{table: text, form: []field.Field{field.Text("nmae")}}}, want: `form field "nmae" of "items" is not a column of item`},
		"unshared tag": {res: relatedItems{editableItems: editableItems{table: text, form: []field.Field{field.Tags("topics")}}}, want: `form field "topics"`},
	}
	for name, c := range cases {
		err := (&Panel{cfg: Config{Resources: []Resource{c.res}}}).checkColumns()
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}
