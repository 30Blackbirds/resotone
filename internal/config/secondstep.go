package config

import (
	"os"

	"github.com/30blackbirds/resotone/internal/auth"
)

// The settings of the second sign-in step (US-R015).
const (
	secondStepRequired    = "RESONANS_SECOND_STEP_REQUIRED"
	secondStepTimeClaim   = "RESONANS_SECOND_STEP_TIME_CLAIM"
	secondStepMethodClaim = "RESONANS_SECOND_STEP_METHOD_CLAIM"
	secondStepMethods     = "RESONANS_SECOND_STEP_METHODS"
)

// loadSecondStep reads the requirement of a second sign-in step. A requirement
// nobody could meet is refused: it would lock every administrator out. So is a
// value that is neither on nor off, which would look on and be off.
func (c *Config) loadSecondStep() problems {
	var p problems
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
	if !c.AuthEnabled() {
		p.fail(secondStepRequired, "is 1, but nobody could meet it: a second sign-in step needs single sign-on (RESONANS_JWT_ISSUER and RESONANS_JWKS_URL), since Resotone's own accounts have none yet")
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
