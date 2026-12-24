package admin

import (
	"fmt"
	"strings"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// checkColumns stops the app when a resource's table, detail page, form,
// default sort or search columns name a column its model lacks, a typo
// such as "nmae" included. The panel reads and writes those names on the
// model, so such a column would show empty, such a field would fail to
// save and such a sort or search would fail the list; the startup says
// which one instead. Parts that keep their data elsewhere are left out: layout
// markers, BelongsToMany and Media (in their own tables), and shared Tags
// (a Shared field or column).
func (p *Panel) checkColumns() error {
	for _, res := range p.cfg.Resources {
		meta := res.Meta()
		slug, model := meta.Slug, res.modelType()
		// Meta names columns too: the list sorts by DefaultSort and the
		// search box matches Search, both in SQL.
		if col := strings.TrimPrefix(meta.DefaultSort, "-"); col != "" && !lg.HasColumn(model, col) {
			return fmt.Errorf("admin: DefaultSort %q of %q is not a column of %s; fix the name, or add the field to the model", meta.DefaultSort, slug, model.Name())
		}
		for _, col := range meta.Search {
			if !lg.HasColumn(model, col) {
				return fmt.Errorf("admin: Search column %q of %q is not a column of %s; fix the name, or add the field to the model", col, slug, model.Name())
			}
		}
		elsewhere := map[string]bool{}
		for _, f := range formOf(res) {
			if isSharedTags(fieldDef(f)) {
				elsewhere[fieldDef(f).Name] = true
			}
		}
		stored := func(kind, name string) bool {
			switch kind {
			case "section", "tab", "step", manyType, mediaType:
				return false
			}
			return kind != "tags" || !elsewhere[name]
		}
		check := func(part string, c def.Column) error {
			if !stored(c.Type, c.Name) || (c.Type == "tags" && c.Shared != "") || lg.HasColumn(model, c.Name) {
				return nil
			}
			return fmt.Errorf("admin: %s column %q of %q is not a column of %s; fix the name, or add the field to the model", part, c.Name, slug, model.Name())
		}
		for _, c := range specs(res.Table()) {
			if err := check("table", c); err != nil {
				return err
			}
			// Sorting and searching happen in SQL, on the model's table.
			// What the panel keeps elsewhere (links, uploads, shared tags)
			// would fail every search of the list, and Ctrl+K with it.
			if (c.Sortable || c.Searchable) && (c.Shared != "" || !lg.HasColumn(model, c.Name)) {
				word := "Sortable"
				if c.Searchable {
					word = "Searchable"
				}
				return fmt.Errorf("admin: column %q of %q is %s, but its values are not in a column of %s; leave out .%s(), and give the user a filter instead", c.Name, slug, word, model.Name(), word)
			}
		}
		for _, c := range detailOf(res) {
			if err := check("detail", c); err != nil {
				return err
			}
		}
		for _, f := range formOf(res) {
			s := fieldDef(f)
			if !fieldDef(f).IsInput() || !stored(s.Type, s.Name) || lg.HasColumn(model, s.Name) {
				continue
			}
			return fmt.Errorf("admin: form field %q of %q is not a column of %s; fix the name, or add the field to the model", s.Name, slug, model.Name())
		}
	}
	return nil
}
