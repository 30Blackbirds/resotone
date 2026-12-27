package users

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

var (
	// ErrNotFound: no such user in this tenant. Another tenant's user is the same
	// answer, on purpose: row level security hides it, so the two are the same fact.
	ErrNotFound = errors.New("users: no such user")
	// ErrLastAdmin: the change would leave the tenant without an active admin, and
	// with nobody able to assign roles again.
	ErrLastAdmin = errors.New("users: this is the tenant's last active admin")
	// ErrErased: the user's data was erased; there is nothing left to change.
	ErrErased = errors.New("users: this user's data has been erased")
)

// User is one user as an admin of the same tenant sees them.
type User struct {
	ID          uuid.UUID  `json:"id"`
	Issuer      string     `json:"issuer"`
	Sub         string     `json:"sub"`
	DisplayName string     `json:"displayName"`
	Email       string     `json:"email,omitempty"`
	Status      string     `json:"status"`
	Role        string     `json:"role"` // "none" when no role has been assigned
	CreatedAt   time.Time  `json:"createdAt"`
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
	ErasedAt    *time.Time `json:"erasedAt,omitempty"`
}

// Admin is what the admin API needs. Every method is scoped to one tenant and
// reaches no row of another.
type Admin interface {
	List(ctx context.Context, tenant uuid.UUID) ([]User, error)
	// Get returns one user; it is also the export of that user's data.
	Get(ctx context.Context, tenant, id uuid.UUID) (User, error)
	SetRole(ctx context.Context, tenant, id uuid.UUID, role auth.Role) error
	SetDisabled(ctx context.Context, tenant, id uuid.UUID, disabled bool) error
	// Erase pseudonymises the user: issuer/sub/name/email are replaced, the role
	// is removed and the user is disabled for good. The row stays so references
	// to it keep resolving. Idempotent.
	Erase(ctx context.Context, tenant, id uuid.UUID) error
}
