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
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
)

// An API key is  <prefix><tenant>_<key id>_<secret>:
//
//	prefix           rsk_ for scripts and agents, which hold a role in the
//	                 editor API; rk_pub_ and rk_prv_ for read-only keys to the
//	                 delivery API (auth.DeliveryAccess)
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
	// DefaultMaxKeys bounds the keys a tenant holds that are not revoked,
	// where the operator sets nothing else (RESONANS_MAX_KEYS_PER_PROJECT).
	DefaultMaxKeys = 100
	maxKeyNameLen  = 100
	// keyUseRefresh is how stale last_used_at may get before a request writes
	// it again, so that reads through a key do not all become writes.
	keyUseRefresh = 5 * time.Minute
)

var (
	// ErrKeyNotFound: no such key in this tenant (another tenant's is the same answer).
	ErrKeyNotFound = errors.New("users: no such API key")
	// ErrKeyInvalid: the request to create a key cannot be honored as given.
	ErrKeyInvalid = errors.New("users: invalid API key request")
	// ErrTooManyKeys: the tenant holds the most keys it can; revoke one first.
	ErrTooManyKeys = errors.New("users: too many API keys")
	// ErrKeyNameTaken: a live delivery key of the tenant has the name.
	ErrKeyNameTaken = errors.New("users: a key with this name already exists")
)

// tooManyKeys is ErrTooManyKeys with the limit in words an administrator reads.
func tooManyKeys(most int) error {
	return fmt.Errorf("%w: a project can hold at most %d API keys, a limit set for this installation; revoke one first", ErrTooManyKeys, most)
}

var keyPattern = regexp.MustCompile(`^(rsk_|rk_pub_|rk_prv_)([0-9a-f]{32})_([0-9a-f]{32})_([A-Za-z0-9_-]{43})$`)

// APIKey is one key as an administrator of its tenant sees it. It never holds
// the key itself.
type APIKey struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Role is what a key for scripts and agents may do; Access is what a
	// delivery key may read. A key has one of the two.
	Role   string              `json:"role,omitempty"`
	Access auth.DeliveryAccess `json:"access,omitempty"`
	// Masked is the key's prefix and last four characters, to tell keys apart.
	// Empty for a key stored without them.
	Masked     string     `json:"masked,omitempty"`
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

// NewAPIKey is what an administrator chooses for a new key: a role, or an
// access for a delivery key.
type NewAPIKey struct {
	Name      string
	Role      auth.Role
	Access    auth.DeliveryAccess
	ExpiresAt *time.Time
	CreatedBy uuid.UUID // the zero value records no creator
}

