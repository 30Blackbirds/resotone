package config

import (
	"testing"

	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/users"
)

// US-R038 AC-1: the limits are settings, with the proposed defaults.
func TestCapsAreSettings(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := (orgs.Caps{OrgsPerPerson: 20, ProjectsPerOrg: 200, OpenInvitationsPerOrg: 200}); c.Caps != want || c.MaxKeysPerProject != 100 || users.DefaultMaxKeys != 100 {
		t.Errorf("defaults = %+v, %d keys", c.Caps, c.MaxKeysPerProject)
	}

	names := []string{"RESONANS_MAX_ORGS_PER_PERSON", "RESONANS_MAX_PROJECTS_PER_ORG", "RESONANS_MAX_INVITATIONS_PER_ORG", "RESONANS_MAX_KEYS_PER_PROJECT"}
	for i, name := range names {
		t.Setenv(name, string(rune('1'+i)))
	}
	if c, err = Load(); err != nil {
		t.Fatal(err)
	}
	if want := (orgs.Caps{OrgsPerPerson: 1, ProjectsPerOrg: 2, OpenInvitationsPerOrg: 3}); c.Caps != want || c.MaxKeysPerProject != 4 {
		t.Errorf("set = %+v, %d keys", c.Caps, c.MaxKeysPerProject)
	}

	for _, name := range names {
		for _, bad := range []string{"0", "-1", "many"} {
			t.Run(name+"="+bad, func(t *testing.T) {
				t.Setenv(name, bad)
				if _, err := Load(); err == nil {
					t.Error("the server would start with it")
				}
			})
		}
	}
}
