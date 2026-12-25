package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
)

// An API key is  rsk_<tenant>_<key id>_<secret>:
//
//	tenant, key id   32 hex characters each (a uuid without hyphens)
//	secret           43 characters, base64url of 32 random bytes
//
// The tenant and the id are not secret; they say where to look. Tenant
// isolation is row level security, which needs the tenant before any row can be
// read, so the key carries it. A key that names another tenant finds no row
// there. Only the SHA-256 of the secret is stored: the secret is 256 random
// bits, so a fast hash is enough, and a database dump holds nothing that
// authenticates.

const (
	// maxKeysPerTenant bounds the keys a tenant holds that are not revoked.
	maxKeysPerTenant = 100
	maxKeyNameLen    = 100
	// keyUseRefresh is how stale last_used_at may get before a request writes
	// it again, so that reads through a key do not all become writes.
	keyUseRefresh = 5 * time.Minute
)

var (
	// ErrKeyNotFound: no such key in this tenant (another tenant's is the same answer).
	ErrKeyNotFound = errors.New("users: no such API key")
	// ErrKeyInvalid: the request to create a key cannot be honored as given.
	ErrKeyInvalid = errors.New("users: invalid API key request")
	// ErrTooManyKeys: the tenant is at maxKeysPerTenant; revoke one first.
	ErrTooManyKeys = errors.New("users: too many API keys")
)

var keyPattern = regexp.MustCompile(`^rsk_([0-9a-f]{32})_([0-9a-f]{32})_([A-Za-z0-9_-]{43})$`)

