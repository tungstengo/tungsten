package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

var errNotFound = errors.New("record not found")

// formResource is a Resource with a create/edit form. Resources without a
// Form are read-only in the panel.
type formResource interface {
	Resource
	Form() []field.Field
}

// fieldError names a broken rule; the frontend turns it into a message in
// the user's language. Value carries the rule's parameter, e.g. max 160.
type fieldError struct {
	Rule  string `json:"rule"`
	Value any    `json:"value,omitempty"`
}

type fieldErrors map[string][]fieldError

func (e fieldErrors) add(name, rule string, value any) {
	e[name] = append(e[name], fieldError{Rule: rule, Value: value})
}

// formInput turns a request body into column values for the form's fields,
// checks every rule and returns the values to write. Only fields of the form
// are read, so a request cannot write any other column.
//
// currentKey is the record being edited, or "" when creating.
func (p *Panel) formInput(ctx *web.Request, res Resource, fields []field.Field, body map[string]any, currentKey string) (map[string]any, fieldErrors, error) {
	values := map[string]any{}
	errs := fieldErrors{}
	visible, err := p.visibility(ctx, res, fields, body, currentKey)
	if err != nil {
		return nil, nil, err
	}

	for _, f := range fields {
		if !f.IsInput() {
			continue
		}
		spec := f.Spec()
		if !visible(spec) {
			continue
		}
		raw, sent := body[spec.Name]

		// A create that leaves a field out gets its default...
		if currentKey == "" && !sent && spec.Default != nil {
			raw, sent = spec.Default, true
		}
		if spec.ReadOnly {
			if currentKey == "" && spec.Default != nil {
				values[spec.Name] = spec.Default
			}
			continue
		}

		if spec.Type == manyType {
			if !sent && currentKey != "" {
				continue
			}
			ids, ok := manyIDs(raw)
			if !ok {
				errs.add(spec.Name, "exists", nil)
				continue
			}
			if len(ids) == 0 && spec.Rules.Required {
				errs.add(spec.Name, "required", nil)
				continue
			}
			found, err := p.checkMany(ctx, spec, ids)
			if err != nil {
				return nil, nil, err
			}
			if !found {
				errs.add(spec.Name, "exists", nil)
				continue
			}
			values[spec.Name] = ids
			continue
		}

		if spec.Translatable {
			if !sent && currentKey != "" {
				continue
			}
			before := len(errs[spec.Name])
			value, err := p.translatableInput(ctx, res, f, raw, currentKey, errs)
			if err != nil {
				return nil, nil, err
			}
			if len(errs[spec.Name]) == before {
				values[spec.Name] = value
			}
			continue
		}

		if spec.Type == mediaType {
			if !sent && currentKey != "" {
				continue
			}
			list, ok := mediaInputOf(raw)
			if !ok {
				errs.add(spec.Name, "file_path", nil)
				continue
			}
			before := len(errs[spec.Name])
			if err := p.checkMediaInput(ctx, res, spec, list, currentKey, errs); err != nil {
				return nil, nil, err
			}
			if len(errs[spec.Name]) == before {
				values[spec.Name] = list
			}
			continue
		}

		if spec.Type == repeaterType {
			if !sent && currentKey != "" {
				continue
			}
			value, err := p.repeaterInput(ctx, res, f, raw, errs)
			if err != nil {
				return nil, nil, err
			}
			values[spec.Name] = value
			continue
		}

		// On edit, a password left empty keeps the stored one...
		if spec.Type == "password" && currentKey != "" && isBlank(raw) {
			continue
		}
		// On edit, a field the request leaves out keeps its value...
		if !sent && currentKey != "" {
			continue
		}

		value, rule := normalize(spec, raw)
		if rule == "max_length" && spec.Type == "tags" {
			errs.add(spec.Name, rule, maxTagLength)
			continue
		}
		if rule != "" {
			errs.add(spec.Name, rule, nil)
			continue
		}

		if value == nil {
			if spec.Rules.Required {
				errs.add(spec.Name, "required", nil)
				continue
			}
			values[spec.Name] = nil
			continue
		}

		if ok, err := p.checkRules(ctx, res, f, value, currentKey, errs); err != nil {
			return nil, nil, err
		} else if !ok {
			continue
		}
		if spec.Type == "file" {
			ok, err := p.filesAllowed(ctx, res, spec, value, currentKey)
			if err != nil {
				return nil, nil, err
			}
			if !ok {
				errs.add(spec.Name, "file_path", nil)
				continue
			}
		}

		if spec.Type == "password" {
			hashed, err := hash.Make(ctx, value.(string))
			if err != nil {
				return nil, nil, err
			}
			value = hashed
		}
		if list, ok := value.(fileList); ok {
			text, err := json.Marshal(list)
			if err != nil {
				return nil, nil, err
			}
			value = string(text)
		}
		if list, ok := value.(checkedList); ok {
			text, err := json.Marshal(list)
			if err != nil {
				return nil, nil, err
			}
			value = string(text)
		}
		if n, ok := value.(minorUnits); ok {
			value = int64(n)
		}
		if pairs, ok := value.(keyValueList); ok {
			text, err := json.Marshal(pairs)
			if err != nil {
				return nil, nil, err
			}
			value = string(text)
		}
		values[spec.Name] = value
	}

	return values, errs, nil
}

