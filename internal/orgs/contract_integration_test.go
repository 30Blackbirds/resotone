//go:build integration

package orgs_test

import (
	"testing"

	"github.com/google/uuid"
)

// The contract the store in memory is held to, on Postgres.
func TestManagementContractOnPostgres(t *testing.T) {
	e := newEnv(t)
	checkContract(t, contractBackend{h: e.h, join: func(org, person, role string) {
		if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source) values ($1, $2, $3, 'manual')`,
			uuid.MustParse(org), uuid.MustParse(person), role); err != nil {
			t.Fatal(err)
		}
	}})
}
