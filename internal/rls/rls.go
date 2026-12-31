// Package rls sets the row security scope of a database transaction.
//
// Resotone's tables are guarded by policies that read transaction-local
// settings (app.tenant_id, app.org_id, ...). A scope change sets the settings
// it is given and clears every other one, in one round trip, so nothing a
// previous step set can leak into the next. Every package that scopes a
// transaction goes through Set, so there is one list of settings.
package rls

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5/pgconn"
)

// Settings are every row security setting. A scope change clears all of them
// except the ones it sets.
var Settings = []string{
	"app.tenant_id", "app.org_id", "app.person_id", "app.identity_issuer",
	"app.identity_sub", "app.person_email", "app.invitation_probe", "app.operator",
	"app.auth", "app.invitation_link", "app.storage_sweep", "app.activity_sweep",
	// Not a scope: who makes the change, for the count of a page's changes.
	"app.actor",
}

// SetSQL sets the settings $1 to the values $2 (Values), for a scope change
// that is sent in a batch with what it is for.
const SetSQL = `select set_config(n, v, true) from unnest($1::text[], $2::text[]) as s(n, v)`

// Execer is the part of a transaction Set uses; pgx.Tx is one.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Set sets the given settings (name, value pairs) for the rest of the
// transaction and clears the others. A name that is not in Settings is a
// mistake in the caller and is refused, so a misspelled name cannot leave a
// setting empty.
func Set(ctx context.Context, tx Execer, kv ...string) error {
	values, err := Values(kv)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, SetSQL, Settings, values); err != nil {
		return fmt.Errorf("rls: set scope: %w", err)
	}
	return nil
}

// Values is the value of every setting in Settings, in its order: the one kv
// gives it, or "".
func Values(kv []string) ([]string, error) {
	if len(kv)%2 != 0 {
		return nil, fmt.Errorf("rls: scope: odd number of arguments")
	}
	out := make([]string, len(Settings))
	for i := 0; i < len(kv); i += 2 {
		j := slices.Index(Settings, kv[i])
		if j < 0 {
			return nil, fmt.Errorf("rls: scope: unknown setting %q", kv[i])
		}
		out[j] = kv[i+1]
	}
	return out, nil
}
