// Package users holds the API keys of a project, and the shapes the per-project
// user and invitation routes speak. The people, their roles and the invitations
// themselves are in internal/orgs: nothing here reads or writes the per-project
// user tables of earlier releases. Tenant isolation is row level security, set
// per transaction the same way as the other stores.
package users

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
)

// PostgresStore is the persistent KeyAdmin.
type PostgresStore struct {
	pool *pgxpool.Pool
	// MaxKeys is how many API keys a tenant can hold; NewPostgresStore sets
	// DefaultMaxKeys.
	MaxKeys int
}

// NewPostgresStore wraps a pool that connects as the (non-bypass) app role.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool, MaxKeys: DefaultMaxKeys}
}

func parseRole(s string) auth.Role {
	r, _ := auth.ParseRole(s) // "" and anything unknown stay RoleNone
	return r
}

// inTenantTx runs fn in a transaction that sees one tenant's rows.
func (s *PostgresStore) inTenantTx(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("users: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		return fmt.Errorf("users: set tenant: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("users: commit: %w", err)
	}
	return nil
}

// MemoryStore is the in-process store for runs without a database. It forgets
// everything on restart.
type MemoryStore struct {
	mu      sync.Mutex
	users   map[key]*memUser
	apiKeys *memKeys // made on first use; see apikeys.go
	// MaxKeys is how many API keys a tenant can hold; NewMemoryStore sets
	// DefaultMaxKeys.
	MaxKeys int
	log     *activity.MemoryStore // nil = changes write no entry
}

type key struct {
	tenant      uuid.UUID
	issuer, sub string
}

type memUser struct {
	id       uuid.UUID
	disabled bool
	role     auth.Role
}

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{users: map[key]*memUser{}, MaxKeys: DefaultMaxKeys}
}

var _ auth.UserStore = (*MemoryStore)(nil)

// Login implements auth.UserStore.
func (m *MemoryStore) Login(_ context.Context, id auth.Identity) (auth.UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{id.Tenant, id.Issuer, id.Sub}
	u, ok := m.users[k]
	if !ok {
		u = &memUser{id: uuid.New()}
		m.users[k] = u
	}
	return auth.UserRecord{ID: u.id, Disabled: u.disabled, Role: u.role}, nil
}
