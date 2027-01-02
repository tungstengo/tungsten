package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Settings are app-wide values edited on the panel's Settings page, such as
// the site's name or a maintenance notice. Declare them as form fields in
// Config.Settings; the panel stores them in its admin_settings table (one
// row per field, its value as JSON) and the app reads them with Setting.
const settingsTable = "admin_settings"

// SettingsMigration names the settings table's migration.
const SettingsMigration = "2026_12_06_000001_create_admin_settings_table"

func createSettingsTable(ctx context.Context) error {
	return schema.Create(ctx, settingsTable, func(table *schema.Blueprint) {
		table.String("name").Primary()
		table.Text("value").Nullable()
		table.Timestamp("updated_at").Nullable()
	})
}

type settingRow struct {
	Name  string  `db:"name"`
	Value *string `db:"value"`
}

// settingsModel stands in for a model: settings are checked like a create
// form's fields, but no model holds them.
type settingsModel struct{}

// Setting returns one setting's stored value: a string, float64, bool, or nil
// when it was left empty. A Number and a Money (in minor units) are float64,
// a Toggle is a bool, everything else is a string: a Date and a DateTime as
// "2027-01-04T00:00:00Z", Tags as "a, b", and a CheckboxList, KeyValue and
// Repeater as JSON. ok is false when it was never saved; then use your own
// default (the field's Default is only the form's).
//
//	name, ok, err := admin.Setting(ctx, "site_name")
func Setting(ctx context.Context, key string) (value any, ok bool, err error) {
	rows, err := db.Table(settingsTable).WhereEq("name", key).Get[settingRow](ctx)
	if err != nil || len(rows) == 0 {
		return nil, false, err
	}
	if rows[0].Value == nil {
		return nil, true, nil
	}
	if err := json.Unmarshal([]byte(*rows[0].Value), &value); err != nil {
		return nil, false, fmt.Errorf("admin: setting %q: %w", key, err)
	}
	return value, true, nil
}

// SettingString is Setting for text: the stored value as a string, or
// fallback when it is unset or empty.
func SettingString(ctx context.Context, key, fallback string) string {
	v, ok, err := Setting(ctx, key)
	if s, isText := v.(string); err == nil && ok && isText && s != "" {
		return s
	}
	return fallback
}

func (p *Panel) settingsAllowed(r *web.Request) *web.Response {
	if len(p.cfg.Settings) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	if p.cfg.CanSettings != nil {
		if err := p.cfg.CanSettings(r); err != nil {
			return web.Fail(err)
		}
	} else if p.cfg.Roles != nil {
		// With a role matrix and no CanSettings, settings are the super
		// role's: a viewer must not switch the site off.
		if err := superOnly(r); err != nil {
			return web.Fail(err)
		}
	}
	return nil
}

// settings answers GET {path}/api/settings: the form and its current
// values; a field never saved shows its Default.
func (p *Panel) settings(r *web.Request) *web.Response {
	if resp := p.settingsAllowed(r); resp != nil {
		return resp
	}
	values := map[string]any{}
	fields := visibleFields(r, p.cfg.Settings)
	for _, f := range fields {
		if !fieldDef(f).IsInput() {
			continue
		}
		v, err := p.settingOrDefault(r, fieldDef(f).Name)
		if err != nil {
			return web.Fail(err)
		}
		values[fieldDef(f).Name] = v
	}
	p.openValues(fields, values)
	return lg.JSON(map[string]any{"data": values, "form": fieldSpecs(r, fields)})
}

// settingOptions answers GET {path}/api/settings/options/{field} with the
// records a BelongsTo among the settings offers.
func (p *Panel) settingOptions(r *web.Request) *web.Response {
	if resp := p.settingsAllowed(r); resp != nil {
		return resp
	}
	return p.pickerOptions(r, p.cfg.Settings)
}

// settingOrDefault is a setting's stored value, or its field's Default while
// it was never saved.
func (p *Panel) settingOrDefault(ctx context.Context, name string) (any, error) {
	v, ok, err := Setting(ctx, name)
	if err != nil || ok {
		return v, err
	}
	for _, f := range p.cfg.Settings {
		if fieldDef(f).Name == name {
			return fieldDef(f).Default, nil
		}
	}
	return nil, nil
}

