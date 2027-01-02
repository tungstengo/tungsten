package admin

import (
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
)

// A link that no longer works is told before a password is typed. Laravel
// for Go 0.7 gives no user for one, and 1.0 refuses it with an input error:
// the page took that for a fault of its own, and showed the form.
func TestALinkThatIsRefusedIsAnOldLink(t *testing.T) {
	var ok bool
	var err error
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{New(func(c *Config) {
		c.PasswordReset = &PasswordResets{validate: func(*web.Request, string, string) (bool, error) { return ok, err }}
	})}}, laraveltest.Env(map[string]string{"DATABASE_URL": ""}))
	const check = "/admin/api/password/check?email=ada%40example.com&token=x"

	ok, err = true, nil
	client.GetJSON(check).AssertOK().AssertJSONPath("valid", true)
	ok, err = false, nil
	client.GetJSON(check).AssertOK().AssertJSONPath("valid", false)
	ok, err = false, &web.InputError{}
	client.GetJSON(check).AssertOK().AssertJSONPath("valid", false)
	// What is a fault stays one.
	ok, err = false, errors.New("the cache is away")
	client.GetJSON(check).AssertInternalServerError()
}
