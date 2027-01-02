package admin

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
)

// A Repeater field is a list of small forms stored as JSON in one text
// column: each item is checked with its sub-fields' own rules, exactly as if
// it were a form of its own, and an error is reported on "name.index.sub",
// e.g. "branches.1.phone".

const repeaterType = "repeater"

// repeaterSubTypes are the inputs a Repeater item may hold: values that fit
// in JSON and need nothing outside the item (no upload, no other table, no
// hashing).
var repeaterSubTypes = []string{"text", "textarea", "markdown", "number", "email", "select", "radio", "toggle", "date", "datetime", "time", "color", "tags", "hidden", "section"}

// checkRepeater rejects at startup a Repeater the panel could not store or
// check: no sub-fields, a sub-field of a type that does not fit in an item,
// a Unique rule (an item has no row of its own), a Translatable one, or two
// sub-fields with one name. of is what a message calls the form (namedForm).
func checkRepeater(of string, f field.Field) error {
	s := fieldDef(f)
	subs := readField(f).Children
	if len(subs) == 0 {
		return fmt.Errorf("admin: Repeater %s of %s has no Schema", s.Name, of)
	}
	seen := map[string]bool{}
	for _, sub := range subs {
		ss := fieldDef(sub)
		if !slices.Contains(repeaterSubTypes, ss.Type) {
			return fmt.Errorf("admin: Repeater %s of %s: a %s field cannot go in a Repeater (allowed: %s)", s.Name, of, ss.Type, strings.Join(repeaterSubTypes, ", "))
		}
		if ss.Rules.Unique != "" {
			return fmt.Errorf("admin: Repeater %s of %s: sub-field %s cannot be Unique", s.Name, of, ss.Name)
		}
		// The items are stored together, as one JSON value: one sub-field
		// cannot be kept from some users. Hide the whole Repeater instead.
		if ss.Visible != nil {
			return fmt.Errorf("admin: Repeater %s of %s: sub-field %s cannot have VisibleTo; put VisibleTo on the Repeater", s.Name, of, ss.Name)
		}
		// Within that value the form that opens it again would show the
		// languages as the JSON they are stored in.
		if ss.Translatable {
			return fmt.Errorf("admin: Repeater %s of %s: sub-field %s cannot be Translatable; give each language a sub-field of its own", s.Name, of, ss.Name)
		}
		if fieldDef(sub).IsInput() {
			if seen[ss.Name] {
				return fmt.Errorf("admin: Repeater %s of %s has two sub-fields named %s", s.Name, of, ss.Name)
			}
			seen[ss.Name] = true
		}
	}
	if s.ItemLabel != "" && !seen[s.ItemLabel] {
		return fmt.Errorf("admin: Repeater %s of %s titles its items with %q, which is not one of its sub-fields", s.Name, of, s.ItemLabel)
	}
	return nil
}

// repeaterItems reads a Repeater value: a list of objects, or the same list
// as JSON text (an edit form sends back what it loaded). Anything else is
// not a list.
func repeaterItems(raw any) ([]map[string]any, bool) {
	if s, ok := raw.(string); ok {
		if strings.TrimSpace(s) == "" {
			return nil, true
		}
		var list []any
		if err := json.Unmarshal([]byte(s), &list); err != nil {
			return nil, false
		}
		raw = list
	}
	if raw == nil {
		return nil, true
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		out = append(out, m)
	}
	return out, true
}

// repeaterInput checks a Repeater's items and returns them as JSON text, or
// nil for none. Item errors are added to errs under "name.index.sub".
func (p *Panel) repeaterInput(r *web.Request, res Resource, f field.Field, raw any, errs fieldErrors) (any, error) {
	spec := fieldDef(f)
	items, ok := repeaterItems(raw)
	if !ok {
		errs.add(spec.Name, "repeater", nil)
		return nil, nil
	}
	switch {
	case len(items) == 0 && spec.Rules.Required:
		errs.add(spec.Name, "required", nil)
		return nil, nil
	case spec.MinItems > 0 && len(items) < spec.MinItems:
		errs.add(spec.Name, "min_items", spec.MinItems)
		return nil, nil
	case spec.MaxItems > 0 && len(items) > spec.MaxItems:
		errs.add(spec.Name, "max_items", spec.MaxItems)
		return nil, nil
	case len(items) == 0:
		return nil, nil
	}

	failed := false
	out := make([]map[string]any, 0, len(items))
	for i, item := range items {
		// Each item is a create of its own: defaults fill what it leaves out,
		// and its VisibleWhen rules look at its own values.
		values, itemErrs, err := p.formInput(r, res, readField(f).Children, item, "")
		if err != nil {
			return nil, err
		}
		for name, list := range itemErrs {
			errs[fmt.Sprintf("%s.%d.%s", spec.Name, i, name)] = list
			failed = true
		}
		// An empty value is left out rather than stored as null.
		for k, v := range values {
			if v == nil {
				delete(values, k)
			}
		}
		out = append(out, values)
	}
	if failed {
		return nil, nil
	}
	text, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return string(text), nil
}

// repeaterText writes a Repeater value for a spreadsheet: each item's values
// in sub-field order as a cell of their own would hold them, items separated
// by "; ".
func repeaterText(subs []field.Field, v any, zone *time.Location) string {
	items, ok := repeaterItems(deref(v))
	if !ok {
		return fmt.Sprint(deref(v))
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		var vals []string
		for _, sub := range subs {
			if !fieldDef(sub).IsInput() {
				continue
			}
			if s := repeaterSubText(fieldDef(sub).Type, item[fieldDef(sub).Name], zone); s != "" {
				vals = append(vals, s)
			}
		}
		parts = append(parts, strings.Join(vals, ", "))
	}
	return strings.Join(parts, "; ")
}

// repeaterSubText is one value of an item, which its JSON holds a day or a
// time of as a moment in UTC.
func repeaterSubText(kind string, v any, zone *time.Location) string {
	if s, ok := v.(string); ok && (kind == "date" || kind == "datetime") {
		if t, err := time.Parse(time.RFC3339, s); err == nil && kind == "date" {
			return t.UTC().Format(time.DateOnly)
		} else if err == nil {
			return momentText(t.In(zone))
		}
	}
	return def.Text(v)
}
