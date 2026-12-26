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
	const key = "RESONANS_APP_CODE_KEY"
	long := strings.Repeat("k", 32)
	for name, tc := range map[string]struct {
		env     map[string]string
		noSSO   bool
		noDB    bool
		on      bool
		refused string // part of the refusal
		warned  string // part of a warning
	}{
		"nothing set":                 {},
		"off":                         {env: map[string]string{required: "0"}},
		"a time":                      {env: map[string]string{required: "1", at: "mfa_at", key: long}, on: true},
		"a time and a method":         {env: map[string]string{required: "1", at: "second_step_at", method: "second_step_method", methods: "app, recovery", key: long}, on: true},
		"amr":                         {env: map[string]string{required: "1", method: "amr", methods: "mfa", key: long}, on: true},
		"neither on nor off":          {env: map[string]string{required: "true", at: "mfa_at"}, refused: required + ": must be 1"},
		"without a claim":             {env: map[string]string{required: "1", key: long}, refused: "name the claim"},
		"a method claim, no methods":  {env: map[string]string{required: "1", method: "amr"}, refused: methods + ": must list"},
		"methods, no method claim":    {env: map[string]string{required: "1", at: "mfa_at", methods: "mfa"}, refused: methods + ": is set, but"},
		"claims named, but not asked": {env: map[string]string{at: "mfa_at"}, warned: at + ": is set but"},
		// US-R016: Resotone's own accounts can meet it too, with a key.
		"own accounts only":           {env: map[string]string{required: "1", key: long}, noSSO: true, on: true},
		"own accounts, claims named":  {env: map[string]string{required: "1", key: long, at: "mfa_at"}, noSSO: true, on: true, warned: at + ": is set but single sign-on is not"},
		"own accounts without a key":  {env: map[string]string{required: "1"}, noSSO: true, refused: "set " + key},
		"nobody can sign in":          {env: map[string]string{required: "1", key: long}, noSSO: true, noDB: true, refused: "needs single sign-on"},
		"an upgrade without a key":    {env: map[string]string{required: "1", at: "mfa_at"}, on: true, warned: key + " is not set"},
		"a key, and nothing required": {env: map[string]string{key: long}},
		"a key that is too short":     {env: map[string]string{key: "short"}, refused: key + ": must be at least 32 characters, got 5"},
	} {
		t.Run(name, func(t *testing.T) {
			clearAuthEnv(t)
			if !tc.noSSO {
				withJWT(t)
				t.Setenv("RESONANS_JWT_AUDIENCE", "resotone")
			}
			for _, k := range []string{required, at, method, methods, key} {
				t.Setenv(k, tc.env[k])
			}
			if !tc.noDB {
				t.Setenv("DATABASE_URL", "postgres://resotone@127.0.0.1:1/none")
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
			if cfg.AppCodeKey != tc.env[key] {
				t.Error("the key was not read")
			}
			if tc.env[methods] == "app, recovery" && strings.Join(cfg.SecondStep.Methods, "|") != "app|recovery" {
				t.Errorf("methods = %q", cfg.SecondStep.Methods)
			}
		})
	}
}
