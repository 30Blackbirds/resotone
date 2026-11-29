package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/30blackbirds/resotone/internal/content"
)

func quizOptions(t *testing.T, d content.Document) []map[string]any {
	t.Helper()
	var body struct {
		Options []map[string]any `json:"options"`
	}
	if err := json.Unmarshal(d.Body, &body); err != nil {
		t.Fatal(err)
	}
	return body.Options
}

// Create and update both validate then sanitize, so keys are assigned, kept on
// update, and bad keys are refused, through the real editor API (quiz.options
// is the shipped array of objects).
func TestArrayItemKeysThroughTheEditorAPI(t *testing.T) {
	h := testRouter(t)
	body := func(opts ...map[string]any) map[string]any {
		arr := make([]any, len(opts))
		for i, o := range opts {
			arr[i] = o
		}
		return map[string]any{"question": map[string]any{"da": "Q"}, "type": "single", "options": arr}
	}
	rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{
		"type": "quiz", "slug": "q1", "title": "Q1",
		"body": body(
			map[string]any{"id": "a", "label": map[string]any{"da": "A"}},
			map[string]any{"id": "b", "label": map[string]any{"da": "B"}},
		),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var created content.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	opts := quizOptions(t, created)
	ka, _ := opts[0]["_key"].(string)
	kb, _ := opts[1]["_key"].(string)
	if ka == "" || kb == "" || ka == kb {
		t.Fatalf("keys not assigned on create: %v", opts)
	}

	// Update with the options reordered and keys sent back: keys stay.
	rec = do(t, h, http.MethodPut, "/api/v1/documents/"+created.ID.String(), tenantA, map[string]any{
		"body": body(
			map[string]any{"_key": kb, "id": "b", "label": map[string]any{"da": "B"}},
			map[string]any{"_key": ka, "id": "a", "label": map[string]any{"da": "A2"}},
			map[string]any{"id": "c", "label": map[string]any{"da": "C"}},
		),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("update = %d %s", rec.Code, rec.Body)
	}
	var updated content.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	got := quizOptions(t, updated)
	if got[0]["_key"] != kb || got[1]["_key"] != ka {
		t.Fatalf("keys not preserved on update: %v", got)
	}
	if kc, _ := got[2]["_key"].(string); kc == "" || kc == ka || kc == kb {
		t.Fatalf("new item key wrong: %v", got[2])
	}

	// A duplicate key is a 400, and the stored document is unchanged.
	rec = do(t, h, http.MethodPut, "/api/v1/documents/"+created.ID.String(), tenantA, map[string]any{
		"body": body(
			map[string]any{"_key": "dup", "id": "a", "label": map[string]any{"da": "A"}},
			map[string]any{"_key": "dup", "id": "b", "label": map[string]any{"da": "B"}},
		),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate key update = %d, want 400", rec.Code)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/documents/"+created.ID.String(), tenantA, nil)
	var after content.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &after)
	if a := quizOptions(t, after); len(a) != 3 || a[0]["_key"] != kb {
		t.Fatalf("stored doc changed by a rejected write: %v", a)
	}
}
