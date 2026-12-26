package webhooks

import (
	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/secret"
)

// MinKeyLen is the shortest RESONANS_WEBHOOK_KEY accepted.
const MinKeyLen = secret.MinKeyLen

// The two sealed fields. The name is bound into the ciphertext.
const (
	fieldSecret = "secret"
	fieldHeader = "header"
)

// ErrSealed is a stored value that does not open.
var ErrSealed = secret.ErrSealed

// Sealer encrypts the write-only values with a key derived from the operator's
// RESONANS_WEBHOOK_KEY. The tenant, target and field are authenticated with
// every value, so a sealed value copied to another row or another column does
// not open there.
type Sealer struct{ s *secret.Sealer }

// NewSealer derives the key. A short key is refused rather than stretched.
func NewSealer(key string) (*Sealer, error) {
	s, err := secret.NewSealer(key, "resotone webhook secrets v1")
	if err != nil {
		return nil, err
	}
	return &Sealer{s: s}, nil
}

func place(tenant, target uuid.UUID, field string) string {
	return tenant.String() + "|" + target.String() + "|" + field
}

// Seal encrypts value for one field of one target.
func (s *Sealer) Seal(tenant, target uuid.UUID, field, value string) []byte {
	return s.s.Seal(place(tenant, target, field), value)
}

// Open decrypts a value sealed for exactly this field of this target.
func (s *Sealer) Open(tenant, target uuid.UUID, field string, sealed []byte) (string, error) {
	return s.s.Open(place(tenant, target, field), sealed)
}
