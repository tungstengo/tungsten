package admin

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// relatedNames is what the activity log keeps of a relation's value: each
// related record's id and the name it had then, as the writer saw it. A
// reader is given the names of the records they may see, and "#3" for the
// others. As text it is the names, "a, b", which is what a listener of
// RecordChanged gets; of a BelongsTo, it gets the id.
type relatedNames struct {
	id       any         // the record a BelongsTo holds
	Resource string      `json:"_related"`
	Display  string      `json:"display,omitempty"`
	Items    [][2]string `json:"items"` // id, name
}

func (n relatedNames) String() string {
	names := make([]string, len(n.Items))
	for i, item := range n.Items {
		names[i] = item[1]
	}
	return strings.Join(names, ", ")
}

// namesOf is a relation's value for the log, or nil when it holds nothing.
func namesOf(spec def.Field, opts []field.Option) any {
	if len(opts) == 0 {
		return nil
	}
	n := relatedNames{Resource: spec.Resource, Display: spec.Display, Items: make([][2]string, len(opts))}
	for i, o := range opts {
		n.Items[i] = [2]string{fmt.Sprint(o.Value), o.Label}
	}
	return n
}

// nameLogged puts the related records' names in the entries of a form's
// write, where its BelongsTo fields hold an id, so that the history reads
// "Category: Food → Books". Listeners have been given the ids by then. It
// asks once for each field, however many records an import has made. A
// record that the writer may not see, or that is gone, is its number.
func (p *Panel) nameLogged(r *web.Request, res Resource, rows []db.Values) {
	for _, f := range formOf(res) {
		s := fieldDef(f)
		related, ok := p.bySlug[s.Resource]
		if s.Type != "belongs_to" || !ok {
			continue
		}
		held := map[string]bool{}
		for _, row := range rows {
			swapLogged(row["changes"], s.Name, func(id any) any {
				held[fmt.Sprint(id)] = true
				return id
			})
		}
		if len(held) == 0 {
			continue
		}
		opts, err := related.options(r, related, s.Display, "", slices.Collect(maps.Keys(held)), len(held))
		if err != nil {
			slog.ErrorContext(r, "admin: could not name what the activity log holds", "resource", res.Meta().Slug, "field", s.Name, "error", err)
		}
		names := make(map[string]string, len(opts))
		for _, o := range opts {
			names[fmt.Sprint(o.Value)] = o.Label
		}
		for _, row := range rows {
			swapLogged(row["changes"], s.Name, func(id any) any {
				key := fmt.Sprint(id)
				return namesOf(s, []field.Option{{Value: key, Label: cmp.Or(names[key], "#"+key)}})
			})
		}
	}
}

// swapLogged puts f's answer in the place of each value that changes, an
// entry's, holds of a field: one, or an update's two.
func swapLogged(changes any, name string, f func(any) any) {
	swap := func(v any) any {
		if v == nil {
			return nil
		}
		return f(v)
	}
	switch c := changes.(type) {
	case map[string]Change:
		if v, ok := c[name]; ok {
			c[name] = Change{From: swap(v.From), To: swap(v.To)}
		}
	case map[string]any:
		if v, ok := c[name]; ok {
			c[name] = swap(v)
		}
	}
}

// namedValues and namedChanges are values and changes with each relation as
// its text, or its id where it is one record, for listeners.
func namedValues(values map[string]any) map[string]any {
	out := maps.Clone(values)
	for k, v := range out {
		out[k] = namedValue(v)
	}
	return out
}

func namedChanges(changes map[string]Change) map[string]Change {
	out := maps.Clone(changes)
	for k, c := range out {
		out[k] = Change{From: namedValue(c.From), To: namedValue(c.To)}
	}
	return out
}

func namedValue(v any) any {
	if n, ok := v.(relatedNames); ok {
		if n.id != nil {
			return n.id
		}
		return n.String()
	}
	return v
}

// relatedIn reads a logged value as a relation's.
func relatedIn(raw json.RawMessage) (relatedNames, bool) {
	var n relatedNames
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || json.Unmarshal(raw, &n) != nil || n.Resource == "" {
		return n, false
	}
	return n, true
}

// eachLogged hands f every value of an entry's changes, both sides of an
// update's, and returns the changes with what f gives back: nil leaves the
// field out.
func eachLogged(action string, changes json.RawMessage, f func(name string, v json.RawMessage) json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(changes, &fields) != nil {
		return changes
	}
	for name, v := range fields {
		var sides map[string]json.RawMessage
		if action == activityUpdated && json.Unmarshal(v, &sides) == nil && len(sides) == 2 && sides["from"] != nil && sides["to"] != nil {
			from, to := f(name, sides["from"]), f(name, sides["to"])
			if from == nil || to == nil {
				delete(fields, name)
				continue
			}
			fields[name], _ = json.Marshal(map[string]json.RawMessage{"from": from, "to": to})
			continue
		}
		if v = f(name, v); v == nil {
			delete(fields, name)
			continue
		}
		fields[name] = v
	}
	if len(fields) == 0 {
		return nil
	}
	out, err := json.Marshal(fields)
	if err != nil {
		return nil
	}
	return out
}

