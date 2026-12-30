package admin

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP is HMAC-SHA1; authenticator apps expect it.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// TwoFactors adds time-based one-time codes (TOTP, RFC 6238) to the panel's
// sign-in: a user who turns it on under Security scans a QR code with an
// authenticator app, and from then on signs in with their password and the
// app's six-digit code, or a one-time recovery code. Build it with
// TwoFactor.
type TwoFactors struct {
	// validate finds the user of the email and password: their id, and proof,
	// a digest of the stored password.
	validate func(r *web.Request, email, password string) (id, proof string, err error)
	// proof is the user's digest now, or "" when they are gone.
	proof func(r *web.Request, id string) (string, error)
	// login signs the user in. Without a code shown here, one who turned on
	// Laravel's own two-factor sign-in owes that one: lg.ErrOwesCode.
	login func(r *web.Request, id string, remember, coded bool) error
}

// TwoFactor turns on two-factor sign-in for T, the app's user model, which
// implements auth.Authenticatable. Secrets are stored encrypted with the app's key in the
// panel's admin_two_factor table; recovery codes only as hashes.
//
//	c.TwoFactor = admin.TwoFactor[models.User]()
func TwoFactor[T auth.Authenticatable]() *TwoFactors {
	return &TwoFactors{
		validate: func(r *web.Request, email, password string) (string, string, error) {
			user, err := auth.Validate[T](r, email, password)
			if err != nil || user == nil {
				return "", "", err
			}
			return (*user).AuthIdentifier(), passwordProof(*user), nil
		},
		proof: func(r *web.Request, id string) (string, error) {
			rows, err := model.Query[T]().WhereEq("id", id).Limit(1).Get(r)
			if err != nil || len(rows) == 0 {
				return "", err
			}
			return passwordProof(rows[0]), nil
		},
		login: func(r *web.Request, id string, remember, coded bool) error {
			rows, err := model.Query[T]().WhereEq("id", id).Limit(1).Get(r)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return errors.New("admin: the signing-in user is gone")
			}
			if coded {
				return lg.Login(r, &rows[0], remember)
			}
			return lg.LoginAfterPassword(r, &rows[0], remember)
		},
	}
}

// passwordProof tells whether a password was changed since, without keeping
// its hash.
func passwordProof(u auth.Authenticatable) string {
	sum := sha256.Sum256([]byte(u.AuthPassword()))
	return hex.EncodeToString(sum[:])
}

// TwoFactorMigration names the two-factor table's migration.
const TwoFactorMigration = "2026_12_06_000005_create_admin_two_factor_table"

const twoFactorTable = "admin_two_factor"

func createTwoFactorTable(ctx context.Context) error {
	return schema.Create(ctx, twoFactorTable, func(table *schema.Blueprint) {
		table.String("user_id").Primary()
		table.Text("secret")
		table.Text("recovery").Nullable()
		table.BigInteger("last_step").Default(0)
		table.Timestamp("confirmed_at").Nullable()
	})
}

type twoFactorRow struct {
	UserID      string     `db:"user_id"`
	Secret      string     `db:"secret"`
	Recovery    *string    `db:"recovery"`
	LastStep    int64      `db:"last_step"`
	ConfirmedAt *time.Time `db:"confirmed_at"`
}

const (
	totpPeriod   = 30
	totpDigits   = 6
	recoveryKeep = 8
	// pendingKey holds, in the session, a sign-in that passed the password
	// and waits for its code.
	pendingKey = "admin.two_factor"
	pendingFor = 5 * time.Minute
	// appCodeKey holds, in the session, the email of a sign-in that passed
	// the password and waits for the code of Laravel for Go's own two-factor
	// sign-in, which the app offers its users. Laravel keeps the rest.
	appCodeKey = "admin.app_code"
)

// codeLimit is how many wrong codes one pending sign-in may try per minute;
// codeDayLimit caps a day's guesses, so a known password and a patient
// attacker still stand little chance against the six digits.
var (
	codeLimit    = lg.PerMinute(5)
	codeDayLimit = lg.PerDay(30)
)

