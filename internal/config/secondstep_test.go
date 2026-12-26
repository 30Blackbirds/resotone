package config

import (
	"strings"
	"testing"
)

// US-R015: the requirement is off unless asked for, and a requirement nobody
// could meet stops the start with a line that says what is missing.
func TestSecondStepSettings(t *testing.T) {
	const required, at, method, methods = "RESONANS_SECOND_STEP_REQUIRED", "RESONANS_SECOND_STEP_TIME_CLAIM",
		"RESONANS_SECOND_STEP_METHOD_CLAIM", "RESONANS_SECOND_STEP_METHODS"
	for name, tc := range map[string]struct {
		env     map[string]string
		noSSO   bool
		on      bool
		refused string // part of the refusal
		warned  string // part of a warning
	}{
		"nothing set":                 {},
		"off":                         {env: map[string]string{required: "0"}},
		"a time":                      {env: map[string]string{required: "1", at: "mfa_at"}, on: true},
		"a time and a method":         {env: map[string]string{required: "1", at: "second_step_at", method: "second_step_method", methods: "app, recovery"}, on: true},
		"amr":                         {env: map[string]string{required: "1", method: "amr", methods: "mfa"}, on: true},
		"neither on nor off":          {env: map[string]string{required: "true", at: "mfa_at"}, refused: required + ": must be 1"},
		"without single sign-on":      {env: map[string]string{required: "1", at: "mfa_at"}, noSSO: true, refused: "needs single sign-on"},
		"without a claim":             {env: map[string]string{required: "1"}, refused: "name the claim"},
		"a method claim, no methods":  {env: map[string]string{required: "1", method: "amr"}, refused: methods + ": must list"},
		"methods, no method claim":    {env: map[string]string{required: "1", at: "mfa_at", methods: "mfa"}, refused: methods + ": is set, but"},
		"claims named, but not asked": {env: map[string]string{at: "mfa_at"}, warned: at + ": is set but"},
	} {
		t.Run(name, func(t *testing.T) {
			clearAuthEnv(t)
			if !tc.noSSO {
				withJWT(t)
				t.Setenv("RESONANS_JWT_AUDIENCE", "resotone")
			}
			for _, k := range []string{required, at, method, methods} {
				t.Setenv(k, tc.env[k])
			}
			cfg, err := Load()
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("err = %v, want %q", err, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.SecondStepRequired != tc.on {
				t.Errorf("required = %v, want %v", cfg.SecondStepRequired, tc.on)
			}
			if got := strings.Join(cfg.Warnings, "\n"); !strings.Contains(got, tc.warned) || (tc.warned == "") != (got == "") {
				t.Errorf("warnings = %q, want %q", got, tc.warned)
			}
			if tc.env[methods] == "app, recovery" && strings.Join(cfg.SecondStep.Methods, "|") != "app|recovery" {
				t.Errorf("methods = %q", cfg.SecondStep.Methods)
			}
		})
	}
}
