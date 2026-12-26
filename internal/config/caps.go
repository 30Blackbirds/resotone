package config

import (
	"fmt"
	"strconv"

	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/users"
)

// loadCaps reads how much can be created. It is strict: a limit that fell back
// to its default on a typo would not be the one the operator set. Lowering one
// takes nothing away; it only refuses the next.
func (c *Config) loadCaps() error {
	c.Caps, c.MaxKeysPerProject = orgs.DefaultCaps, users.DefaultMaxKeys
	for _, s := range []struct {
		name string
		to   *int
	}{
		{"RESONANS_MAX_ORGS_PER_PERSON", &c.Caps.OrgsPerPerson},
		{"RESONANS_MAX_PROJECTS_PER_ORG", &c.Caps.ProjectsPerOrg},
		{"RESONANS_MAX_INVITATIONS_PER_ORG", &c.Caps.OpenInvitationsPerOrg},
		{"RESONANS_MAX_KEYS_PER_PROJECT", &c.MaxKeysPerProject},
	} {
		v := getenvOptional(s.name)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return fmt.Errorf("%s: must be a whole number from 1, got %q", s.name, v)
		}
		*s.to = n
	}
	return nil
}
