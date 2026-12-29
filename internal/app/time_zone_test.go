package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The server as it runs reads the time zone the setting's route writes: for the
// rules of a page, and for a default value when a component is saved.
func TestRunHoldsDatesAgainstTheProjectsDay(t *testing.T) {
	base, _ := devEnv(t)
	stop := start(t, context.Background(), base)
	defer func() { _ = stop() }()
	tenant := uuid.NewString()
	send := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Dev-Tenant", tenant)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}
	code, out := send(http.MethodPost, "/api/v1/components", `{"name":"gig","kind":"content_type"}`)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %s", code, out)
	}
	_, rest, _ := strings.Cut(out, `"id":"`)
	fields := "/api/v1/components/" + rest[:36] + "/fields"
	const at = `"2026-12-31T23:30:00Z"`
	doors := `{"name":"doors","type":"date","includeTime":true,"earliest":"2027-01-01","default":` + at + `}`
	if code, out := send(http.MethodPost, fields, doors); code != http.StatusUnprocessableEntity {
		t.Errorf("in UTC the default is the day before: %d %s", code, out)
	}
	if code, out := send(http.MethodPut, "/api/v1/settings/time-zone", `{"timeZone":"Europe/Copenhagen"}`); code != http.StatusOK {
		t.Fatalf("set the time zone = %d %s", code, out)
	}
	if code, out := send(http.MethodPost, fields, doors); code >= 300 {
		t.Errorf("in Copenhagen it is new year's day: %d %s", code, out)
	}
	if code, out := send(http.MethodPost, "/api/v1/problems", `{"type":"gig","body":{"doors":`+at+`}}`); code != http.StatusOK || !strings.Contains(out, `"problems":[]`) {
		t.Errorf("the page = %d %s, want no problems", code, out)
	}
}
