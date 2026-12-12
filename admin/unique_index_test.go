package admin_test

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// People edits users with no Unique rule on the email, though the table has
// a unique index on it: the database is what refuses the second address.
type People struct{ admin.Base[User] }

func (People) Meta() admin.Meta       { return admin.Meta{Slug: "people"} }
func (People) Table() []column.Column { return []column.Column{column.Text("name")} }
func (People) Form() []field.Field {
	return []field.Field{field.Text("name"), field.Email("email"), field.Password("password")}
}

// A write that breaks a unique index answers as the form's own error on the
// field, on every driver, and never shows the database's message.
func TestUniqueIndexIsAFormError(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = append(c.Resources, People{}) })
	signIn(t, client, "admin@example.com")
	body := client.PostJSON("/admin/api/r/people", map[string]any{"name": "Twin", "email": "admin@example.com", "password": "secret123"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "unique").Body
	if strings.Contains(body, "insert") || strings.Contains(body, "constraint") {
		t.Errorf("the database's message reached the browser: %s", body)
	}

	id := jsonID(t, client.PostJSON("/admin/api/r/people", map[string]any{"name": "Other", "email": "other@example.com", "password": "secret123"}).AssertCreated())
	client.PatchJSON(recordURL("people", id), map[string]any{"email": "admin@example.com"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "unique")
}
