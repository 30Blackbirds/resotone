package config

import (
	"os"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/secret"
)

// appCodeKey seals the secrets of the apps that give Resotone's own accounts
// their codes (US-R016).
const appCodeKey = "RESONANS_APP_CODE_KEY"

// The settings of the second sign-in step (US-R015).
const (
	secondStepRequired    = "RESONANS_SECOND_STEP_REQUIRED"
	secondStepTimeClaim   = "RESONANS_SECOND_STEP_TIME_CLAIM"
	secondStepMethodClaim = "RESONANS_SECOND_STEP_METHOD_CLAIM"
	secondStepMethods     = "RESONANS_SECOND_STEP_METHODS"
)

// loadSecondStep reads the second sign-in step: the key for codes from an app,
// and the requirement. A requirement nobody could meet is refused: it would
// lock every administrator out. So is a value that is neither on nor off,
// which would look on and be off.
func (c *Config) loadSecondStep() problems {
	var p problems
	c.AppCodeKey = secretSetting(&p, appCodeKey)
	if n := len(c.AppCodeKey); n > 0 && n < secret.MinKeyLen {
		p.fail(appCodeKey, "must be at least %d characters, got %d", secret.MinKeyLen, n)
	}
	c.SecondStep = auth.SecondStepClaims{
		Time:    getenvOptional(secondStepTimeClaim),
		Method:  getenvOptional(secondStepMethodClaim),
		Methods: splitList(os.Getenv(secondStepMethods)),
	}
	switch v := getenvOptional(secondStepRequired); v {
	case "1":
		c.SecondStepRequired = true
	case "", "0":
		for _, name := range []string{secondStepTimeClaim, secondStepMethodClaim, secondStepMethods} {
			if getenvOptional(name) != "" {
				p.warn(name, "is set but %s is not 1, so no second sign-in step is required", secondStepRequired)
			}
		}
		return p
	default:
		p.fail(secondStepRequired, "must be 1 (on) or 0 (off), got %q", v)
		return p
	}
	sso, ownCodes := c.AuthEnabled(), c.AccountsEnabled() && c.AppCodeKey != ""
	switch {
	case !sso && !c.AccountsEnabled():
		p.fail(secondStepRequired, "is 1, but nobody could meet it: a second sign-in step needs single sign-on (RESONANS_JWT_ISSUER and RESONANS_JWKS_URL) or Resotone's own accounts (DATABASE_URL)")
	case !sso && !ownCodes:
		p.fail(secondStepRequired, "is 1, but nobody could meet it: set %s, so that people can set up an app for codes", appCodeKey)
	case !ownCodes:
		p.warn(secondStepRequired, "is 1, but %s is not set, so Resotone's own accounts cannot use the roles that need a second step", appCodeKey)
	}
	if !sso {
		for _, name := range []string{secondStepTimeClaim, secondStepMethodClaim, secondStepMethods} {
			if getenvOptional(name) != "" {
				p.warn(name, "is set but single sign-on is not, so it is not used")
			}
		}
		return p
	}
	if c.SecondStep.Time == "" && c.SecondStep.Method == "" {
		p.fail(secondStepRequired, "is 1, but nobody could meet it: name the claim your provider sets when the step was used, in %s or %s", secondStepTimeClaim, secondStepMethodClaim)
	}
	if c.SecondStep.Method != "" && len(c.SecondStep.Methods) == 0 {
		p.fail(secondStepMethods, "must list the values of %s that count, such as mfa,otp", secondStepMethodClaim)
	}
	if c.SecondStep.Method == "" && len(c.SecondStep.Methods) > 0 {
		p.fail(secondStepMethods, "is set, but %s does not name the claim that holds the method", secondStepMethodClaim)
	}
	return p
}