// visibility returns whether a field takes part in this write: it is not on
// the other form (OnlyOnCreate / OnlyOnEdit), and its VisibleWhen condition
// holds for the request's value of the controlling field, or, on an edit
// that leaves it out, the stored one.
func (p *Panel) visibility(ctx *web.Request, res Resource, fields []field.Field, body map[string]any, currentKey string) (func(field.Spec) bool, error) {
	byName := map[string]field.Spec{}
	for _, f := range fields {
		byName[f.Spec().Name] = f.Spec()
	}
	// The request's value of a controlling field counts only if this write
	// takes it: a read-only, other-form or (by VisibleTo) hidden field would
	// otherwise switch on a field the stored record does not allow...
	takes := func(name string) bool {
		s, ok := byName[name]
		otherForm := (s.Only == "create" && currentKey != "") || (s.Only == "edit" && currentKey == "")
		return ok && !s.ReadOnly && !otherForm
	}
	from := func(name string) bool {
		_, sent := body[name]
		return sent && takes(name)
	}

	var stored []string
	for _, f := range fields {
		if w := f.Spec().When; w != nil && !from(w.Field) && currentKey != "" && !slices.Contains(stored, w.Field) {
			stored = append(stored, w.Field)
		}
	}
	var saved map[string]any
	if len(stored) > 0 {
		var err error
		if saved, err = res.find(ctx, res, currentKey, stored); err != nil {
			return nil, err
		}
	}

	return func(s field.Spec) bool {
		switch {
		case s.Only == "create" && currentKey != "", s.Only == "edit" && currentKey == "":
			return false
		case s.When == nil:
			return true
		}
		var v any
		switch {
		case from(s.When.Field):
			v, _ = normalize(byName[s.When.Field], body[s.When.Field])
		case currentKey != "":
			v = deref(saved[s.When.Field])
		default:
			v, _ = normalize(byName[s.When.Field], byName[s.When.Field].Default)
		}
		return slices.ContainsFunc(s.When.Values, func(want any) bool { return fmt.Sprint(want) == fmt.Sprint(v) })
	}, nil
}

