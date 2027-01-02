package admin

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// formOnly lets the panel's own pages (profile, settings) reuse a form's
// checks without being a resource in the menu: it has a slug for errors
// and no table.
type formOnly[T any] struct {
	Base[T]
	slug string
}

func (f formOnly[T]) Meta() Meta           { return Meta{Slug: f.slug} }
func (formOnly[T]) Table() []column.Column { return nil }
func (formOnly[T]) panelForm()             {}

// panelForm marks the panel's own forms, which the role matrix leaves to
// their own checks (Can on a page, CanSettings, the Super role for roles,
// the user's own row for the profile).
type panelForm interface{ panelForm() }

// ProfilePage is the signed-in user's own page: their name, email and
// password, or the fields you give. Build it with Profile.
type ProfilePage struct {
	res    Resource
	fields []field.Field
}

// Profile adds a "Profile" page to the user menu where each user edits
// their own row of T, the app's user model, found by auth.ID. Without
// fields it edits name, email (unique in users) and password; changing the
// password asks for the current one.
//
//	c.Profile = admin.Profile[models.User]()
func Profile[T any](fields ...field.Field) *ProfilePage {
	if len(fields) == 0 {
		fields = []field.Field{
			field.Text("name").Required().Max(120),
			field.Email("email").Required().Max(160).Unique("users", "email"),
			field.Password("password").Min(8),
		}
	}
	return &ProfilePage{res: formOnly[T]{slug: "profile"}, fields: fields}
}

func (p *Panel) profile(r *web.Request) *web.Response {
	page, id, resp := p.profileTarget(r)
	if resp != nil {
		return resp
	}
	values, err := page.res.find(r, page.res, id, inputNames(page.fields))
	if err != nil {
		return failRecord(err)
	}
	p.openValues(page.fields, values)
	return lg.JSON(map[string]any{"data": values, "form": fieldSpecs(r, page.fields)})
}

// profileOptions answers GET {path}/api/profile/options/{field} with the
// records a BelongsTo of the profile offers.
func (p *Panel) profileOptions(r *web.Request) *web.Response {
	page, _, resp := p.profileTarget(r)
	if resp != nil {
		return resp
	}
	return p.pickerOptions(r, page.fields)
}

