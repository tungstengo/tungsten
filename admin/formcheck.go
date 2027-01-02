package admin

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// The checks every form passes when the panel starts, so that a mistake in
// one stops the app with a message rather than showing up as a field that
// silently does nothing.

// keptColumns are the columns a form may show but never write.
var keptColumns = []string{"id", "created_at", "updated_at", "deleted_at"}

func (p *Panel) checkForms() error {
	if err := p.checkPrivateFiles(); err != nil {
		return err
	}
	if err := p.checkProfile(); err != nil {
		return err
	}
	checks := []func(Resource, []field.Field) error{
		checkEditable, checkKeptColumns, checkNoCurrentPassword, checkMoney,
	}
	for _, form := range p.forms() {
		for _, check := range []func(string, []field.Field) error{checkConditions, checkSlugs, checkKeyValues, checkRepeaters, p.checkTranslatable, p.checkDisplay} {
			if err := check(form.of, form.fields); err != nil {
				return err
			}
		}
		if err := checkOneForm(form); err != nil {
			return err
		}
	}
	for _, res := range p.cfg.Resources {
		fields := formOf(res)
		if err := checkLayout(fields); err != nil {
			return fmt.Errorf("admin: form of %q: %w", res.Meta().Slug, err)
		}
		for _, check := range checks {
			if err := check(res, fields); err != nil {
				return err
			}
		}
	}
	return nil
}

// namedForm is a form of the panel, and what its messages call it.
type namedForm struct {
	of     string // `"companies"`, `action "ship" of "orders"`, "the settings"
	fields []field.Field
	// only is the one of a record's two forms that it stands for, "create"
	// or "edit"; a resource's is both, and has none.
	only string
}

// forms are all the forms of the panel: the resources', their actions', the
// pages', the settings' and the profile's.
func (p *Panel) forms() []namedForm {
	var out []namedForm
	for _, res := range p.cfg.Resources {
		slug := res.Meta().Slug
		out = append(out, namedForm{strconv.Quote(slug), formOf(res), ""})
		for _, a := range actionsOf(res) {
			if x := readAction(a); len(x.Fields) > 0 {
				out = append(out, namedForm{fmt.Sprintf("action %q of %q", x.Def.Name, slug), x.Fields, "create"})
			}
		}
	}
	for _, pg := range p.cfg.Pages {
		for _, b := range readPage(pg).Blocks {
			if x := readBlock(b); len(x.Fields) > 0 {
				out = append(out, namedForm{fmt.Sprintf("form %q of page %q", x.Def.Name, readPage(pg).Def.Slug), x.Fields, "create"})
			}
		}
	}
	if len(p.cfg.Settings) > 0 {
		out = append(out, namedForm{"the settings", p.cfg.Settings, "create"})
	}
	if p.cfg.Profile != nil {
		out = append(out, namedForm{"the profile", p.cfg.Profile.fields, "edit"})
	}
	return out
}

// checkOneForm refuses a field that the form would show and never write: one
// of the edit form in a form that starts anew each time, as an action's does,
// or one of the create form in the profile, which edits what is there.
func checkOneForm(form namedForm) error {
	for _, f := range form.fields {
		if s := fieldDef(f); form.only != "" && s.Only != "" && s.Only != form.only {
			return fmt.Errorf("admin: field %s of %s is %s, and what is typed there would not be saved; take it off", s.Name, form.of, onlyMethod[s.Only])
		}
		// Each item of a Repeater is made anew, whichever form it is in.
		for _, sub := range readField(f).Children {
			if s := fieldDef(sub); s.Only == "edit" {
				return fmt.Errorf("admin: sub-field %s of Repeater %s of %s is %s, and what is typed there would not be saved; take it off", s.Name, fieldDef(f).Name, form.of, onlyMethod[s.Only])
			}
		}
	}
	return nil
}

var onlyMethod = map[string]string{"create": "OnlyOnCreate", "edit": "OnlyOnEdit"}