// passedKey holds, in the session, the id of the user who showed a code (or
// turned two-factor on) in it.
const passedKey = "admin.two_factor_passed"

// PassedTwoFactor counts the session's current user as having shown a
// code, for code that switches the session from one user to another on
// another proof: an impersonation, or the return to the user who started
// it. It holds only when someone showed a code in this session before the
// switch; a session that never did passes nothing on, and the new user
// shows their own code if they have two-factor on. Never call it after a
// password alone, which is what the code step is for.
func PassedTwoFactor(r *web.Request) {
	id := auth.ID(r)
	if id == "" || !r.HasSession() {
		return
	}
	if before, _ := r.Session().Value[string](passedKey); before == "" {
		return
	}
	r.Session().Put(passedKey, id)
}

// needsCode reports whether the signed-in user has two-factor on but this
// session never showed a code: they signed in some other way.
func (p *Panel) needsCode(r *web.Request) (bool, error) {
	id := auth.ID(r)
	if p.cfg.TwoFactor == nil || id == "" || !r.HasSession() {
		return false, nil
	}
	if passed, ok := r.Session().Value[string](passedKey); ok && passed == id {
		return false, nil
	}
	row, err := twoFactorOf(r, id)
	if err != nil {
		return false, err
	}
	return row != nil && row.ConfirmedAt != nil, nil
}

// holdForCode starts the code step for a session that is signed in but has
// not shown a code yet.
func (p *Panel) holdForCode(r *web.Request) {
	if pending, ok := r.Session().Value[pendingLogin](pendingKey); ok && pending.ID == auth.ID(r) && date.Now(r).Unix() <= pending.Until {
		return
	}
	proof, err := p.cfg.TwoFactor.proof(r, auth.ID(r))
	if err != nil {
		slog.ErrorContext(r, "admin: reading the user who owes a two-factor code", "error", err)
		return
	}
	r.Session().Put(pendingKey, pendingLogin{ID: auth.ID(r), Until: date.Now(r).Add(pendingFor).Unix(), Proof: proof})
}

// askForCode answers a panel request from such a session: the API says so,
// a page goes to the sign-in page's code step.
func (p *Panel) askForCode(r *web.Request) *web.Response {
	p.holdForCode(r)
	if strings.HasPrefix(r.URL.Path, p.apiPrefix()) || r.Header.Get("Accept") == "application/json" {
		body := map[string]any{"message": "Enter your two-factor code.", "two_factor": true}
		// As in denied: who has no code to enter needs the banner's way back.
		if banners := p.bannersFor(r); len(banners) > 0 && !fromClient(r) {
			body["banners"] = banners
		}
		return lg.JSON(body).WithStatus(http.StatusUnauthorized)
	}
	return web.Redirect(p.prefix() + "/login?two_factor=1&next=" + url.QueryEscape(r.URL.RequestURI()))
}

type pendingLogin struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Remember bool   `json:"remember"`
	Until    int64  `json:"until"`
	// Proof is of the password given: a new one ends this sign-in, as it
	// ends the account's sessions.
	Proof string `json:"proof"`
}

func twoFactorOf(ctx context.Context, userID string) (*twoFactorRow, error) {
	rows, err := db.Table(twoFactorTable).WhereEq("user_id", userID).Get[twoFactorRow](ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// totp is the code for one 30-second step of a secret.
func totp(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) //nolint:gosec // steps are positive Unix times / 30
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, n%1_000_000)
}

// checkCode finds the step code matches, one step either side of now for
// clocks that drift; a step at or before last was used already. It answers
// 0 when none matches.
func checkCode(secret []byte, code string, now time.Time, last int64) int64 {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return 0
	}
	step := now.Unix() / totpPeriod
	for _, s := range []int64{step - 1, step, step + 1} {
		if s > last && subtle.ConstantTimeCompare([]byte(totp(secret, s)), []byte(code)) == 1 {
			return s
		}
	}
	return 0
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// hashRecovery is how a recovery code is stored: an HMAC-SHA256 keyed with
// the app key over the user and the code. A plain hash of a 50-bit code
// could be found by trying every code offline from a leaked table; without
// the key that is no longer possible, and the user binds a code to its
// owner.
func hashRecovery(key []byte, userID, code string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("admin-recovery\x00" + userID + "\x00" + strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))))
	return hex.EncodeToString(m.Sum(nil))
}

