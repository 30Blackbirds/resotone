package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	"github.com/google/uuid"
)

// An upload can ask to be refused when the project already has the same file
// (US-R273). Files are compared by content, never by name, and within the
// project only.

// DuplicateError refuses an upload of a file the project's library has.
type DuplicateError struct{ Asset Asset }

func (e *DuplicateError) Error() string { return "media: the library has this file already" }

// maxCandidates is how many files one upload is compared with at most.
const maxCandidates = 10

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// duplicateOf finds a live file of the project with the same content. A file
// from before hashes were kept is read and hashed the first time a file of its
// size is uploaded; where the backend cannot read bytes back it is passed over.
func (s *Service) duplicateOf(ctx context.Context, tenantID uuid.UUID, c Content) (Asset, bool, error) {
	found, err := s.store.SameContent(ctx, tenantID, c.Hash, c.SizeBytes, maxCandidates)
	if err != nil {
		return Asset{}, false, err
	}
	for _, a := range found {
		if a.ContentHash == "" {
			a.ContentHash = s.hashStored(ctx, a)
		}
		if a.ContentHash == c.Hash {
			return a, true, nil
		}
	}
	return Asset{}, false, nil
}

// hashStored reads a stored file and records its hash; "" when it cannot.
func (s *Service) hashStored(ctx context.Context, a Asset) string {
	server, ok := s.backend.(ByteServer)
	if !ok {
		return ""
	}
	f, _, err := server.Open(a.StorageKey)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	hash := hex.EncodeToString(h.Sum(nil))
	if err := s.store.SetFacts(ctx, a, Facts{Hash: &hash}); err != nil && !errors.Is(err, ErrNotFound) {
		s.log.WarnContext(ctx, "media_hash_unrecorded", "tenant", a.TenantID.String(), "asset", a.ID.String(), "err", err)
	}
	return hash
}
