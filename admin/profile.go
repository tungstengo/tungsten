package admin

import (
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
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
	return web.JSON(map[string]any{"data": values, "form": fieldSpecs(page.fields)})
}

func (p *Panel) updateProfile(r *web.Request) *web.Response {
	page, id, resp := p.profileTarget(r)
	if resp != nil {
		return resp
	}
	body, resp := readBody(r)
	if resp != nil {
		return resp
	}

	// A new password or a new email needs the current password, so a
	// session left open on someone else's screen cannot be used to take the
	// account over: a new email would let "Forgot password" do it.
	errs := fieldErrors{}
	sensitive := false
	for _, f := range page.fields {
		s := f.Spec()
		switch {
		case s.Type == "password" && !isBlank(body[s.Name]):
			sensitive = true
		case s.Type == "email" && !isBlank(body[s.Name]):
			stored, err := page.res.find(r, page.res, id, []string{s.Name})
			if err != nil {
				return failRecord(err)
			}
			if !strings.EqualFold(strings.TrimSpace(fmt.Sprint(body[s.Name])), fmt.Sprint(deref(stored[s.Name]))) {
				sensitive = true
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

	values, formErrs, err := p.formInput(r, page.res, page.fields, body, id)
	if err != nil {
		return web.Fail(err)
	}
	for name, list := range formErrs {
		errs[name] = append(errs[name], list...)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	if err := page.res.update(r, page.res, id, values); err != nil {
		return failRecord(err)
	}
	return web.JSON(map[string]any{"saved": true})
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