func newRecoveryCodes(ctx context.Context, userID string) (plain []string, hashed []string, err error) {
	keys, err := appKeys(ctx)
	if err != nil {
		return nil, nil, err
	}
	for range recoveryKeep {
		raw := rand.Text()[:10]
		code := raw[:5] + "-" + raw[5:]
		plain = append(plain, code)
		hashed = append(hashed, hashRecovery(keys[0], userID, code))
	}
	return plain, hashed, nil
}

func (p *Panel) twoFactorOn() *web.Response {
	if p.cfg.TwoFactor == nil {
		return web.Abort(http.StatusNotFound)
	}
	return nil
}

// --- Signing in --------------------------------------------------------

// beginTwoFactor is the login's first step for a panel with TwoFactor: the
// password is checked without signing in; a user with two-factor on is
// asked for a code, the others are signed in at once.
func (p *Panel) beginTwoFactor(r *web.Request, email, password string, remember bool) (twoStep bool, err error) {
	id, proof, err := p.cfg.TwoFactor.validate(r, email, password)
	if err != nil {
		return false, err
	}
	if id == "" {
		return false, &web.InputError{}
	}
	row, err := twoFactorOf(r, id)
	if err != nil {
		return false, err
	}
	if row == nil || row.ConfirmedAt == nil {
		return false, p.cfg.TwoFactor.login(r, id, remember, false)
	}
	r.Session().Put(pendingKey, pendingLogin{ID: id, Email: email, Remember: remember, Until: date.Now(r).Add(pendingFor).Unix(), Proof: proof})
	return true, nil
}

// signInAgain answers a code whose sign-in is no longer waiting for it.
func signInAgain(r *web.Request) *web.Response {
	return lg.JSON(map[string]string{"message": tell(r, "Sign in again."), "restart": "1"}).WithStatus(http.StatusUnprocessableEntity)
}

// loginAppCode is loginTwoFactor for a user who turned on Laravel for Go's
// own two-factor sign-in, in the app: Laravel knows who waits, checks the
// code, limits the guesses and signs them in.
func (p *Panel) loginAppCode(r *web.Request, email string) *web.Response {
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	field := "code"
	code, _ := body["code"].(string)
	if recovery, _ := body["recovery_code"].(string); recovery != "" {
		field, code = "recovery_code", recovery
	}
	if err := lg.CompleteCode(r, code); err != nil {
		errs := fieldErrors{}
		if wait := lg.ToldToWait(err); wait > 0 {
			errs.add(field, "throttled", wait)
			return invalid(errs)
		}
		if _, wrong := errors.AsType[*web.InputError](err); wrong {
			errs.add(field, "two_factor", nil)
			return invalid(errs)
		}
		if errors.Is(err, auth.ErrUnauthenticated) {
			r.Session().Forget(appCodeKey)
			return signInAgain(r)
		}
		return web.Fail(err)
	}
	r.Session().Forget(appCodeKey)
	r.Session().Put(passedKey, auth.ID(r))
	return p.letIn(r, email, body)
}