func checkRepeaters(of string, fields []field.Field) error {
	for _, f := range fields {
		if fieldDef(f).Type == repeaterType {
			if err := checkRepeater(of, f); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkKeptColumns refuses a form that writes what the panel keeps itself:
// it could move a record to another id, or trash it past Can(OpDelete).
func checkKeptColumns(res Resource, fields []field.Field) error {
	for _, f := range fields {
		if s := fieldDef(f); fieldDef(f).IsInput() && !s.ReadOnly && slices.Contains(keptColumns, s.Name) {
			return fmt.Errorf("admin: field %s of %q writes a column the panel keeps itself (%s); show it ReadOnly, or leave it out", s.Name, res.Meta().Slug, strings.Join(keptColumns, ", "))
		}
	}
	return nil
}

// checkNoCurrentPassword refuses a CurrentPassword in a record's form, where
// an inline edit in the list, which sends one field, would never ask it.
func checkNoCurrentPassword(res Resource, fields []field.Field) error {
	for _, f := range fields {
		if s := fieldDef(f); s.CurrentPassword {
			return fmt.Errorf("admin: field %s of %q is a CurrentPassword, which goes in an action's or a page's Form; a new password for a record is a Password field", s.Name, res.Meta().Slug)
		}
	}
	return nil
}

// checkKeyValues refuses Min or Max on a KeyValue, which bound a number or a
// text's length: there they would bound nothing, and the form would take
// any number of pairs the developer meant to cap.
func checkKeyValues(form string, fields []field.Field) error {
	for _, f := range fields {
		if s := fieldDef(f); s.Type == "key_value" && (s.Rules.Min != nil || s.Rules.Max != nil) {
			return fmt.Errorf("admin: KeyValue field %s of %s has Min or Max, which bound nothing there; cap the pairs with MaxItems(n)", s.Name, form)
		}
	}
	return nil
}

// checkMoney refuses minor units in a float or text column: everything else
// in the app would read them as a hundred times the amount.
func checkMoney(res Resource, fields []field.Field) error {
	for _, f := range fields {
		if s := fieldDef(f); s.Type == "money" && lg.HasColumn(res.modelType(), s.Name) && !lg.IsInteger(res.modelType(), s.Name) {
			return fmt.Errorf("admin: Money field %s of %q needs an integer model field (minor units, e.g. int64 cents); a decimal one takes field.Number", s.Name, res.Meta().Slug)
		}
	}
	// A column would show the 12.50 of a decimal field as 0.13.
	for _, c := range append(specs(res.Table()), detailOf(res)...) {
		if c.Type == "money" && lg.HasColumn(res.modelType(), c.Name) && !lg.IsInteger(res.modelType(), c.Name) {
			return fmt.Errorf("admin: Money column %s of %q needs an integer model field (minor units, e.g. int64 cents); show a decimal one with column.Number", c.Name, res.Meta().Slug)
		}
	}
	return nil
}

// checkConditions finds a VisibleWhen that names a field the form lacks, and
// fields that wait for each other: none of them would ever be shown.
func checkConditions(form string, fields []field.Field) error {
	for _, f := range fields {
		if s := fieldDef(f); s.When != nil && !hasInput(fields, s.When.Field) {
			return fmt.Errorf("admin: field %s of %s is VisibleWhen(%q), which is not a field of its form", s.Name, form, s.When.Field)
		}
	}
	for _, f := range fields {
		s := fieldDef(f)
		if s.Translatable || isSharedTags(s) || slices.Contains([]string{manyType, mediaType, "key_value", "repeater"}, s.Type) {
			if i := slices.IndexFunc(fields, func(w field.Field) bool { return fieldDef(w).When != nil && fieldDef(w).When.Field == s.Name }); i >= 0 {
				return fmt.Errorf("admin: field %s of %s is VisibleWhen(%q), a field without a value of its own to compare", fieldDef(fields[i]).Name, form, s.Name)
			}
		}
	}
	waits := map[string]string{}
	for _, f := range fields {
		if s := fieldDef(f); s.When != nil {
			waits[s.Name] = s.When.Field
		}
	}
	for name := range waits {
		at := name
		for range waits {
			if at = waits[at]; at == name {
				return fmt.Errorf("admin: field %s of %s is VisibleWhen a field that waits for it in turn, so neither is ever shown", name, form)
			}
		}
	}
	return nil
}

// checkSlugs finds a Slug whose source the form lacks: the form fills it
// from there as the user types.
func checkSlugs(form string, fields []field.Field) error {
	for _, f := range fields {
		if s := fieldDef(f); s.Type == "slug" && s.From != "" && !hasInput(fields, s.From) {
			return fmt.Errorf("admin: Slug field %s of %s is made from %q, which is not a field of its form", s.Name, form, s.From)
		}
	}
	return nil
}

// checkDisplay finds a picker whose Display is not a column of the resource
// it picks from, which would fail the form for everyone.
func (p *Panel) checkDisplay(form string, fields []field.Field) error {
	for _, f := range fields {
		if s := fieldDef(f); s.Display != "" {
			if err := p.displays(s.Name, form, s.Resource, s.Display); err != nil {
				return err
			}
		}
	}
	return nil
}

func hasInput(fields []field.Field, name string) bool {
	return slices.ContainsFunc(fields, func(f field.Field) bool { return fieldDef(f).IsInput() && fieldDef(f).Name == name })
}

// checkProfile holds the profile page's fields to the rules of a resource
// form: each user writes their own row with them, so a kept column there
// would let them move or trash it, an upload field could never be uploaded
// to, and a field without a column of its own would fail their save.
func (p *Panel) checkProfile() error {
	if p.cfg.Profile == nil {
		return nil
	}
	for _, f := range p.cfg.Profile.fields {
		s := fieldDef(f)
		if !fieldDef(f).IsInput() || s.ReadOnly {
			continue
		}
		if slices.Contains(keptColumns, s.Name) {
			return fmt.Errorf("admin: Profile field %s writes a column the panel keeps itself (%s); each user writes their own row with it", s.Name, strings.Join(keptColumns, ", "))
		}
		if s.Type == "file" || s.Type == mediaType {
			return fmt.Errorf("admin: Profile field %s is a %s field; uploads go in a resource's form", s.Name, s.Type)
		}
		if s.Type == manyType || isSharedTags(s) {
			return fmt.Errorf("admin: Profile field %s keeps its values outside the user's row; links to records and shared tags go in a resource's form", s.Name)
		}
		if model := p.cfg.Profile.res.modelType(); !s.CurrentPassword && !lg.HasColumn(model, s.Name) {
			return fmt.Errorf("admin: Profile field %q is not a column of %s; fix the name, or add the field to the model", s.Name, model.Name())
		}
	}
	return nil
}

// checkLayout rejects a form layout the UI could not draw: Tabs mixed with
// Steps, fields before the first Tab or Step, an empty Tab or Step, or a
// grid outside 1–4 columns.
func checkLayout(fields []field.Field) error {
	var group string // "tab" or "step", once the form has one
	seenInput, empty := false, ""
	for _, f := range fields {
		s := fieldDef(f)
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
			if fieldDef(f).IsInput() {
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
		s := columnDef(c)
		if !s.Editable {
			continue
		}
		at := slices.IndexFunc(fields, func(f field.Field) bool { return fieldDef(f).IsInput() && fieldDef(f).Name == s.Name })
		switch {
		case at < 0:
			return fmt.Errorf("admin: column %s of %q is Editable, but the form has no field %s to save it through", s.Name, res.Meta().Slug, s.Name)
		case !slices.Contains(editableTypes, fieldDef(fields[at]).Type):
			return fmt.Errorf("admin: column %s of %q is Editable, but its field is a %s; a table cell edits text, email, number, money and select fields", s.Name, res.Meta().Slug, fieldDef(fields[at]).Type)
		case fieldDef(fields[at]).ReadOnly, fieldDef(fields[at]).When != nil, fieldDef(fields[at]).Only == "create":
			return fmt.Errorf("admin: column %s of %q is Editable, but its field is read-only, conditional or create-only", s.Name, res.Meta().Slug)
		}
	}
	return nil
}
