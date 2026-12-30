package admin

import (
	"context"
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

// ClaimStep and ClaimRecovery are tried directly: what they decide depends
// on two requests meeting at one moment.
var (
	ClaimStep     = claimStep
	ClaimRecovery = claimRecovery
	ClaimSetup    = claimSetup
)

// SetExportLimit lowers the most rows an export holds, and returns what puts
// it back.
func SetExportLimit(n int) (restore func()) {
	was := exportLimit
	exportLimit = n
	return func() { exportLimit = was }
}

// HoldDecoding takes the whole budget for decoding pictures, as one large
// picture does, and returns what gives it back.
func HoldDecoding() (release func()) {
	decoding.take(context.Background(), maxDecodeBytes)
	return func() { decoding.give(maxDecodeBytes) }
}

// FailResetLinks makes ending a password reset link fail, and returns what
// puts it back.
func FailResetLinks(err error) (restore func()) {
	was := forgetResetLink
	forgetResetLink = func(context.Context, string) error { return err }
	return func() { forgetResetLink = was }
}