// loginTwoFactor answers POST {path}/api/login/two-factor with {"code"} or
// {"recovery_code"}: the second step of a sign-in the password started.
func (p *Panel) loginTwoFactor(r *web.Request) *web.Response {
	if !lg.HasAuth(r) || !r.HasSession() {
		return web.Fail(lg.ErrNoAuth)
	}
	if email, ok := r.Session().Value[string](appCodeKey); ok {
		return p.loginAppCode(r, email)
	}
	if p.cfg.TwoFactor == nil {
		return signInAgain(r)
	}
	pending, ok := r.Session().Value[pendingLogin](pendingKey)
	ok = ok && pending.ID != "" && date.Now(r).Unix() <= pending.Until
	if ok {
		proof, err := p.cfg.TwoFactor.proof(r, pending.ID)
		if err != nil {
			return web.Fail(err)
		}
		ok = proof != "" && proof == pending.Proof
	}
	// Without an email they were signed in already and only held for the code
	// (holdForCode): the code takes them on from there, and signs in nobody
	// whose sign-in is over by now.
	held := pending.Email == ""
	if ok && held {
		ok = auth.ID(r) == pending.ID && !p.idleOut(r)
	}
	if !ok {
		r.Session().Forget(pendingKey)
		return signInAgain(r)
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	code, _ := body["code"].(string)
	recovery, _ := body["recovery_code"].(string)
	errs := fieldErrors{}
	field := "code"
	if recovery != "" {
		field = "recovery_code"
	}

	key, dayKey := "admin-2fa:"+pending.ID, "admin-2fa-day:"+pending.ID
	// Both counts are taken before the code is checked, so a burst gets no
	// more. The day's counts wrong codes only, as a right one must not clear
	// it: a try that is told to wait or turns out right gives its own back.
	wait, err := lg.Take(r, dayKey, codeDayLimit)
	if err != nil {
		return web.Fail(err)
	}
	if wait > 0 {
		errs.add(field, "throttled", wait)
		return invalid(errs)
	}
	notWrong := func() error { return lg.GiveBack(r, dayKey, codeDayLimit) }
	wait, err = lg.Take(r, key, codeLimit)
	if err != nil {
		return web.Fail(errors.Join(err, notWrong()))
	}
	if wait > 0 {
		if err := notWrong(); err != nil {
			return web.Fail(err)
		}
		errs.add(field, "throttled", wait)
		return invalid(errs)
	}

	passed, err := p.spendCode(r, pending.ID, code, recovery)
	if err != nil {
		return web.Fail(errors.Join(err, notWrong()))
	}
	if !passed {
		errs.add(field, "two_factor", nil)
		return invalid(errs)
	}
	if err := notWrong(); err != nil {
		return web.Fail(err)
	}
	if err := lg.Clear(r, key); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(pendingKey)
	if held {
		// To sign them in again would look like someone new to the app and
		// its plugins: an impersonation would end, and with it the log's
		// second name and the way back.
		r.Session().Regenerate()
	} else if err := p.cfg.TwoFactor.login(r, pending.ID, pending.Remember, true); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(passedKey, pending.ID)
	return p.letIn(r, pending.Email, body)
}

// spendCode checks a code or a recovery code for a user and uses it up:
// a code's step cannot sign in twice, a recovery code works once.
func (p *Panel) spendCode(r *web.Request, userID, code, recovery string) (bool, error) {
	row, err := twoFactorOf(r, userID)
	if err != nil || row == nil || row.ConfirmedAt == nil {
		return false, err
	}
	if recovery != "" {
		var hashes []string
		if row.Recovery != nil {
			if err := json.Unmarshal([]byte(*row.Recovery), &hashes); err != nil {
				return false, err
			}
		}
		keys, err := appKeys(r)
		if err != nil {
			return false, err
		}
		for _, key := range keys {
			want := hashRecovery(key, userID, recovery)
			for i, h := range hashes {
				if subtle.ConstantTimeCompare([]byte(h), []byte(want)) == 1 {
					rest, _ := json.Marshal(append(hashes[:i:i], hashes[i+1:]...))
					return claimRecovery(r, userID, *row.Recovery, string(rest))
				}
			}
		}
		return false, nil
	}
	secret, err := p.secretOf(r, row)
	if err != nil {
		return false, err
	}
	step := checkCode(secret, code, date.Now(r), row.LastStep)
	if step == 0 {
		return false, nil
	}
	return claimStep(r, userID, step)
}

// claimStep marks a code's step as used, and reports whether this request
// did it: of two that read the row before either wrote, one signs in.
func claimStep(ctx context.Context, userID string, step int64) (bool, error) {
	n, err := db.Table(twoFactorTable).WhereEq("user_id", userID).WhereLt("last_step", step).Update(ctx, db.Values{"last_step": step})
	return n == 1, err
}

// claimSetup turns two-factor on with v, for the secret the code was made
// with, and reports whether this request was the one that did. Sent twice at
// once, the second would replace the recovery codes that the first has shown.
func claimSetup(ctx context.Context, userID, secret string, v db.Values) (bool, error) {
	n, err := db.Table(twoFactorTable).WhereEq("user_id", userID).WhereNull("confirmed_at").WhereEq("secret", secret).Update(ctx, v)
	return n == 1, err
}

// claimRecovery is claimStep for a recovery code: was are the stored codes
// as the request read them, rest those left without the one it was given.
func claimRecovery(ctx context.Context, userID, was, rest string) (bool, error) {
	n, err := db.Table(twoFactorTable).WhereEq("user_id", userID).WhereEq("recovery", was).Update(ctx, db.Values{"recovery": rest})
	return n == 1, err
}

func (p *Panel) secretOf(ctx context.Context, row *twoFactorRow) ([]byte, error) {
	encoded, err := crypt.DecryptString(ctx, row.Secret)
	if err != nil {
		return nil, err
	}
	return b32.DecodeString(encoded)
}

// --- The Security page -----------------------------------------------

// twoFactorStatus answers GET {path}/api/two-factor: whether the signed-in
// user has two-factor on, and how many recovery codes are left.
func (p *Panel) twoFactorStatus(r *web.Request) *web.Response {
	if resp := p.twoFactorOn(); resp != nil {
		return resp
	}
	row, err := twoFactorOf(r, auth.ID(r))
	if err != nil {
		return web.Fail(err)
	}
	out := map[string]any{"enabled": row != nil && row.ConfirmedAt != nil, "recovery_left": 0}
	if row != nil && row.Recovery != nil {
		out["recovery_left"] = len(readStored[[]string](r, *row.Recovery, "recovery codes of user", row.UserID))
	}
	return lg.JSON(out)
}

// confirmPassword checks the signed-in user's password before a change to
// their second factor, so a session left open cannot turn it off.
func confirmPassword(r *web.Request, body map[string]any) *web.Response {
	password, _ := body["password"].(string)
	rule, wait, err := checkPassword(r, password)
	if err != nil {
		return web.Fail(err)
	}
	if rule != "" {
		errs := fieldErrors{}
		errs.add("password", rule, waitValue(rule, wait))
		return invalid(errs)
	}
	return nil
}

// enableTwoFactor answers POST {path}/api/two-factor/enable with
// {"password"}: a new secret, not yet in force, and its otpauth URI for the
// QR code. Confirming a code from the app turns it on.
func (p *Panel) enableTwoFactor(r *web.Request) *web.Response {
	if resp := p.twoFactorOn(); resp != nil {
		return resp
	}
	if resp := p.refuseDemo(r); resp != nil {
		return resp
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	if resp := confirmPassword(r, body); resp != nil {
		return resp
	}
	if row, err := twoFactorOf(r, auth.ID(r)); err != nil {
		return web.Fail(err)
	} else if row != nil && row.ConfirmedAt != nil {
		return lg.JSON(map[string]string{"message": tell(r, "Two-factor sign-in is already on.")}).WithStatus(http.StatusConflict)
	}
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return web.Fail(err)
	}
	secret := b32.EncodeToString(raw)
	sealed, err := crypt.EncryptString(r, secret)
	if err != nil {
		return web.Fail(err)
	}
	_, err = db.Table(twoFactorTable).Upsert(r, []db.Values{{"user_id": auth.ID(r), "secret": sealed, "recovery": nil, "last_step": 0, "confirmed_at": nil}},
		[]string{"user_id"}, []string{"secret", "recovery", "last_step", "confirmed_at"})
	if err != nil {
		return web.Fail(err)
	}
	account := auth.ID(r)
	if p.cfg.User != nil {
		if info := p.cfg.User(r); info.Email != "" {
			account = info.Email
		}
	}
	issuer := p.cfg.Brand
	uri := "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + url.Values{
		"secret": {secret}, "issuer": {issuer}, "digits": {fmt.Sprint(totpDigits)}, "period": {fmt.Sprint(totpPeriod)},
	}.Encode()
	return lg.JSON(map[string]string{"secret": secret, "uri": uri})
}

