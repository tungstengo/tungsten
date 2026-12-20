package admin_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
)

// together sends n requests at the same moment and counts the answers that
// were not told to wait: the guesses that were really checked. A limit that
// looks first and counts afterwards holds for one request after another and
// lets a burst through.
func together(n int, send func(i int) *webtest.Response) (checked int) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			res := send(i)
			if !strings.Contains(res.Body, "throttled") && res.Status != 429 {
				mu.Lock()
				checked++
				mu.Unlock()
			}
		})
	}
	close(start)
	wg.Wait()
	return checked
}

func guess(c *laraveltest.Client, email string, i int) *webtest.Response {
	return c.PostJSON("/admin/api/login", map[string]any{"email": email, "password": fmt.Sprint("wrong-", i)})
}

// Five a minute for one email from one address, sent together or not.
func TestABurstOfPasswordsIsLimited(t *testing.T) {
	client := newAuthApp(t)
	client.Freeze()
	if n := together(40, func(i int) *webtest.Response { return guess(client.NewBrowser(), "admin@example.com", i) }); n != 5 {
		t.Errorf("%d of 40 passwords were checked, want 5", n)
	}
	// The owner, elsewhere, is not held by it.
	client.NewBrowser().WithIP("198.51.100.9").PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
}

// Thirty an hour for one account, from however many addresses at once.
func TestABurstFromManyAddressesIsLimited(t *testing.T) {
	client := newAuthApp(t)
	client.Freeze()
	if n := together(80, func(i int) *webtest.Response {
		return guess(client.NewBrowser().WithIP(fmt.Sprintf("198.51.100.%d", i+1)), "admin@example.com", i)
	}); n != 30 {
		t.Errorf("%d of 80 passwords were checked, want 30", n)
	}
}

// Twenty wrong passwords a minute for one address, however many accounts
// they are spread over and sent together.
func TestABurstOverManyAccountsIsLimited(t *testing.T) {
	client := newAuthApp(t)
	client.Freeze()
	if n := together(150, func(i int) *webtest.Response {
		return guess(client.NewBrowser(), fmt.Sprintf("user%d@example.com", i), i)
	}); n != 20 {
		t.Errorf("%d of 150 passwords were checked, want 20", n)
	}
}

// Right passwords from one address are not wrong ones: an office signs in.
func TestAnOfficeSignsIn(t *testing.T) {
	client := newAuthApp(t)
	client.Freeze()
	for i := range 40 {
		if res := client.NewBrowser().PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}); res.Status != 200 {
			t.Fatalf("sign-in %d from one address: %d %s", i+1, res.Status, res.Body)
		}
	}
}

func TestABurstOfTwoFactorCodesIsLimited(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).Body), &setup); err != nil {
		t.Fatal(err)
	}
	code := func(c *laraveltest.Client, url string) func(int) *webtest.Response {
		return func(int) *webtest.Response { return c.PostJSON(url, map[string]any{"code": "000000"}) }
	}
	// Turning it on…
	if n := together(40, code(client, "/admin/api/two-factor/confirm")); n != 5 {
		t.Errorf("%d of 40 codes were checked while turning it on, want 5", n)
	}
	client.Travel(2 * time.Minute)
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now().Add(2*time.Minute))}).AssertOK()

	// And signing in with it, from sessions that each gave the password.
	var browsers []*laraveltest.Client
	for range 40 {
		b := client.NewBrowser()
		b.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
		browsers = append(browsers, b)
	}
	if n := together(40, func(i int) *webtest.Response {
		return browsers[i].PostJSON("/admin/api/login/two-factor", map[string]any{"code": "000000"})
	}); n != 5 {
		t.Errorf("%d of 40 codes were checked at sign-in, want 5", n)
	}
}

// The password asked for again in an open session.
func TestABurstOfConfirmationsIsLimited(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Profile = admin.Profile[User]() })
	client.Freeze()
	signIn(t, client, "admin@example.com")
	if n := together(40, func(i int) *webtest.Response {
		return client.PatchJSON("/admin/api/profile", map[string]any{"email": "new@example.com", "current_password": fmt.Sprint("wrong-", i)})
	}); n != 5 {
		t.Errorf("%d of 40 passwords were checked, want 5", n)
	}
}

// Someone who keeps trying while told to wait does not use up the address
// for the others behind it.
func TestAThrottledVisitorDoesNotHoldTheOffice(t *testing.T) {
	client := newAuthApp(t)
	client.Freeze()
	for i := range 100 {
		guess(client.NewBrowser(), "user@example.com", i)
	}
	client.NewBrowser().PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
}

func TestABurstOfResetLinksIsLimited(t *testing.T) {
	client := newAuthApp(t, withResets)
	client.Freeze()
	if n := together(40, func(i int) *webtest.Response {
		return client.NewBrowser().GetJSON(fmt.Sprintf("/admin/api/password/check?email=admin%%40example.com&token=forged%d", i))
	}); n != 10 {
		t.Errorf("%d of 40 links were checked, want 10", n)
	}
}
