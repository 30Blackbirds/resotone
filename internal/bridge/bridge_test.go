package bridge

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesScript(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type = %q", ct)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff")
	}
	if !strings.Contains(rec.Body.String(), "global.ResonansBridge") {
		t.Error("body is not the bridge script")
	}
}

func TestHandlerRejectsWrites(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

// The security model rests on two lines; a refactor that drops either must fail.
func TestScriptKeepsOriginChecks(t *testing.T) {
	s := string(script)
	for _, must := range []string{
		"e.source !== global.parent || e.origin !== studioOrigin",
		"global.parent.postMessage(msg, studioOrigin)",
	} {
		if strings.Count(s, must) != 1 {
			t.Errorf("script must contain exactly one %q", must)
		}
	}
	// Exactly one postMessage call site, so no second one can post to '*'.
	if n := strings.Count(s, ".postMessage("); n != 1 {
		t.Errorf("postMessage call sites = %d, want 1", n)
	}
}

func TestHandlerV2ServesTheV2Script(t *testing.T) {
	rec := httptest.NewRecorder()
	HandlerV2().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, PathV2, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "global.ResotoneBridge") {
		t.Fatalf("v2 = %d, body is not the v2 script", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "global.ResonansBridge") {
		t.Error("v2 served the v1 script")
	}
}

// v2 keeps v1's security lines, and adds no other way to post or to write HTML.
func TestScriptV2KeepsOriginChecks(t *testing.T) {
	s := string(scriptV2)
	for _, must := range []string{
		"e.source !== global.parent || e.origin !== studioOrigin",
		"global.parent.postMessage(msg, studioOrigin)",
		"'plaintext-only'",
	} {
		if strings.Count(s, must) != 1 {
			t.Errorf("v2 must contain exactly one %q", must)
		}
	}
	if n := strings.Count(s, ".postMessage("); n != 1 {
		t.Errorf("postMessage call sites = %d, want 1", n)
	}
	for _, never := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval("} {
		if strings.Contains(s, never) {
			t.Errorf("v2 must not use %s", never)
		}
	}
}
