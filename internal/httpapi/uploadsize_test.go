package httpapi

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/30blackbirds/resotone/internal/media"
)

// The cap is on the file, not on the request around it: a file of exactly
// 25 MiB is stored, and one byte more, or a body far past the cap, is answered
// 413 with a message that names the limit.
func TestUploadSizeLimitIsOnTheFile(t *testing.T) {
	h := testRouter(t)
	pdf := func(n int) []byte {
		b := bytes.Repeat([]byte{' '}, n)
		copy(b, "%PDF-1.4\n")
		return b
	}
	if rec := uploadAsset(t, h, tenantA, "exact.pdf", "application/pdf", pdf(media.MaxBytesUnchosen)); rec.Code != http.StatusCreated {
		t.Fatalf("a file of exactly 25 MiB = %d %s, want 201", rec.Code, rec.Body)
	}
	for name, n := range map[string]int{
		"one byte over":          media.MaxBytesUnchosen + 1,
		"past the request slack": media.MaxBytesUnchosen + uploadFormSlack + 1,
	} {
		rec := uploadAsset(t, h, tenantA, "big.pdf", "application/pdf", pdf(n))
		if m := decodeMap(t, rec); rec.Code != http.StatusRequestEntityTooLarge || m["error"] != "the file is larger than 25 MiB" {
			t.Errorf("%s: %d %v, want 413 naming 25 MiB", name, rec.Code, m)
		}
	}
}
