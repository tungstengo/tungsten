package admin

import (
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// unavailableKey is the key of a list row, or a record's detail, naming the
// actions whose When rules the record does not meet. The browser hides
// them; it never sees the columns the rules read.
const unavailableKey = "_unavailable"

// conditionColumns are the columns a resource's actions' When rules read.
func conditionColumns(res Resource) []string {
	var out []string
	for _, a := range actionsOf(res) {
		for _, c := range readAction(a).When {
			if !slices.Contains(out, c.Field) {
				out = append(out, c.Field)
			}
		}
	}
	return out
}

// markUnavailable names, in each row, the actions it does not meet, then
// drops the columns read only for that. shown are the columns the rows
// carry for the page.
func markUnavailable(r *web.Request, res Resource, rows []map[string]any, shown []string) {
	extra := conditionColumns(res)
	if len(extra) == 0 {
		return
	}
	// One hidden from the user is not named: that would tell what its rules
	// read in the record.
	actions := actionsFor(r, res)
	for _, row := range rows {
		var off []string
		for _, a := range actions {
			if len(readAction(a).When) > 0 && !readAction(a).Holds(row) {
				off = append(off, readAction(a).Def.Name)
			}
		}
		if len(off) > 0 {
			row[unavailableKey] = off
		}
		for _, c := range extra {
			if !slices.Contains(shown, c) {
				delete(row, c)
			}
		}
	}
}

// withConditions adds to names the columns the actions' When rules read.
func withConditions(res Resource, names []string) []string {
	out := slices.Clone(names)
	for _, c := range conditionColumns(res) {
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// checkActionWhen refuses an action on records its When rules do not hold
// for: the browser hides it there, and a request made by hand is refused
// the same.
func checkActionWhen(r *web.Request, res Resource, a action.Action, keys []string) error {
	cols := make([]string, 0, len(readAction(a).When))
	for _, c := range readAction(a).When {
		cols = append(cols, c.Field)
	}
	if len(cols) == 0 {
		return nil
	}
	var off []string
	for _, k := range keys {
		values, err := res.find(r, res, k, cols)
		if err != nil {
			return err
		}
		if !readAction(a).Holds(values) {
			off = append(off, k)
		}
	}
	if len(off) == 0 {
		return nil
	}
	// Name the records, so a mixed selection says which to leave out.
	var names []string
	for _, k := range off[:min(len(off), 3)] {
		if n := recordName(r, res, k); n != "" {
			names = append(names, n)
		}
	}
	label := readAction(a).Def.Label
	say(r, &label)
	switch {
	case len(keys) == 1 && len(names) == 1:
		return auth.Deny(tell(r, `":action" does not apply to ":record" now.`, "action", label, "record", names[0]))
	case len(keys) == 1:
		return auth.Deny(tell(r, `":action" does not apply to this record now.`, "action", label))
	case len(names) == 0:
		return auth.Deny(tell(r, `":action" does not apply to :count of the :total selected records now. Leave them out and run it again.`,
			"action", label, "count", len(off), "total", len(keys)))
	}
	list := `"` + strings.Join(names, `", "`) + `"`
	if len(off) > len(names) {
		list = tell(r, ":list and :count more", "list", list, "count", len(off)-len(names))
	}
	return auth.Deny(tell(r, `":action" does not apply to :count of the :total selected records now: :list. Leave them out and run it again.`,
		"action", label, "count", len(off), "total", len(keys), "list", list))
}

// checkConditionColumns finds, at startup, a When rule on a column the
// resource's model does not have, or on a header action, which runs on no
// record.
func checkConditionColumns(res Resource, a action.Action) error {
	if len(readAction(a).When) > 0 && readAction(a).Def.Header {
		return fmt.Errorf("admin: header action %q of %s has a When rule; it runs on no record", readAction(a).Def.Name, res.Meta().Slug)
	}
	for _, c := range readAction(a).When {
		if !lg.HasColumn(res.modelType(), c.Field) {
			return fmt.Errorf("admin: action %q of %s is shown When %q, which is not a column of its model", readAction(a).Def.Name, res.Meta().Slug, c.Field)
		}
	}
	return nil
}
