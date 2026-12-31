package admin

import (
	"context"
	"fmt"
	"math"
	"net/mail"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/numeric"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// maxPairs is how many pairs a KeyValue field takes without a MaxItems.
const maxPairs = 50

// checkRules adds an error for each broken rule and reports whether value
// passed them all. The rules that ask the database come last, Unique only
// for a value nothing else is wrong with. record is formTaker's: only a
// record's own number has to fit its column.
func (p *Panel) checkRules(ctx *web.Request, res Resource, f field.Field, value any, currentKey string, record bool, errs fieldErrors) (bool, error) {
	spec := fieldDef(f)
	before := len(errs[spec.Name])

	checkValue(res, f, value, record, errs)
	switch spec.Type {
	case "file":
		checkPaths(spec, value, errs)
	case "select", "radio":
		checkChoice(spec, value, errs)
	case "belongs_to":
		if err := p.checkBelongsTo(ctx, spec, value, errs); err != nil {
			return false, err
		}
	}

	if unique := spec.Rules.Unique; unique != "" && len(errs[spec.Name]) == before {
		taken, err := uniqueTaken(ctx, res, unique, lg.AsKept(res.modelType(), spec.Name, value), currentKey)
		if err != nil {
			return false, err
		}
		if taken {
			errs.add(spec.Name, "unique", nil)
		}
	}
	return len(errs[spec.Name]) == before, nil
}

// maxExact is the largest whole number a browser holds digit for digit. A
// longer one, such as another system's id, would be saved with other last
// digits than were typed; it belongs in a text column.
const maxExact int64 = 1<<53 - 1

// beyondExact is the rule a longer one breaks, and its bound.
func beyondExact(res Resource, spec def.Field, value any) (rule string, bound any) {
	v, ok := value.(float64)
	if !ok || !lg.IsInteger(res.modelType(), spec.Name) {
		return "", nil
	}
	switch {
	case v > float64(maxExact):
		return "max", maxExact
	case v < float64(-maxExact):
		return "min", -maxExact
	}
	return "", nil
}

// checkValue checks the rules a value is held to for what it is: a text's
// length and pattern, a number's bounds, a list's length.
func checkValue(res Resource, f field.Field, value any, record bool, errs fieldErrors) {
	spec := fieldDef(f)
	switch v := value.(type) {
	case string:
		checkText(f, v, errs)
		if spec.Type == "tags" {
			checkCount(spec, len(strings.Split(v, ",")), errs)
		}
	case float64:
		if record && lg.IsInteger(res.modelType(), spec.Name) && v != math.Trunc(v) {
			errs.add(spec.Name, "integer", nil)
		}
		checkBounds(spec, v, "min", "max", errs)
	case numeric.Decimal:
		checkBounds(spec, v.Float64(), "min", "max", errs)
	case minorUnits:
		checkBounds(spec, v.amount(spec.MinorDigits()), "min", "max", errs)
	case checkedList:
		checkTicked(spec, v, errs)
	case keyValueList:
		spec.MaxItems = mostItems(spec)
		checkCount(spec, len(v), errs)
	}
}

// checkCount holds a list field to its MinItems and MaxItems.
func checkCount(spec def.Field, n int, errs fieldErrors) {
	switch {
	case spec.MinItems > 0 && n < spec.MinItems:
		errs.add(spec.Name, "min_items", spec.MinItems)
	case spec.MaxItems > 0 && n > spec.MaxItems:
		errs.add(spec.Name, "max_items", spec.MaxItems)
	}
}

// checkBounds holds n to the field's Min and Max; low and high name the
// rules, which differ for a number and a text's length.
func checkBounds(spec def.Field, n float64, low, high string, errs fieldErrors) {
	if least := spec.Rules.Min; least != nil && n < *least {
		errs.add(spec.Name, low, *least)
	}
	if most := spec.Rules.Max; most != nil && n > *most {
		errs.add(spec.Name, high, *most)
	}
}

func checkText(f field.Field, s string, errs fieldErrors) {
	spec := fieldDef(f)
	checkBounds(spec, float64(utf8.RuneCountInString(s)), "min_length", "max_length", errs)
	if spec.Rules.Email {
		if addr, err := mail.ParseAddress(s); err != nil || addr.Address != s || !strings.Contains(s, ".") {
			errs.add(spec.Name, "email", nil)
		}
	}
	if re := readField(f).Pattern; re != nil && !re.MatchString(s) {
		errs.add(spec.Name, "regex", nil)
	}
}

// checkTicked holds a CheckboxList to its options. A CSV cell may name one
// by its label; list is changed to hold it by its value, as it is stored. A
// value comes first: one option may be called what another one's value is.
func checkTicked(spec def.Field, list checkedList, errs fieldErrors) {
	for i, item := range list {
		at := slices.IndexFunc(spec.Options, func(o field.Option) bool { return fmt.Sprint(o.Value) == item })
		if at < 0 {
			at = slices.IndexFunc(spec.Options, func(o field.Option) bool { return strings.EqualFold(o.Label, item) })
		}
		if at < 0 {
			errs.add(spec.Name, "in", nil)
			break
		}
		list[i] = fmt.Sprint(spec.Options[at].Value)
	}
	checkCount(spec, len(list), errs)
}

// checkPaths refuses too many files, and a path that leads out of the disk.
func checkPaths(spec def.Field, value any, errs fieldErrors) {
	var paths []string
	switch v := value.(type) {
	case fileList:
		paths = v
		if spec.MaxFiles > 0 && len(v) > spec.MaxFiles {
			errs.add(spec.Name, "max_items", spec.MaxFiles)
		}
	case string:
		paths = []string{v}
	}
	if slices.ContainsFunc(paths, func(s string) bool { return !safePath(s) }) {
		errs.add(spec.Name, "file_path", nil)
	}
}

func checkChoice(spec def.Field, value any, errs fieldErrors) {
	if len(spec.Options) == 0 {
		return
	}
	if !slices.ContainsFunc(spec.Options, func(o field.Option) bool { return fmt.Sprint(o.Value) == fmt.Sprint(value) }) {
		errs.add(spec.Name, "in", nil)
	}
}

// checkBelongsTo refuses a record that is not there for this user.
func (p *Panel) checkBelongsTo(ctx *web.Request, spec def.Field, value any, errs fieldErrors) error {
	related, ok := p.bySlug[spec.Resource]
	if !ok {
		return fmt.Errorf("admin: field %s belongs to unknown resource %q", spec.Name, spec.Resource)
	}
	found, err := related.exists(ctx, related, value.(string))
	if err != nil {
		return err
	}
	if !found {
		errs.add(spec.Name, "exists", nil)
	}
	return nil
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