// APIKey is one key as an administrator of its tenant sees it. It never holds
// the key itself.
type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Role       string     `json:"role"`
	CreatedAt  time.Time  `json:"createdAt"`
	CreatedBy  *uuid.UUID `json:"createdBy,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
	// CreatorName and CreatorFormerMember say who made the key, in a list: a
	// member of the project's organisation by name, anyone else as a former
	// member. This store knows no people; orgs.LiveKeys fills them in.
	CreatorName         string `json:"creatorName,omitempty"`
	CreatorFormerMember bool   `json:"creatorFormerMember,omitempty"`
}

// NewAPIKey is what an administrator chooses for a new key.
type NewAPIKey struct {
	Name      string
	Role      auth.Role
	ExpiresAt *time.Time
	CreatedBy uuid.UUID // the zero value records no creator
}

// validate reports why in cannot become a key, wrapped in ErrKeyInvalid.
func (in NewAPIKey) validate(now time.Time) error {
	name := strings.TrimSpace(in.Name)
	switch {
	case name == "" || len([]rune(name)) > maxKeyNameLen:
		return fmt.Errorf("%w: name must be 1-%d characters", ErrKeyInvalid, maxKeyNameLen)
	case in.Role != auth.RoleViewer && in.Role != auth.RoleEditor && in.Role != auth.RolePublisher:
		return fmt.Errorf("%w: role must be viewer, editor or publisher (a key cannot be admin)", ErrKeyInvalid)
	case in.ExpiresAt != nil && !in.ExpiresAt.After(now):
		return fmt.Errorf("%w: expiresAt must be in the future", ErrKeyInvalid)
	}
	return nil
}

// KeyAdmin is what the admin API needs to manage a tenant's keys, and what the
// auth middleware needs to check one.
type KeyAdmin interface {
	auth.KeyVerifier
	// CreateKey stores a new key and returns it with the key itself, which is
	// not stored and cannot be shown again.
	CreateKey(ctx context.Context, tenant uuid.UUID, in NewAPIKey) (APIKey, string, error)
	// ListKeys returns every key of the tenant, newest first, revoked ones included.
	ListKeys(ctx context.Context, tenant uuid.UUID) ([]APIKey, error)
	// RevokeKey ends a key for good. Revoking a revoked key changes nothing.
	RevokeKey(ctx context.Context, tenant, id uuid.UUID) (APIKey, error)
}

var (
	_ KeyAdmin = (*PostgresStore)(nil)
	_ KeyAdmin = (*MemoryStore)(nil)
)

// newSecret returns 32 random bytes as the key's secret part, and its hash.
func newSecret() (string, []byte, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", nil, fmt.Errorf("users: random: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(b[:])
	sum := sha256.Sum256([]byte(secret))
	return secret, sum[:], nil
}

func formatKey(tenant, id uuid.UUID, secret string) string {
	return auth.APIKeyPrefix + hex.EncodeToString(tenant[:]) + "_" + hex.EncodeToString(id[:]) + "_" + secret
}

// parseKey splits a key into the tenant and id it names and the hash of its
// secret. ok is false for anything that does not have the exact shape.
func parseKey(key string) (tenant, id uuid.UUID, hash []byte, ok bool) {
	m := keyPattern.FindStringSubmatch(key)
	if m == nil {
		return uuid.Nil, uuid.Nil, nil, false
	}
	t, _ := hex.DecodeString(m[1])
	i, _ := hex.DecodeString(m[2])
	copy(tenant[:], t)
	copy(id[:], i)
	sum := sha256.Sum256([]byte(m[3]))
	return tenant, id, sum[:], true
}

// usable reports whether a stored key with these facts authenticates now. The
// hash is compared in constant time, and before anything else is looked at.
func usable(stored, presented []byte, revoked, expires *time.Time, now time.Time) bool {
	if subtle.ConstantTimeCompare(stored, presented) != 1 {
		return false
	}
	return revoked == nil && (expires == nil || expires.After(now))
}

func keyActor(tenant, id uuid.UUID, role string) auth.Actor {
	return auth.Actor{Sub: "apikey:" + id.String(), Tenant: tenant.String(), Role: parseRole(role)}
}

const keyColumns = `id, name, role, created_at, created_by, last_used_at, expires_at, revoked_at`

func scanKey(row pgx.Row) (APIKey, error) {
	var k APIKey
	err := row.Scan(&k.ID, &k.Name, &k.Role, &k.CreatedAt, &k.CreatedBy, &k.LastUsedAt, &k.ExpiresAt, &k.RevokedAt)
	return k, err
}

// VerifyKey implements auth.KeyVerifier.
func (s *PostgresStore) VerifyKey(ctx context.Context, key string) (auth.Actor, error) {
	tenant, id, hash, ok := parseKey(key)
	if !ok {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	var actor auth.Actor
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		var (
			stored           []byte
			role             string
			revoked, expires *time.Time
			lastUsed         *time.Time
			now              time.Time
		)
		err := tx.QueryRow(ctx, `
			select secret_hash, role, revoked_at, expires_at, last_used_at, now()
			from resonans_app.api_keys where id = $1 and tenant_id = $2`, id, tenant).
			Scan(&stored, &role, &revoked, &expires, &lastUsed, &now)
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.ErrInvalidKey
		}
		if err != nil {
			return fmt.Errorf("users: read key: %w", err)
		}
		if !usable(stored, hash, revoked, expires, now) {
			return auth.ErrInvalidKey
		}
		if lastUsed == nil || now.Sub(*lastUsed) > keyUseRefresh {
			if _, err := tx.Exec(ctx, `update resonans_app.api_keys set last_used_at = now() where id = $1 and tenant_id = $2`, id, tenant); err != nil {
				return fmt.Errorf("users: record key use: %w", err)
			}
		}
		actor = keyActor(tenant, id, role)
		return nil
	})
	if err != nil {
		return auth.Actor{}, err
	}
	return actor, nil
}

// CreateKey implements KeyAdmin.
func (s *PostgresStore) CreateKey(ctx context.Context, tenant uuid.UUID, in NewAPIKey) (APIKey, string, error) {
	if err := in.validate(time.Now()); err != nil {
		return APIKey{}, "", err
	}
	secret, hash, err := newSecret()
	if err != nil {
		return APIKey{}, "", err
	}
	var createdBy *uuid.UUID
	if in.CreatedBy != uuid.Nil {
		createdBy = &in.CreatedBy
	}
	var k APIKey
	err = s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		var active int
		if err := tx.QueryRow(ctx, `select count(*) from resonans_app.api_keys where tenant_id = $1 and revoked_at is null`, tenant).Scan(&active); err != nil {
			return fmt.Errorf("users: count keys: %w", err)
		}
		if active >= maxKeysPerTenant {
			return ErrTooManyKeys
		}
		k, err = scanKey(tx.QueryRow(ctx, `
			insert into resonans_app.api_keys (tenant_id, name, role, secret_hash, created_by, expires_at)
			values ($1, $2, $3, $4, $5, $6) returning `+keyColumns,
			tenant, strings.TrimSpace(in.Name), in.Role.String(), hash, createdBy, in.ExpiresAt))
		if err != nil {
			return fmt.Errorf("users: create key: %w", err)
		}
		return nil
	})
	if err != nil {
		return APIKey{}, "", err
	}
	return k, formatKey(tenant, k.ID, secret), nil
}

// ListKeys implements KeyAdmin.
func (s *PostgresStore) ListKeys(ctx context.Context, tenant uuid.UUID) ([]APIKey, error) {
	out := []APIKey{}
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+keyColumns+` from resonans_app.api_keys where tenant_id = $1 order by created_at desc, id`, tenant)
		if err != nil {
			return fmt.Errorf("users: list keys: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			k, err := scanKey(rows)
			if err != nil {
				return fmt.Errorf("users: scan key: %w", err)
			}
			out = append(out, k)
		}
		return rows.Err()
	})
	return out, err
}

// RevokeKey implements KeyAdmin.
func (s *PostgresStore) RevokeKey(ctx context.Context, tenant, id uuid.UUID) (APIKey, error) {
	var k APIKey
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		k, err = scanKey(tx.QueryRow(ctx, `
			update resonans_app.api_keys set revoked_at = coalesce(revoked_at, now())
			where id = $1 and tenant_id = $2 returning `+keyColumns, id, tenant))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrKeyNotFound
		}
		if err != nil {
			return fmt.Errorf("users: revoke key: %w", err)
		}
		return nil
	})
	return k, err
}

// memKeys is the MemoryStore's keys. It lives beside the store's users, under
// its own lock, so the two never wait on each other.
type memKeys struct {
	mu   sync.Mutex
	keys map[uuid.UUID]*memKey
	now  func() time.Time
}

type memKey struct {
	APIKey
	tenant uuid.UUID
	hash   []byte
}

func (m *MemoryStore) keyState() *memKeys {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.apiKeys == nil {
		m.apiKeys = &memKeys{keys: map[uuid.UUID]*memKey{}, now: time.Now}
	}
	return m.apiKeys
}

// VerifyKey implements auth.KeyVerifier.
func (m *MemoryStore) VerifyKey(_ context.Context, key string) (auth.Actor, error) {
	tenant, id, hash, ok := parseKey(key)
	if !ok {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	st := m.keyState()
	st.mu.Lock()
	defer st.mu.Unlock()
	k, found := st.keys[id]
	now := st.now()
	if !found || k.tenant != tenant || !usable(k.hash, hash, k.RevokedAt, k.ExpiresAt, now) {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	if k.LastUsedAt == nil || now.Sub(*k.LastUsedAt) > keyUseRefresh {
		k.LastUsedAt = &now
	}
	return keyActor(tenant, id, k.Role), nil
}

// CreateKey implements KeyAdmin.
func (m *MemoryStore) CreateKey(_ context.Context, tenant uuid.UUID, in NewAPIKey) (APIKey, string, error) {
	st := m.keyState()
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	if err := in.validate(now); err != nil {
		return APIKey{}, "", err
	}
	active := 0
	for _, k := range st.keys {
		if k.tenant == tenant && k.RevokedAt == nil {
			active++
		}
	}
	if active >= maxKeysPerTenant {
		return APIKey{}, "", ErrTooManyKeys
	}
	secret, hash, err := newSecret()
	if err != nil {
		return APIKey{}, "", err
	}
	k := &memKey{tenant: tenant, hash: hash, APIKey: APIKey{
		ID: uuid.New(), Name: strings.TrimSpace(in.Name), Role: in.Role.String(), CreatedAt: now, ExpiresAt: in.ExpiresAt,
	}}
	if in.CreatedBy != uuid.Nil {
		k.CreatedBy = &in.CreatedBy
	}
	st.keys[k.ID] = k
	return k.APIKey, formatKey(tenant, k.ID, secret), nil
}

// ListKeys implements KeyAdmin.
func (m *MemoryStore) ListKeys(_ context.Context, tenant uuid.UUID) ([]APIKey, error) {
	st := m.keyState()
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []APIKey{}
	for _, k := range st.keys {
		if k.tenant == tenant {
			out = append(out, k.APIKey)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return out, nil
}

// RevokeKey implements KeyAdmin.
func (m *MemoryStore) RevokeKey(_ context.Context, tenant, id uuid.UUID) (APIKey, error) {
	st := m.keyState()
	st.mu.Lock()
	defer st.mu.Unlock()
	k, ok := st.keys[id]
	if !ok || k.tenant != tenant {
		return APIKey{}, ErrKeyNotFound
	}
	if k.RevokedAt == nil {
		now := st.now()
		k.RevokedAt = &now
	}
	return k.APIKey, nil
}
