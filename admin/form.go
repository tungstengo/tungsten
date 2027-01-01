package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/hash"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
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
	return p.takeForm(&formTaker{p: p, r: ctx, res: res, key: currentKey, errs: fieldErrors{}}, fields, body)
}

// recordInput is formInput for a record's own form, whose fields are the
// model's columns. An action's form and a Repeater's items may give a value
// of their own a column's name, and get it as their field's type says.
func (p *Panel) recordInput(ctx *web.Request, res Resource, fields []field.Field, body map[string]any, currentKey string) (map[string]any, fieldErrors, error) {
	return p.takeForm(&formTaker{p: p, r: ctx, res: res, key: currentKey, errs: fieldErrors{}, record: true}, fields, body)
}

func (p *Panel) takeForm(in *formTaker, fields []field.Field, body map[string]any) (map[string]any, fieldErrors, error) {
	values := map[string]any{}
	visible, err := in.visibility(fields, body)
	if err != nil {
		return nil, nil, err
	}

	for _, f := range fields {
		spec := fieldDef(f)
		if !fieldDef(f).IsInput() || !visible(spec) {
			continue
		}
		raw, sent := body[spec.Name]
		if spec.CurrentPassword {
			if err := in.checkCurrentPassword(spec, raw); err != nil {
				return nil, nil, err
			}
			continue
		}
		switch {
		case in.creating() && spec.Default != nil && (spec.ReadOnly || !sent):
			if spec.ReadOnly {
				values[spec.Name] = spec.Default
				continue
			}
			// A create that leaves a field out gets its default.
			raw = spec.Default
		case spec.ReadOnly:
			continue
		case in.creating():
		case !sent, spec.Type == "password" && isBlank(raw):
			// On edit, a field the request leaves out keeps its value, and
			// so does a password left empty.
			continue
		}

		value, ok, err := in.take(f, raw)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			values[spec.Name] = value
		}
	}
	return values, in.errs, nil
}

// formTaker takes one form's fields in, collecting what is wrong with them.
type formTaker struct {
	p    *Panel
	r    *web.Request
	res  Resource
	key  string // the record being edited, or "" when creating
	errs fieldErrors
	// changed names the fields this save writes of those it sends, when the
	// request says (takeChanged).
	changed map[string]bool
	// saved reads values as they are stored, where the form edits something
	// that is not a record: the settings.
	saved func(names []string) (map[string]any, error)
	// record is set when the fields are the model's columns (recordInput).
	record bool
}

// stored is saved, or for a record being edited how its columns are read;
// nil where there is nothing to read yet.
func (in *formTaker) stored() func(names []string) (map[string]any, error) {
	if in.saved == nil && in.key != "" {
		return func(names []string) (map[string]any, error) { return in.res.find(in.r, in.res, in.key, names) }
	}
	return in.saved
}

// checkCurrentPassword holds a CurrentPassword field to the signed-in
// user's password. It gives no value: nobody after it needs one.
func (in *formTaker) checkCurrentPassword(spec def.Field, raw any) error {
	given, _ := raw.(string)
	rule, wait, err := checkPassword(in.r, given)
	if err == nil && rule != "" {
		in.errs.add(spec.Name, rule, waitValue(rule, wait))
	}
	return err
}

func (in *formTaker) creating() bool { return in.key == "" }

// writes reports whether this save writes the field if it is sent.
func (in *formTaker) writes(name string) bool { return in.changed == nil || in.changed[name] }

// refuse notes a broken rule; it returns take's results for a field that
// has no value to write.
func (in *formTaker) refuse(spec def.Field, rule string, param any) (any, bool, error) {
	in.errs.add(spec.Name, rule, param)
	return nil, false, nil
}

// take checks a field's raw value and returns the one to write. ok is false
// when there is none: the field is refused, which errs then says, or keeps
// what it has.
//
// A record may hold what nobody could choose for it now: a record that is in
// the trash or hidden from this user, an option that is no longer offered. A
// save that does not change that field leaves it as it is.
func (in *formTaker) take(f field.Field, raw any) (value any, ok bool, err error) {
	if in.writes(fieldDef(f).Name) {
		return in.check(f, raw)
	}
	errs := in.errs
	in.errs = fieldErrors{}
	defer func() { in.errs = errs }()
	value, ok, err = in.check(f, raw)
	for name, broken := range in.errs {
		for _, e := range broken {
			if e.Rule == "exists" || e.Rule == "in" {
				ok = false
				continue
			}
			errs[name] = append(errs[name], e)
		}
	}
	return value, ok, err
}