// normalize converts a JSON value to the field's Go value; nil means empty.
// It returns a rule name when the value has the wrong shape.
func normalize(spec field.Spec, raw any) (any, string) {
	if raw == nil {
		if spec.Type == "toggle" {
			return false, ""
		}
		return nil, ""
	}

	switch spec.Type {
	case "toggle":
		switch v := raw.(type) {
		case bool:
			return v, ""
		case string:
			switch strings.ToLower(v) {
			case "1", "true", "on", "yes":
				return true, ""
			case "0", "false", "off", "no", "":
				return false, ""
			}
		case float64:
			return v != 0, ""
		}
		return nil, "boolean"

	case "number":
		switch v := raw.(type) {
		case float64:
			return v, ""
		// A Default written in Go, such as Default(1), is an int...
		case int:
			return float64(v), ""
		case int64:
			return float64(v), ""
		case float32:
			return float64(v), ""
		case string:
			s := strings.TrimSpace(v)
			if s == "" {
				return nil, ""
			}
			n, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
			if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
				return nil, "number"
			}
			return n, ""
		}
		return nil, "number"

	case "date", "datetime":
		s, ok := raw.(string)
		if !ok {
			return nil, "date"
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, ""
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02", "2006-01-02 15:04", "02.01.2006"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t, ""
			}
		}
		return nil, "date"

	case "key_value":
		return keyValues(raw)

	case "money":
		return moneyOf(spec, raw)

	case "time":
		return timeOf(raw)

	case "checkbox_list":
		return checkedOf(raw)

	case "file":
		if spec.Multiple {
			return fileListOf(raw)
		}
		s, ok := raw.(string)
		if !ok {
			return nil, "string"
		}
		if s = strings.TrimSpace(s); s == "" {
			return nil, ""
		}
		return s, ""

	case "rich_text":
		s, ok := raw.(string)
		if !ok {
			return nil, "string"
		}
		if clean := sanitizeHTML(s); clean != "" {
			return clean, ""
		}
		return nil, ""

	case "tags":
		var tags []string
		switch v := raw.(type) {
		case []any:
			for _, t := range v {
				s, ok := t.(string)
				if !ok {
					return nil, "string"
				}
				tags = append(tags, s)
			}
		case string:
			tags = strings.Split(v, ",")
		default:
			return nil, "string"
		}
		for _, t := range tags {
			if utf8.RuneCountInString(strings.TrimSpace(t)) > maxTagLength {
				return nil, "max_length"
			}
		}
		return joinTags(tags), ""

	case "belongs_to":
		switch v := raw.(type) {
		case float64:
			if v != math.Trunc(v) {
				return nil, "exists"
			}
			return strconv.FormatInt(int64(v), 10), ""
		case string:
			if strings.TrimSpace(v) == "" {
				return nil, ""
			}
			return strings.TrimSpace(v), ""
		}
		return nil, "exists"

	default: // text, textarea, email, password, select, hidden
		var s string
		switch v := raw.(type) {
		case string:
			s = v
		case float64:
			s = strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			s = strconv.FormatBool(v)
		default:
			return nil, "string"
		}
		if spec.Type != "password" {
			s = strings.TrimSpace(s)
		}
		if s == "" {
			return nil, ""
		}
		return s, ""
	}
}

