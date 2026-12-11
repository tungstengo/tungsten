package admin

import (
	"time"
)

// TOTPCode is the code for a base32 secret at a time, for tests that sign
// in as an authenticator app would.
func TOTPCode(secret string, at time.Time) string {
	raw, err := b32.DecodeString(secret)
	if err != nil {
		panic(err)
	}
	return totp(raw, at.Unix()/totpPeriod)
}