// check holds a field's raw value to its type and its rules, for take.
func (in *formTaker) check(f field.Field, raw any) (value any, ok bool, err error) {
	spec := fieldDef(f)
	switch {
	case spec.Type == manyType:
		return in.takeMany(spec, raw)
	case spec.Translatable:
		before := len(in.errs[spec.Name])
		value, err = in.p.translatableInput(in.r, in.res, f, raw, in.key, in.stored(), in.errs)
		return value, err == nil && len(in.errs[spec.Name]) == before, err
	case spec.Type == mediaType:
		return in.takeMedia(spec, raw)
	case spec.Type == repeaterType:
		// Its errors go under each item's own name.
		value, err = in.p.repeaterInput(in.r, in.res, f, raw, in.errs)
		return value, err == nil, err
	}
	return in.takeValue(f, raw)
}

// takeMany takes the ids of the records a BelongsToMany field links.
func (in *formTaker) takeMany(spec def.Field, raw any) (any, bool, error) {
	ids, ok := manyIDs(raw)
	if !ok {
		return in.refuse(spec, "exists", nil)
	}
	if len(ids) == 0 && spec.Rules.Required {
		return in.refuse(spec, "required", nil)
	}
	before := len(in.errs[spec.Name])
	if checkCount(spec, len(ids), in.errs); len(in.errs[spec.Name]) > before {
		return nil, false, nil
	}
	found, err := in.p.checkMany(in.r, spec, ids)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return in.refuse(spec, "exists", nil)
	}
	return ids, true, nil
}

func (in *formTaker) takeMedia(spec def.Field, raw any) (any, bool, error) {
	list, ok := mediaInputOf(raw)
	if !ok {
		return in.refuse(spec, "file_path", nil)
	}
	before := len(in.errs[spec.Name])
	if err := in.p.checkMediaInput(in.r, in.res, spec, list, in.key, in.errs); err != nil {
		return nil, false, err
	}
	return list, len(in.errs[spec.Name]) == before, nil
}

// takeValue takes a field kept in a column of its own: it is read for its
// type, held to its rules and written as the column stores it.
func (in *formTaker) takeValue(f field.Field, raw any) (any, bool, error) {
	spec := fieldDef(f)
	value, rule := normalize(spec, raw)
	exact := in.record && lg.IsDecimal(in.res.modelType(), spec.Name)
	if exact && spec.Type == "number" && raw != nil {
		value, rule = decimalOf(raw)
	}
	switch {
	case rule == "max_length" && spec.Type == "tags":
		return in.refuse(spec, rule, maxTagLength)
	case rule == "max_items":
		return in.refuse(spec, rule, mostItems(spec))
	case rule != "":
		return in.refuse(spec, rule, nil)
	case value == nil && spec.Rules.Required:
		return in.refuse(spec, "required", nil)
	case value == nil && spec.MinItems > 0:
		return in.refuse(spec, "min_items", spec.MinItems)
	case value == nil:
		return nil, true, nil
	}

	// A number the record holds already may be longer than a browser keeps:
	// not changed, it is not written, and stays as it is.
	if rule, bound := beyondExact(in.res, spec, value); in.record && rule != "" && in.writes(spec.Name) {
		return in.refuse(spec, rule, bound)
	}
	if ok, err := in.p.checkRules(in.r, in.res, f, value, in.key, in.record, in.errs); err != nil || !ok {
		return nil, false, err
	}
	if spec.Type == "file" {
		ok, err := in.p.filesAllowed(in.r, in.res, spec, value, in.key)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return in.refuse(spec, "file_path", nil)
		}
	}
	if text, ok := value.(string); ok && exact {
		// Another field over an exact number, such as a Select of rates.
		if value, rule = decimalOf(text); rule != "" {
			return in.refuse(spec, rule, nil)
		}
	}
	if text, ok := value.(string); ok && in.record && lg.IsBool(in.res.modelType(), spec.Name) {
		// A Radio or a Select of true and false.
		on, err := strconv.ParseBool(text)
		if err != nil {
			return in.refuse(spec, "in", nil)
		}
		value = on
	}
	stored, err := storedValue(in.r, spec, value)
	if err != nil {
		return stored, false, err
	}
	if limit, ok := lg.TypeBounds(in.res.modelType(), spec.Name); in.record && ok {
		if rule, bound := beyond(limit, spec, stored); rule != "" && in.writes(spec.Name) {
			return in.refuse(spec, rule, bound)
		}
	}
	return stored, true, nil
}

// storedValue is a checked value as its column keeps it: a password hashed,
// a list as JSON, an amount as a whole number.
func storedValue(ctx context.Context, spec def.Field, value any) (any, error) {
	if spec.Type == "password" {
		return hash.Make(ctx, value.(string))
	}
	switch v := value.(type) {
	case minorUnits:
		return int64(v), nil
	case fileList, checkedList, keyValueList:
		text, err := json.Marshal(v)
		return string(text), err
	}
	return value, nil
}