// checkRules adds an error for each broken rule and reports whether value
// passed them all.
func (p *Panel) checkRules(ctx *web.Request, res Resource, f field.Field, value any, currentKey string, errs fieldErrors) (bool, error) {
	spec, rules := f.Spec(), f.Spec().Rules
	before := len(errs[spec.Name])

	switch v := value.(type) {
	case string:
		n := float64(utf8.RuneCountInString(v))
		if rules.Min != nil && n < *rules.Min {
			errs.add(spec.Name, "min_length", *rules.Min)
		}
		if rules.Max != nil && n > *rules.Max {
			errs.add(spec.Name, "max_length", *rules.Max)
		}
		if rules.Email {
			if addr, err := mail.ParseAddress(v); err != nil || addr.Address != v || !strings.Contains(v, ".") {
				errs.add(spec.Name, "email", nil)
			}
		}
		if re := f.Pattern(); re != nil && !re.MatchString(v) {
			errs.add(spec.Name, "regex", nil)
		}
	case minorUnits:
		digits := spec.MinorDigits()
		if rules.Min != nil && v.amount(digits) < *rules.Min {
			errs.add(spec.Name, "min", *rules.Min)
		}
		if rules.Max != nil && v.amount(digits) > *rules.Max {
			errs.add(spec.Name, "max", *rules.Max)
		}
	case checkedList:
		// A CSV cell may name an option by its label; it is stored by value.
		for i, item := range v {
			at := slices.IndexFunc(spec.Options, func(o field.Option) bool {
				return fmt.Sprint(o.Value) == item || strings.EqualFold(o.Label, item)
			})
			if at < 0 {
				errs.add(spec.Name, "in", nil)
				break
			}
			v[i] = fmt.Sprint(spec.Options[at].Value)
		}
		if spec.MaxItems > 0 && len(v) > spec.MaxItems {
			errs.add(spec.Name, "max_items", spec.MaxItems)
		}
	case keyValueList:
		limit := 50
		if spec.MaxItems > 0 {
			limit = spec.MaxItems
		}
		if len(v) > limit {
			errs.add(spec.Name, "max_items", limit)
		}
	case float64:
		if v != math.Trunc(v) && lg.IsInteger(res.modelType(), spec.Name) {
			errs.add(spec.Name, "integer", nil)
		}
		if rules.Min != nil && v < *rules.Min {
			errs.add(spec.Name, "min", *rules.Min)
		}
		if rules.Max != nil && v > *rules.Max {
			errs.add(spec.Name, "max", *rules.Max)
		}
	}

	if spec.Type == "file" {
		paths := []string{}
		if list, ok := value.(fileList); ok {
			paths = list
			if spec.MaxFiles > 0 && len(list) > spec.MaxFiles {
				errs.add(spec.Name, "max_items", spec.MaxFiles)
			}
		} else if s, ok := value.(string); ok {
			paths = []string{s}
		}
		for _, s := range paths {
			if !safePath(s) {
				errs.add(spec.Name, "file_path", nil)
				break
			}
		}
	}

	if (spec.Type == "select" || spec.Type == "radio") && len(spec.Options) > 0 {
		if !slices.ContainsFunc(spec.Options, func(o field.Option) bool { return fmt.Sprint(o.Value) == fmt.Sprint(value) }) {
			errs.add(spec.Name, "in", nil)
		}
	}

	if spec.Type == "belongs_to" {
		related, ok := p.bySlug[spec.Resource]
		if !ok {
			return false, fmt.Errorf("admin: field %s belongs to unknown resource %q", spec.Name, spec.Resource)
		}
		found, err := related.exists(ctx, related, value.(string))
		if err != nil {
			return false, err
		}
		if !found {
			errs.add(spec.Name, "exists", nil)
		}
	}

	if rules.Unique != "" && len(errs[spec.Name]) == before {
		taken, err := uniqueTaken(ctx, res, rules.Unique, value, currentKey)
		if err != nil {
			return false, err
		}
		if taken {
			errs.add(spec.Name, "unique", nil)
		}
	}

	return len(errs[spec.Name]) == before, nil
}

func uniqueTaken(ctx context.Context, res Resource, target string, value any, currentKey string) (bool, error) {
	table, column, ok := strings.Cut(target, ".")
	if !ok {
		return false, fmt.Errorf("admin: Unique rule %q must be table.column", target)
	}
	q := db.Table(table).WhereEq(column, value)
	if currentKey != "" {
		key, err := lg.ParseKey(res.modelType(), currentKey)
		if err != nil {
			return false, err
		}
		q = q.WhereNe("id", key)
	}
	n, err := q.Count(ctx)
	return n > 0, err
}

// joinTags trims, drops empty and repeated tags and joins the rest, so
// " a,b ,,a" is stored as "a, b". No tags is nil, an empty column.
func joinTags(tags []string) any {
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return strings.Join(out, ", ")
}

func isBlank(v any) bool {
	s, ok := v.(string)
	return v == nil || (ok && s == "")
}

// checkForms finds VisibleWhen rules naming a field the form lacks, at
// startup rather than as a field that silently never shows.
// keptColumns are the columns a form may show but never write.
var keptColumns = []string{"id", "created_at", "updated_at", "deleted_at"}

