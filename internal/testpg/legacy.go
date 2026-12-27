//go:build integration

package testpg

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// GuardLegacyTables makes any write by the app role to the per-project user
// tables of earlier releases an error, except the erasure of a person and the
// deletes of a purge (US-R060). It is a rule for the code and lives in the
// tests only: a server of the release before organisations, still running
// during the upgrade or brought back after it, writes to users when somebody
// signs in. A superuser is let through, so a test can arrange rows.
func GuardLegacyTables(t *testing.T, admin *pgxpool.Pool) {
	t.Helper()
	if _, err := admin.Exec(context.Background(), `
create or replace function resonans_app.test_guard_legacy() returns trigger language plpgsql as $$
begin
  if (select rolsuper from pg_roles where rolname = current_user)
     or (tg_op = 'UPDATE' and tg_table_name = 'users' and to_jsonb(new)->>'issuer' = 'erased')
     or (tg_op = 'UPDATE' and tg_table_name = 'invitations' and to_jsonb(new)->>'email' like 'erased-%@erased.invalid') then
    return new;
  end if;
  raise exception 'a write to %, which is kept read-only: %', tg_table_name, tg_op;
end $$;
create or replace trigger test_guard before insert or update on resonans_app.users for each row execute function resonans_app.test_guard_legacy();
create or replace trigger test_guard before insert or update on resonans_app.user_roles for each row execute function resonans_app.test_guard_legacy();
create or replace trigger test_guard before insert or update on resonans_app.invitations for each row execute function resonans_app.test_guard_legacy();`); err != nil {
		t.Fatalf("guard the tables of earlier releases: %v", err)
	}
}