// visibility returns whether a field takes part in this write: it is not on
// the other form (OnlyOnCreate / OnlyOnEdit), and its VisibleWhen condition
// holds for the request's value of the controlling field, or, on an edit
// that does not change it, the stored one. A field whose controlling field is
// hidden by a condition of its own is hidden with it, whatever the request
// says that field holds.
func (in *formTaker) visibility(fields []field.Field, body map[string]any) (func(def.Field) bool, error) {
	currentKey, saved := in.key, in.stored()
	byName := map[string]def.Field{}
	for _, f := range fields {
		byName[fieldDef(f).Name] = fieldDef(f)
	}
	// The request's value of a controlling field counts only if this write
	// takes it: a read-only, other-form or (by VisibleTo) hidden field, or one
	// sent as not changed, would otherwise switch on a field the stored record
	// does not allow.
	takes := func(name string) bool {
		s, ok := byName[name]
		otherForm := (s.Only == "create" && currentKey != "") || (s.Only == "edit" && currentKey == "")
		return ok && !s.ReadOnly && !otherForm
	}
	from := func(name string) bool {
		_, sent := body[name]
		return sent && takes(name) && in.writes(name)
	}

	var stored []string
	for _, f := range fields {
		if w := fieldDef(f).When; w != nil && !from(w.Field) && saved != nil && !slices.Contains(stored, w.Field) {
			stored = append(stored, w.Field)
		}
	}
	var kept map[string]any
	if len(stored) > 0 {
		var err error
		if kept, err = saved(stored); err != nil {
			return nil, err
		}
	}

	var holds func(s def.Field) bool
	holds = func(s def.Field) bool {
		if s.When == nil {
			return true
		}
		if by, ok := byName[s.When.Field]; ok && !holds(by) {
			return false
		}
		var v any
		switch {
		case from(s.When.Field):
			v, _ = normalize(byName[s.When.Field], body[s.When.Field])
		case saved != nil:
			v = kept[s.When.Field]
		default:
			v, _ = normalize(byName[s.When.Field], byName[s.When.Field].Default)
		}
		held := conditionTexts(byName[s.When.Field], v)
		return slices.ContainsFunc(s.When.Values, func(want any) bool { return slices.Contains(held, def.Text(want)) })
	}
	return func(s def.Field) bool {
		otherForm := (s.Only == "create" && currentKey != "") || (s.Only == "edit" && currentKey == "")
		return !otherForm && holds(s)
	}, nil
}

// conditionTexts is a controlling field's value as its VisibleWhen conditions
// compare it, as the browser does (ui/src/conditions.ts): nothing is "", a
// switch that was never set is off, and of a list each value counts.
func conditionTexts(spec def.Field, v any) []string {
	if p := reflect.ValueOf(v); p.Kind() == reflect.Pointer {
		if v = nil; !p.IsNil() {
			v = p.Elem().Interface()
		}
	}
	var list []string
	switch spec.Type {
	case "toggle":
		if v == nil {
			v = false
		}
	case "checkbox_list":
		if ticked, ok := v.(checkedList); ok {
			list = ticked
		} else {
			_ = json.Unmarshal([]byte(def.Text(v)), &list) // what the field stored
		}
	case "tags":
		list = distinct(strings.Split(def.Text(v), ","))
	case "date":
		if day, ok := v.(time.Time); ok {
			v = day.Format(time.DateOnly)
		}
	}
	if len(list) == 0 {
		if spec.Type == "checkbox_list" {
			v = nil
		}
		return []string{def.Text(v)}
	}
	return list
}

// joinTags trims, drops empty and repeated tags and joins the rest, so
// " a,b ,,a" is stored as "a, b". No tags is nil, an empty column.
func joinTags(tags []string) any {
	out := distinct(tags)
	if len(out) == 0 {
		return nil
	}
	return strings.Join(out, ", ")
}

// maxListItems is how many different values one Tags or CheckboxList field
// takes without MaxItems; no KeyValue is read past as many pairs.
const maxListItems = 500

// mostItems is how many values a list field takes: its MaxItems, or what
// its kind takes without one.
func mostItems(spec def.Field) int {
	if spec.Type == "key_value" {
		return cmp.Or(spec.MaxItems, maxPairs)
	}
	return cmp.Or(spec.MaxItems, maxListItems)
}

// distinct trims the values and drops empty and repeated ones.
func distinct(values []string) []string {
	var out []string
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func isBlank(v any) bool {
	s, ok := v.(string)
	return v == nil || (ok && s == "")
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
	if len(list) > maxListItems {
		return nil, "max_items"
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
	paths := make([]string, 0, len(list))
	for _, item := range list {
		p, ok := item.(string)
		if !ok {
			return nil, "file_path"
		}
		paths = append(paths, p)
	}
	out := fileList(distinct(paths))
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