func (p *Panel) checkForms() error {
	if err := p.checkProfile(); err != nil {
		return err
	}
	for _, res := range p.cfg.Resources {
		fields := formOf(res)
		if err := checkLayout(fields); err != nil {
			return fmt.Errorf("admin: form of %q: %w", res.Meta().Slug, err)
		}
		for _, f := range fields {
			if f.Spec().Type == repeaterType {
				if err := checkRepeater(res.Meta().Slug, f); err != nil {
					return err
				}
			}
		}
		if err := checkEditable(res, fields); err != nil {
			return err
		}
		if err := p.checkTranslatable(res, fields); err != nil {
			return err
		}
		for _, f := range fields {
			// The panel keeps these itself: a form that writes them could
			// move a record to another id or trash it past Can(OpDelete).
			if s := f.Spec(); f.IsInput() && !s.ReadOnly && slices.Contains(keptColumns, s.Name) {
				return fmt.Errorf("admin: field %s of %q writes a column the panel keeps itself (%s); show it ReadOnly, or leave it out", s.Name, res.Meta().Slug, strings.Join(keptColumns, ", "))
			}
		}
		for _, f := range fields {
			// Minor units in a float or text column would be read back as
			// a hundred times the amount by everything else in the app.
			if s := f.Spec(); s.Type == "money" && lg.HasColumn(res.modelType(), s.Name) && !lg.IsInteger(res.modelType(), s.Name) {
				return fmt.Errorf("admin: Money field %s of %q needs an integer model field (minor units, e.g. int64 cents)", s.Name, res.Meta().Slug)
			}
		}
		for _, f := range fields {
			s := f.Spec()
			if s.When == nil {
				continue
			}
			if !slices.ContainsFunc(fields, func(g field.Field) bool { return g.IsInput() && g.Spec().Name == s.When.Field }) {
				return fmt.Errorf("admin: field %s of %q is VisibleWhen(%q), which is not a field of its form", s.Name, res.Meta().Slug, s.When.Field)
			}
		}
	}
	return nil
}

// checkProfile holds the profile page's fields to the rules of a resource
// form: each user writes their own row with them, so a kept column there
// would let them move or trash it, and an upload field could never be
// uploaded to.
func (p *Panel) checkProfile() error {
	if p.cfg.Profile == nil {
		return nil
	}
	for _, f := range p.cfg.Profile.fields {
		s := f.Spec()
		if !f.IsInput() || s.ReadOnly {
			continue
		}
		if slices.Contains(keptColumns, s.Name) {
			return fmt.Errorf("admin: Profile field %s writes a column the panel keeps itself (%s); each user writes their own row with it", s.Name, strings.Join(keptColumns, ", "))
		}
		if s.Type == "file" || s.Type == mediaType {
			return fmt.Errorf("admin: Profile field %s is a %s field; uploads go in a resource's form", s.Name, s.Type)
		}
	}
	return nil
}

// keyValueList is a KeyValue field's checked pairs, in order.
type keyValueList []keyValuePair

type keyValuePair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// keyValues reads a KeyValue value: a list of {key, value} objects, or the
// same list as JSON text. Pairs with neither key nor value are dropped; a
// value without a key, or a repeated key, is the rule "key_value". No pairs
// is nil, an empty column.
func keyValues(raw any) (any, string) {
	if s, ok := raw.(string); ok {
		if strings.TrimSpace(s) == "" {
			return nil, ""
		}
		if err := json.Unmarshal([]byte(s), &raw); err != nil {
			return nil, "key_value"
		}
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, "key_value"
	}
	var out keyValueList
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, "key_value"
		}
		key, kok := plainText(m["key"])
		value, vok := plainText(m["value"])
		if !kok || !vok {
			return nil, "key_value"
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case key == "" && value == "":
			continue
		case key == "" || slices.ContainsFunc(out, func(p keyValuePair) bool { return p.Key == key }):
			return nil, "key_value"
		}
		out = append(out, keyValuePair{key, value})
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, ""
}

