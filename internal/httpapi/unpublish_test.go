package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func statusOf(t *testing.T, h http.Handler, tenant, id string) string {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/api/v1/documents/"+id, tenant, nil)
	var d struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d.Status
}

// Unpublish takes a document off the content route and leaves a draft; the
// other answers are the same as the routes next to it.
func TestUnpublish(t *testing.T) {
	h := testRouter(t)
	id := createDoc(t, h, tenantA, "down")
	if rec := do(t, h, http.MethodPost, "/api/v1/documents/"+id+"/publish", tenantA, nil); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/content/page/down", tenantA, nil); rec.Code != http.StatusOK {
		t.Fatalf("control: the published document is not served: %d", rec.Code)
	}

	// Another tenant cannot take it down, and it stays published.
	if rec := do(t, h, http.MethodPost, "/api/v1/documents/"+id+"/unpublish", tenantB, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other tenant: %d, want 404", rec.Code)
	}
	if got := statusOf(t, h, tenantA, id); got != "published" {
		t.Fatalf("after another tenant's attempt the status is %s", got)
	}

	rec := do(t, h, http.MethodPost, "/api/v1/documents/"+id+"/unpublish", tenantA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unpublish: %d %s", rec.Code, rec.Body)
	}
	if got := statusOf(t, h, tenantA, id); got != "draft" {
		t.Fatalf("status after unpublish = %s", got)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/content/page/down", tenantA, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("an unpublished document is still served: %d", rec.Code)
	}

	for name, c := range map[string]struct {
		id   string
		want int
	}{
		"not a uuid": {"nope", http.StatusBadRequest},
		"unknown":    {uuid.NewString(), http.StatusNotFound},
	} {
		if rec := do(t, h, http.MethodPost, "/api/v1/documents/"+c.id+"/unpublish", tenantA, nil); rec.Code != c.want {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.want)
		}
	}

	if rec := do(t, h, http.MethodDelete, "/api/v1/documents/"+id, tenantA, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/documents/"+id+"/unpublish", tenantA, nil); rec.Code != http.StatusConflict {
		t.Fatalf("binned document: %d, want 409", rec.Code)
	}
}
