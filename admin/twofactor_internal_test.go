package admin

import (
	"testing"
	"time"
)

// RFC 6238, appendix B: the SHA-1 secret "12345678901234567890"; its
// eight-digit codes end in these six.
func TestTOTPMatchesTheRFC(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if got := totp(secret, unix/totpPeriod); got != want {
			t.Errorf("totp at %d = %s, want %s", unix, got, want)
		}
	}
}

func TestCheckCodeWindowAndReuse(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111109, 0)
	step := now.Unix() / totpPeriod
	if checkCode(secret, totp(secret, step), now, 0) != step {
		t.Error("the current code was refused")
	}
	if checkCode(secret, totp(secret, step-1), now, 0) != step-1 {
		t.Error("the previous step's code (clock drift) was refused")
	}
	if checkCode(secret, totp(secret, step-2), now, 0) != 0 {
		t.Error("a code a minute old was accepted")
	}
	if checkCode(secret, totp(secret, step), now, step) != 0 {
		t.Error("a used step was accepted again")
	}
	if checkCode(secret, "12345", now, 0) != 0 || checkCode(secret, "abcdef", now, 0) != 0 {
		t.Error("a malformed code was accepted")
	}
}

// A recovery code is stored as an HMAC keyed with the app key and bound to
// its user: a leaked table cannot be searched offline, nor a code moved to
// another account. Spelling (dash, case, spaces) does not matter.
func TestRecoveryCodesAreKeyedAndBound(t *testing.T) {
	key, other := []byte("app key one"), []byte("app key two")
	h := hashRecovery(key, "7", "ABCDE-FGHIJ")
	if h != hashRecovery(key, "7", " abcdefghij ") {
		t.Error("the same code spelled differently hashes differently")
	}
	if h == hashRecovery(key, "8", "ABCDE-FGHIJ") {
		t.Error("the code is not bound to its user")
	}
	if h == hashRecovery(other, "7", "ABCDE-FGHIJ") {
		t.Error("the code does not depend on the app key")
	}
}