func plainText(v any) (string, bool) {
	switch s := v.(type) {
	case nil:
		return "", true
	case string:
		return s, true
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64), true
	}
	return "", false
}

// fileList is a Multiple File field's paths, in order.
type fileList []string

// fileListOf reads a Multiple File value: a list of stored paths, or the
// same list as JSON text. Empty and repeated paths are dropped; no paths is
// nil, an empty column.
func fileListOf(raw any) (any, string) {
	if s, ok := raw.(string); ok {
		if strings.TrimSpace(s) == "" {
			return nil, ""
		}
		if err := json.Unmarshal([]byte(s), &raw); err != nil {
			return nil, "file_path"
		}
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, "file_path"
	}
	var out fileList
	for _, item := range list {
		p, ok := item.(string)
		if !ok {
			return nil, "file_path"
		}
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, ""
}

// storedFiles reads a file column's value: one path, or a Multiple field's
// JSON array of paths.
func storedFiles(v any) []string {
	s, ok := deref(v).(string)
	if !ok || s == "" {
		return nil
	}
	if strings.HasPrefix(s, "[") {
		var list []string
		if json.Unmarshal([]byte(s), &list) == nil {
			return list
		}
	}
	return []string{s}
}

// checkLayout rejects a form layout the UI could not draw: Tabs mixed with
// Steps, fields before the first Tab or Step, an empty Tab or Step, or a
// grid outside 1–4 columns.
func checkLayout(fields []field.Field) error {
	var group string // "tab" or "step", once the form has one
	seenInput, empty := false, ""
	for _, f := range fields {
		s := f.Spec()
		switch s.Type {
		case "tab", "step":
			if group != "" && group != s.Type {
				return errors.New("a form uses Tabs or Steps, not both")
			}
			if group == "" && seenInput {
				return fmt.Errorf("fields come before the first %s %q; start the form with it", s.Type, s.Label)
			}
			if empty != "" {
				return fmt.Errorf("%s %q has no fields", group, empty)
			}
			group, empty = s.Type, s.Label
		default:
			if f.IsInput() {
				seenInput, empty = true, ""
			}
		}
		if s.Columns < 0 || s.Columns > 4 || s.Span < 0 || s.Span > 4 {
			return fmt.Errorf("%s %q: Columns and Span go from 1 to 4", s.Type, cmp.Or(s.Name, s.Label))
		}
	}
	if empty != "" {
		return fmt.Errorf("%s %q has no fields", group, empty)
	}
	return nil
}

// editableTypes are the form fields a table cell can edit in place.
var editableTypes = []string{"text", "email", "number", "money", "select"}

// checkEditable finds an Editable column the table could not save: no form
// field of its name, one of another kind, or one the form would not write
// on its own (read-only, or shown only while another field holds a value).
func checkEditable(res Resource, fields []field.Field) error {
	for _, c := range res.Table() {
		s := c.Spec()
		if !s.Editable {
			continue
		}
		at := slices.IndexFunc(fields, func(f field.Field) bool { return f.IsInput() && f.Spec().Name == s.Name })
		switch {
		case at < 0:
			return fmt.Errorf("admin: column %s of %q is Editable, but the form has no field %s to save it through", s.Name, res.Meta().Slug, s.Name)
		case !slices.Contains(editableTypes, fields[at].Spec().Type):
			return fmt.Errorf("admin: column %s of %q is Editable, but its field is a %s; a table cell edits text, email, number, money and select fields", s.Name, res.Meta().Slug, fields[at].Spec().Type)
		case fields[at].Spec().ReadOnly, fields[at].Spec().When != nil, fields[at].Spec().Only == "create":
			return fmt.Errorf("admin: column %s of %q is Editable, but its field is read-only, conditional or create-only", s.Name, res.Meta().Slug)
		}
	}
	return nil
}