// validate reports why in cannot become a key, wrapped in ErrKeyInvalid.
func (in NewAPIKey) validate(now time.Time) error {
	name := strings.TrimSpace(in.Name)
	switch {
	case name == "" || len([]rune(name)) > maxKeyNameLen:
		return fmt.Errorf("%w: name must be 1-%d characters", ErrKeyInvalid, maxKeyNameLen)
	case in.Access != "" && !in.Access.Valid():
		return fmt.Errorf("%w: access must be published or preview", ErrKeyInvalid)
	case in.Access != "" && in.Role != auth.RoleNone:
		return fmt.Errorf("%w: a key has an access or a role, not both", ErrKeyInvalid)
	case in.Access == "" && in.Role != auth.RoleViewer && in.Role != auth.RoleEditor && in.Role != auth.RolePublisher:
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
	auth.DeliveryKeyVerifier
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

func formatKey(access auth.DeliveryAccess, tenant, id uuid.UUID, secret string) string {
	return access.KeyPrefix() + hex.EncodeToString(tenant[:]) + "_" + hex.EncodeToString(id[:]) + "_" + secret
}

// keyHint is the part of the secret a list may show.
func keyHint(secret string) string { return secret[len(secret)-4:] }

func maskedKey(access auth.DeliveryAccess, hint string) string {
	if hint == "" {
		return ""
	}
	return access.KeyPrefix() + "••••" + hint
}

// presentedKey is what a key says about itself: the kind, tenant and id it
// names and the hash of its secret.
type presentedKey struct {
	prefix     string
	tenant, id uuid.UUID
	hash       []byte
}

// parseKey splits a key. ok is false for anything that does not have the exact
// shape.
func parseKey(key string) (p presentedKey, ok bool) {
	m := keyPattern.FindStringSubmatch(key)
	if m == nil {
		return presentedKey{}, false
	}
	p.prefix = m[1]
	t, _ := hex.DecodeString(m[2])
	i, _ := hex.DecodeString(m[3])
	copy(p.tenant[:], t)
	copy(p.id[:], i)
	sum := sha256.Sum256([]byte(m[4]))
	p.hash = sum[:]
	return p, true
}

// forDelivery reports whether p is a key to the delivery API; the others are
// for scripts and agents.
func (p presentedKey) forDelivery() bool { return p.prefix != auth.APIKeyPrefix }

// storedKey is what a store holds about a key that decides whether it
// authenticates, and as what.
type storedKey struct {
	hash             []byte
	role             string
	access           auth.DeliveryAccess
	owner            *uuid.UUID
	revoked, expires *time.Time
	lastUsed         *time.Time
}

// refusal is why p does not authenticate as the key stored as k now, or nil.
// The hash is compared in constant time, and before anything else is looked
// at. A key whose prefix is not the one it was made with is unknown.
func (k storedKey) refusal(p presentedKey, now time.Time) error {
	switch {
	case subtle.ConstantTimeCompare(k.hash, p.hash) != 1 || k.access.KeyPrefix() != p.prefix:
		return auth.ErrInvalidKey
	case k.revoked != nil:
		return auth.ErrKeyRevoked
	case k.expires != nil && !k.expires.After(now):
		return auth.ErrKeyExpired
	}
	return nil
}

// useIsStale reports whether last_used_at should be written again.
func (k storedKey) useIsStale(now time.Time) bool {
	return k.lastUsed == nil || now.Sub(*k.lastUsed) > keyUseRefresh
}

// actor is who the key stands for: its tenant, and its role or its access.
func (k storedKey) actor(p presentedKey) auth.Actor {
	a := auth.Actor{Sub: auth.APIKeySub(p.id), Tenant: p.tenant.String(), Role: parseRole(k.role), Delivery: k.access}
	if k.owner != nil {
		a.KeyOwner = *k.owner
	}
	return a
}

const keyColumns = `id, name, role, coalesce(access, ''), coalesce(key_hint, ''), created_at, created_by, last_used_at, expires_at, revoked_at`

func scanKey(row pgx.Row) (APIKey, error) {
	var k APIKey
	var hint string
	err := row.Scan(&k.ID, &k.Name, &k.Role, &k.Access, &hint, &k.CreatedAt, &k.CreatedBy, &k.LastUsedAt, &k.ExpiresAt, &k.RevokedAt)
	k.Masked = maskedKey(k.Access, hint)
	if k.Access != "" {
		k.Role = "" // stored as 'none'
	}
	return k, err
}

// VerifyKey implements auth.KeyVerifier.
func (s *PostgresStore) VerifyKey(ctx context.Context, key string) (auth.Actor, error) {
	return s.verifyKey(ctx, key, false)
}

// VerifyDeliveryKey implements auth.DeliveryKeyVerifier.
func (s *PostgresStore) VerifyDeliveryKey(ctx context.Context, key string) (auth.Actor, error) {
	return s.verifyKey(ctx, key, true)
}

func (s *PostgresStore) verifyKey(ctx context.Context, key string, delivery bool) (auth.Actor, error) {
	p, ok := parseKey(key)
	if !ok || p.forDelivery() != delivery {
		return auth.Actor{}, auth.ErrKeyMalformed
	}
	var actor auth.Actor
	err := s.inTenantTx(ctx, p.tenant, func(tx pgx.Tx) error {
		var k storedKey
		var now time.Time
		err := tx.QueryRow(ctx, `
			select secret_hash, role, coalesce(access, ''), created_by, revoked_at, expires_at, last_used_at, now()
			from resonans_app.api_keys where id = $1 and tenant_id = $2`, p.id, p.tenant).
			Scan(&k.hash, &k.role, &k.access, &k.owner, &k.revoked, &k.expires, &k.lastUsed, &now)
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.ErrInvalidKey
		}
		if err != nil {
			return fmt.Errorf("users: read key: %w", err)
		}
		if err := k.refusal(p, now); err != nil {
			return err
		}
		if k.useIsStale(now) {
			if _, err := tx.Exec(ctx, `update resonans_app.api_keys set last_used_at = now() where id = $1 and tenant_id = $2`, p.id, p.tenant); err != nil {
				return fmt.Errorf("users: record key use: %w", err)
			}
		}
		actor = k.actor(p)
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
		if active >= s.MaxKeys {
			return tooManyKeys(s.MaxKeys)
		}
		k, err = scanKey(tx.QueryRow(ctx, `
			insert into resonans_app.api_keys (tenant_id, name, role, access, secret_hash, key_hint, created_by, expires_at)
			values ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8) returning `+keyColumns,
			tenant, strings.TrimSpace(in.Name), in.Role.String(), string(in.Access), hash, keyHint(secret), createdBy, in.ExpiresAt))
		var taken *pgconn.PgError
		if errors.As(err, &taken) && taken.ConstraintName == "api_keys_delivery_name_idx" {
			return ErrKeyNameTaken
		}
		if err != nil {
			return fmt.Errorf("users: create key: %w", err)
		}
		return activity.Record(ctx, tx, keyEntry(activity.APIKeyCreated, tenant, k))
	})
	if err != nil {
		return APIKey{}, "", err
	}
	return k, formatKey(in.Access, tenant, k.ID, secret), nil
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
			update resonans_app.api_keys set revoked_at = now()
			where id = $1 and tenant_id = $2 and revoked_at is null returning `+keyColumns, id, tenant))
		if err == nil {
			return activity.Record(ctx, tx, keyEntry(activity.APIKeyRevoked, tenant, k))
		}
		if errors.Is(err, pgx.ErrNoRows) {
			// Revoked before, which stays as it is, or not there.
			k, err = scanKey(tx.QueryRow(ctx, `select `+keyColumns+` from resonans_app.api_keys where id = $1 and tenant_id = $2`, id, tenant))
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrKeyNotFound
			}
		}
		if err != nil {
			return fmt.Errorf("users: revoke key: %w", err)
		}
		return nil
	})
	return k, err
}

// keyEntry is about a key by the name it was given, with nothing of the key.
func keyEntry(a activity.Named[activity.None], tenant uuid.UUID, k APIKey) activity.Entry {
	return a.In(tenant, k.ID, k.Name, activity.None{})
}

// SetActivity makes the in-memory store write its keys' entries to log. Call it
// before the store is used; nil writes none.
func (m *MemoryStore) SetActivity(log *activity.MemoryStore) { m.log = log }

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

func (k *memKey) stored() storedKey {
	return storedKey{hash: k.hash, role: k.Role, access: k.Access, owner: k.CreatedBy, revoked: k.RevokedAt, expires: k.ExpiresAt, lastUsed: k.LastUsedAt}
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
	return m.verifyKey(key, false)
}

// VerifyDeliveryKey implements auth.DeliveryKeyVerifier.
func (m *MemoryStore) VerifyDeliveryKey(_ context.Context, key string) (auth.Actor, error) {
	return m.verifyKey(key, true)
}

func (m *MemoryStore) verifyKey(key string, delivery bool) (auth.Actor, error) {
	p, ok := parseKey(key)
	if !ok || p.forDelivery() != delivery {
		return auth.Actor{}, auth.ErrKeyMalformed
	}
	st := m.keyState()
	st.mu.Lock()
	defer st.mu.Unlock()
	found, ok := st.keys[p.id]
	if !ok || found.tenant != p.tenant {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	k, now := found.stored(), st.now()
	if err := k.refusal(p, now); err != nil {
		return auth.Actor{}, err
	}
	if k.useIsStale(now) {
		found.LastUsedAt = &now
	}
	return k.actor(p), nil
}

// CreateKey implements KeyAdmin.
func (m *MemoryStore) CreateKey(ctx context.Context, tenant uuid.UUID, in NewAPIKey) (APIKey, string, error) {
	st := m.keyState()
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	if err := in.validate(now); err != nil {
		return APIKey{}, "", err
	}
	name := strings.TrimSpace(in.Name)
	active := 0
	for _, k := range st.keys {
		if k.tenant != tenant || k.RevokedAt != nil {
			continue
		}
		active++
		if in.Access != "" && k.Access != "" && strings.EqualFold(k.Name, name) {
			return APIKey{}, "", ErrKeyNameTaken
		}
	}
	if active >= m.MaxKeys {
		return APIKey{}, "", tooManyKeys(m.MaxKeys)
	}
	secret, hash, err := newSecret()
	if err != nil {
		return APIKey{}, "", err
	}
	k := &memKey{tenant: tenant, hash: hash, APIKey: APIKey{
		ID: uuid.New(), Name: name, Access: in.Access, Masked: maskedKey(in.Access, keyHint(secret)), CreatedAt: now, ExpiresAt: in.ExpiresAt,
	}}
	if in.Access == "" {
		k.Role = in.Role.String()
	}
	if in.CreatedBy != uuid.Nil {
		k.CreatedBy = &in.CreatedBy
	}
	st.keys[k.ID] = k
	m.log.Record(ctx, keyEntry(activity.APIKeyCreated, tenant, k.APIKey))
	return k.APIKey, formatKey(in.Access, tenant, k.ID, secret), nil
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
func (m *MemoryStore) RevokeKey(ctx context.Context, tenant, id uuid.UUID) (APIKey, error) {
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
		m.log.Record(ctx, keyEntry(activity.APIKeyRevoked, tenant, k.APIKey))
	}
	return k.APIKey, nil
}