// updateSettings answers PATCH {path}/api/settings: the fields go through
// their rules like a form's, then each is stored.
func (p *Panel) updateSettings(r *web.Request) *web.Response {
	if resp := p.settingsAllowed(r); resp != nil {
		return resp
	}
	body, resp := readBody(r)
	if resp != nil {
		return resp
	}
	changed := takeChanged(body)
	// Only the settings the request sends are checked and stored: one left
	// out keeps its value rather than falling back to its default, and so
	// does a read-only one, whatever is sent for it.
	var fields []field.Field
	for _, f := range visibleFields(r, p.cfg.Settings) {
		if fieldDef(f).ReadOnly {
			continue
		}
		if _, sent := body[fieldDef(f).Name]; sent || !fieldDef(f).IsInput() {
			fields = append(fields, f)
		}
	}
	in := &formTaker{p: p, r: r, res: formOnly[settingsModel]{slug: "settings"}, errs: fieldErrors{}, changed: changed}
	in.saved = func(names []string) (map[string]any, error) {
		out := map[string]any{}
		for _, name := range names {
			v, err := p.settingOrDefault(r, name)
			if err != nil {
				return nil, err
			}
			out[name] = v
		}
		return out, nil
	}
	values, errs, err := p.takeForm(in, fields, body)
	if err != nil {
		return web.Fail(err)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	// unset are the defaults the user saw and saved, though not changed. They
	// are stored where there is no value: one that someone else saves at this
	// moment stays.
	unset := map[string]bool{}
	if changed != nil {
		saved, err := db.Table(settingsTable).Get[settingRow](r)
		if err != nil {
			return web.Fail(err)
		}
		for name := range values {
			if !slices.ContainsFunc(saved, func(row settingRow) bool { return row.Name == name }) {
				unset[name] = !changed[name]
				changed[name] = true
			}
		}
	}
	keepChanged(values, changed)

	var rows, defaults []db.Values
	var names []string
	for _, f := range fields {
		name := fieldDef(f).Name
		v, ok := values[name]
		if !ok {
			continue
		}
		var stored any
		if v != nil {
			text, err := json.Marshal(v)
			if err != nil {
				return web.Fail(err)
			}
			stored = string(text)
		}
		names = append(names, name)
		row := db.Values{"name": name, "value": stored, "updated_at": date.Now(r)}
		if unset[name] {
			defaults = append(defaults, row)
		} else {
			rows = append(rows, row)
		}
	}
	// Not InsertOrIgnore: on MySQL that cuts a value that does not fit.
	if _, err := db.Table(settingsTable).Upsert(r, defaults, []string{"name"}, []string{"name"}); err != nil {
		return web.Fail(err)
	}
	if _, err := db.Table(settingsTable).Upsert(r, rows, []string{"name"}, []string{"value", "updated_at"}); err != nil {
		return web.Fail(err)
	}
	if len(names) > 0 {
		// Names only: a setting may be a secret, and not every reader of the
		// log may see each one.
		p.logPanel(r, settingsEntries, "", "settings", names...)
	}
	return lg.JSON(map[string]any{"saved": true})
}

// checkSettings finds settings without a name, or of a type that settings
// cannot keep, at startup.
func (p *Panel) checkSettings() error {
	for _, f := range p.cfg.Settings {
		if fieldDef(f).IsInput() && fieldDef(f).Name == "" {
			return fmt.Errorf("admin: a setting field has no name")
		}
		switch s := fieldDef(f); {
		case s.Type == manyType || s.Type == "file" || s.Type == mediaType:
			return fmt.Errorf("admin: setting %q is a %s field, which settings do not support: they keep values, not files or links to records", s.Name, s.Type)
		case isSharedTags(s):
			return fmt.Errorf("admin: setting %q has shared tags, which belong to records; leave out .Shared()", s.Name)
		case s.Type == "password":
			return fmt.Errorf("admin: setting %q is a password field, which is stored as a hash and cannot be read back; keep secrets in .env", s.Name)
		}
	}
	return nil
}
