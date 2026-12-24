package admin

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// attachedValue is what one field keeps outside the record's own row: its
// links, files or shared tags.
type attachedValue struct {
	shown any    // for the activity log and listeners; nil when empty
	state string // differs when anything about it does, the order included
}

// attached reads the fields named by names that keep their value outside
// the record's row.
func (p *Panel) attached(r *web.Request, res Resource, fields []field.Field, key string, names []string) (map[string]attachedValue, error) {
	out := map[string]attachedValue{}
	for _, f := range fields {
		s := fieldDef(f)
		if !slices.Contains(names, s.Name) {
			continue
		}
		switch {
		case s.Type == manyType:
			opts, err := p.visibleLinks(r, res, s, key)
			if err != nil {
				return nil, err
			}
			ids := make([]string, len(opts))
			for i, o := range opts {
				ids[i] = fmt.Sprint(o.Value)
			}
			slices.Sort(ids)
			out[s.Name] = attachedValue{namesOf(s, opts), strings.Join(ids, ",")}
		case s.Type == mediaType:
			rows, err := mediaRows(r, res.Meta().Slug, []string{key}, s.Name)
			if err != nil {
				return nil, err
			}
			files, state := make([]string, len(rows)), ""
			for i, row := range rows {
				alt, _ := deref(row.Alt).(string)
				if files[i] = row.Name; alt != "" {
					files[i] += " (" + alt + ")"
				}
				state += fmt.Sprintf("%d %q ", row.ID, alt)
			}
			out[s.Name] = attachedValue{nilIfEmpty(strings.Join(files, ", ")), state}
		case isSharedTags(s):
			tags, err := tagsFor(r, res.Meta().Slug, []string{key}, s.Shared)
			if err != nil {
				return nil, err
			}
			list := strings.Join(tags[key], ", ")
			out[s.Name] = attachedValue{nilIfEmpty(list), list}
		}
	}
	return out, nil
}

// attachedChanges are the fields whose value is another after than before.
func attachedChanges(before, after map[string]attachedValue) map[string]Change {
	out := map[string]Change{}
	for name, now := range after {
		if now.state != before[name].state {
			out[name] = Change{From: before[name].shown, To: now.shown}
		}
	}
	return out
}

// attachedNames are the fields a save writes outside the record's row.
func attachedNames(picked, tags map[string][]string, media map[string]mediaList) []string {
	return slices.Concat(slices.Collect(maps.Keys(picked)), slices.Collect(maps.Keys(tags)), slices.Collect(maps.Keys(media)))
}

// touch moves updated_at on after a change to what the record holds outside
// its row, unless the save has moved it from the version was: someone who
// has the record open is then told, as for any other change. The record is
// found whatever Query says, as the save itself may have taken it out of
// what the user sees.
func (b Base[T]) touch(r *web.Request, rawKey, was string) error {
	if !lg.HasColumn(b.modelType(), updatedAt) {
		return nil
	}
	m, err := b.one(r, rawKey, model.Query[T]())
	if err != nil {
		return err
	}
	if versionOf(lg.Values(m, []string{updatedAt})) != was {
		return nil
	}
	return model.Update(r, m, db.Values{updatedAt: date.Now(r)})
}