func (p *Panel) updateProfile(r *web.Request) *web.Response {
	page, id, resp := p.profileTarget(r)
	if resp != nil {
		return resp
	}
	if resp := p.refuseDemo(r); resp != nil {
		return resp
	}
	body, resp := readBody(r)
	if resp != nil {
		return resp
	}

	changed := takeChanged(body)

	// A new password or a new email needs the current password, so a
	// session left open on someone else's screen cannot be used to take the
	// account over: a new email would let "Forgot password" do it.
	errs := fieldErrors{}
	sensitive := false
	for _, f := range page.fields {
		s := fieldDef(f)
		if changed != nil && !changed[s.Name] {
			continue
		}
		value, sent := body[s.Name]
		switch {
		case s.Type == "password" && !isBlank(value):
			sensitive = true
		case s.Type == "email" && sent && (!isBlank(value) || !s.Rules.Required):
			stored, err := page.res.find(r, page.res, id, []string{s.Name})
			if err != nil {
				return failRecord(err)
			}
			// An emptied one is a change too: nobody could sign in with it.
			next, old := strings.TrimSpace(def.Text(value)), def.Text(deref(stored[s.Name]))
			if lowerASCII(next) != lowerASCII(old) {
				sensitive = true
			}
			// Let in by ADMIN_EMAILS under the old email, the user would
			// lock themselves out with the new one, another case included.
			if listed(p.cfg.AdminEmails, old) && !listed(p.cfg.AdminEmails, next) {
				errs.add(s.Name, "admin_email", next)
			}
		}
	}
	if sensitive {
		current, _ := body["current_password"].(string)
		rule, wait, err := checkPassword(r, current)
		if err != nil {
			return web.Fail(err)
		}
		if rule != "" {
			errs.add("current_password", rule, waitValue(rule, wait))
		}
	}

	in := &formTaker{p: p, r: r, res: page.res, key: id, errs: fieldErrors{}, changed: changed, record: true}
	values, formErrs, err := p.takeForm(in, page.fields, body)
	if err != nil {
		return web.Fail(err)
	}
	for name, list := range formErrs {
		errs[name] = append(errs[name], list...)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	keepChanged(values, changed)
	// The account's own password goes through Laravel's password change:
	// it keeps this browser signed in and signs every other session and
	// remember-me cookie out. Written as a plain column, the new hash would
	// sign this browser out as well.
	password, changing := "", false
	if _, ok := values[accountPassword]; ok && isPasswordField(page.fields, accountPassword) {
		// As the form's rules read it: a number sent for it is its digits.
		// Asserted to a string it would be "", an account anyone could open.
		plain, _ := textOf(def.Field{Type: "password"}, body[accountPassword])
		password, _ = plain.(string)
		delete(values, accountPassword)
		changing = true
	}
	// Together or not at all: an error must not leave half of the form saved.
	err = p.inTransaction(r, changing && len(values) > 0, func(r *web.Request) error {
		if len(values) > 0 {
			if err := page.res.update(r, page.res, id, values); err != nil {
				return err
			}
		}
		if changing {
			if password == "" {
				return errors.New("admin: an empty password reached the profile's save")
			}
			// A reset link asked for before the change must not undo it.
			// It is forgotten first: if that fails, nothing is changed.
			if err := forgetResetLink(r, id); err != nil {
				return fmt.Errorf("admin: the password is unchanged, as the open password reset link could not be ended: %w", err)
			}
			return lg.UpdatePassword(r, password)
		}
		return nil
	})
	if resp := brokeUnique(r, err, page.fields); resp != nil {
		return resp
	}
	if resp := p.tooLarge(r, err, page.res, page.fields, values); resp != nil {
		return resp
	}
	if err != nil {
		return failRecord(err, sentOf(page.fields, body)...)
	}
	saved := slices.Collect(maps.Keys(values))
	if changing {
		saved = append(saved, accountPassword)
	}
	if len(saved) > 0 {
		slices.Sort(saved)
		p.logAccount(r, "profile", saved...)
	}
	return lg.JSON(map[string]any{"saved": true})
}

// forgetResetLink is lg.ForgetResetLink; a test makes it fail.
var forgetResetLink = lg.ForgetResetLink

// accountPassword is the users column Laravel keeps the password hash in,
// the profile's password field.
const accountPassword = "password"

func isPasswordField(fields []field.Field, name string) bool {
	for _, f := range fields {
		if fieldDef(f).Name == name && fieldDef(f).Type == "password" {
			return true
		}
	}
	return false
}

func (p *Panel) profileTarget(r *web.Request) (*ProfilePage, string, *web.Response) {
	if p.cfg.Profile == nil {
		return nil, "", web.Abort(http.StatusNotFound)
	}
	id := auth.ID(r)
	if id == "" {
		return nil, "", web.Abort(http.StatusUnauthorized)
	}
	page := *p.cfg.Profile
	page.fields = visibleFields(r, page.fields)
	return &page, id, nil
}

// listed reports whether emails holds email, letter for letter as the
// installer's access rule asks.
func listed(emails []string, email string) bool {
	return slices.ContainsFunc(emails, func(e string) bool { return strings.TrimSpace(e) == email })
}

// lowerASCII is s with A to Z made small. strings.EqualFold and ToLower take
// a few other letters for these too (ſ for s, the Kelvin sign for k), and an
// email with one of them is somebody else's.
func lowerASCII(s string) string {
	return strings.Map(func(c rune) rune {
		if 'A' <= c && c <= 'Z' {
			return c + 'a' - 'A'
		}
		return c
	}, s)
}