// nameRelated writes the relations in the entries' changes as their reader
// may see them: the name of each related record that its resource shows
// them, "#3" for the others. A record that is gone keeps its name where the
// resource has no per-record rules, as an entry about it stays readable
// then (entryVisible).
func (p *Panel) nameRelated(r *web.Request, items []activityItem) error {
	ids := map[string][]string{}
	for _, item := range items {
		if !bytes.Contains(item.Changes, []byte(`"_related"`)) {
			continue
		}
		eachLogged(item.Action, item.Changes, func(_ string, v json.RawMessage) json.RawMessage {
			if n, ok := relatedIn(v); ok {
				for _, it := range n.Items {
					ids[n.Resource] = append(ids[n.Resource], it[0])
				}
			}
			return v
		})
	}
	shown := map[string]func(id string) bool{}
	hidden := map[string][]string{}
	for slug, asked := range ids {
		var err error
		if shown[slug], err = p.namesShown(r, slug, asked); err != nil {
			return err
		}
		if related := p.bySlug[slug]; related != nil {
			hidden[slug] = hiddenValues(r, related)
		}
	}
	for i, item := range items {
		res, ok := p.bySlug[item.Resource]
		if !ok || len(item.Changes) == 0 {
			continue
		}
		var old map[string]def.Field
		if !item.Yours && !IsSuper(r) {
			old = namedBefore(res, item.Action)
		}
		if len(old) == 0 && !bytes.Contains(item.Changes, []byte(`"_related"`)) {
			continue
		}
		items[i].Changes = eachLogged(item.Action, item.Changes, func(name string, v json.RawMessage) json.RawMessage {
			if n, ok := relatedIn(v); ok {
				related := p.bySlug[n.Resource]
				for j, it := range n.Items {
					if related == nil || !shown[n.Resource](it[0]) || slices.Contains(hidden[n.Resource], displayColumn(related.modelType(), n.Display)) {
						n.Items[j][1] = "#" + it[0]
					}
				}
				out, _ := json.Marshal(n.String())
				return out
			}
			if spec, ok := old[name]; ok && bytes.HasPrefix(v, []byte(`"`)) && !p.namesOpen(r, spec) {
				return nil
			}
			return v
		})
	}
	return nil
}

// namesShown tells which of the resource's records, by id, its reader may
// see by name.
func (p *Panel) namesShown(r *web.Request, slug string, ids []string) (func(id string) bool, error) {
	none := func(string) bool { return false }
	related, ok := p.bySlug[slug]
	if !ok || related.permits(r, related, OpView) != nil {
		return none, nil
	}
	if !related.rowScoped(related) {
		return func(string) bool { return true }, nil
	}
	seen := map[string]bool{}
	slices.Sort(ids)
	for some := range slices.Chunk(slices.Compact(ids), 500) {
		opts, err := related.options(r, related, "id", "", some, len(some))
		if err != nil {
			return nil, err
		}
		for _, o := range opts {
			seen[fmt.Sprint(o.Value)] = true
		}
	}
	return func(id string) bool { return seen[id] }, nil
}

// namedBefore lists the fields of an entry whose value was logged as names
// alone, with no ids to ask after, before alpha.42: an action's BelongsTo,
// and a form's BelongsToMany.
func namedBefore(res Resource, name string) map[string]def.Field {
	out := map[string]def.Field{}
	for _, f := range formOf(res) {
		if s := fieldDef(f); s.Type == manyType {
			out[s.Name] = s
		}
	}
	for _, a := range actionsOf(res) {
		if readAction(a).Def.Name != name {
			continue
		}
		for _, f := range readAction(a).Fields {
			if s := fieldDef(f); s.Type == "belongs_to" {
				out[s.Name] = s
			}
		}
	}
	return out
}

// namesOpen reports whether the user may see every name a relation can
// hold: the related resource is theirs to view and has no per-record rules.
func (p *Panel) namesOpen(r *web.Request, spec def.Field) bool {
	related, ok := p.bySlug[spec.Resource]
	return ok && related.permits(r, related, OpView) == nil && !related.rowScoped(related) &&
		!slices.Contains(hiddenValues(r, related), displayColumn(related.modelType(), spec.Display))
}