// confirmTwoFactor answers POST {path}/api/two-factor/confirm with
// {"code"}: a right code from the app turns two-factor on and returns the
// recovery codes, shown this once.
func (p *Panel) confirmTwoFactor(r *web.Request) *web.Response {
	if resp := p.twoFactorOn(); resp != nil {
		return resp
	}
	if resp := p.refuseDemo(r); resp != nil {
		return resp
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	row, err := twoFactorOf(r, auth.ID(r))
	if err != nil {
		return web.Fail(err)
	}
	if row == nil || row.ConfirmedAt != nil {
		return lg.JSON(map[string]string{"message": tell(r, "Start again.")}).WithStatus(http.StatusConflict)
	}
	secret, err := p.secretOf(r, row)
	if err != nil {
		return web.Fail(err)
	}
	// Wrong codes are limited as at sign-in: a session left open must not
	// be able to try codes without end.
	errs := fieldErrors{}
	key := "admin-2fa-confirm:" + auth.ID(r)
	wait, err := lg.Take(r, key, codeLimit)
	if err != nil {
		return web.Fail(err)
	}
	if wait > 0 {
		errs.add("code", "throttled", wait)
		return invalid(errs)
	}
	code, _ := body["code"].(string)
	step := checkCode(secret, code, date.Now(r), 0)
	if step == 0 {
		errs.add("code", "two_factor", nil)
		return invalid(errs)
	}
	if err := lg.Clear(r, key); err != nil {
		return web.Fail(err)
	}
	plain, hashed, err := newRecoveryCodes(r, auth.ID(r))
	if err != nil {
		return web.Fail(err)
	}
	stored, _ := json.Marshal(hashed)
	if first, err := claimSetup(r, auth.ID(r), row.Secret, db.Values{"confirmed_at": date.Now(r), "last_step": step, "recovery": string(stored)}); err != nil {
		return web.Fail(err)
	} else if !first {
		return lg.JSON(map[string]string{"message": tell(r, "Start again.")}).WithStatus(http.StatusConflict)
	}
	// This session just showed a code from the app.
	r.Session().Put(passedKey, auth.ID(r))
	p.logAccount(r, "two_factor_on")
	return lg.JSON(map[string]any{"recovery_codes": plain})
}

// disableTwoFactor answers POST {path}/api/two-factor/disable with
// {"password"}.
func (p *Panel) disableTwoFactor(r *web.Request) *web.Response {
	if resp := p.twoFactorOn(); resp != nil {
		return resp
	}
	if resp := p.refuseDemo(r); resp != nil {
		return resp
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	if resp := confirmPassword(r, body); resp != nil {
		return resp
	}
	if _, err := db.Table(twoFactorTable).WhereEq("user_id", auth.ID(r)).Delete(r); err != nil {
		return web.Fail(err)
	}
	p.logAccount(r, "two_factor_off")
	return lg.JSON(map[string]bool{"enabled": false})
}

// newRecovery answers POST {path}/api/two-factor/recovery-codes with
// {"password"}: fresh recovery codes replace the old ones.
func (p *Panel) newRecovery(r *web.Request) *web.Response {
	if resp := p.twoFactorOn(); resp != nil {
		return resp
	}
	if resp := p.refuseDemo(r); resp != nil {
		return resp
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	if resp := confirmPassword(r, body); resp != nil {
		return resp
	}
	plain, hashed, err := newRecoveryCodes(r, auth.ID(r))
	if err != nil {
		return web.Fail(err)
	}
	stored, _ := json.Marshal(hashed)
	n, err := db.Table(twoFactorTable).WhereEq("user_id", auth.ID(r)).WhereNotNull("confirmed_at").Update(r, db.Values{"recovery": string(stored)})
	if err != nil {
		return web.Fail(err)
	}
	if n == 0 {
		return lg.JSON(map[string]string{"message": tell(r, "Two-factor sign-in is off.")}).WithStatus(http.StatusConflict)
	}
	p.logAccount(r, "recovery_codes")
	return lg.JSON(map[string]any{"recovery_codes": plain})
}

// waitValue is a throttled rule's value, the seconds to wait; other rules
// carry none.
func waitValue(rule string, wait int) any {
	if rule == "throttled" {
		return wait
	}
	return nil
}
