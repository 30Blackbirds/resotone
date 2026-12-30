package httpapi

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// US-R221: the earliest and latest day of a date with a time are days on the
// project's clock, wherever the rules are checked: while typing, on the draft,
// at a publish, at its planned time, and when a live page is changed directly.
// Without a time zone they are days in UTC, as before.
func TestTheRangeOfADateIsInTheProjectsTimeZone(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "Gig", schema.KindContentType, map[string]any{"name": "doors", "type": "date", "includeTime": true, "earliest": "2027-01-01", "latest": "2027-12-31"})
	scheduled := ScheduleCheck(Deps{Store: e.docs, Schemas: e.regs, Media: e.media, Settings: e.conf})
	setZone := func(name string) {
		t.Helper()
		wantStatus(t, do(t, e.h, http.MethodPut, zonePath, tenantA, map[string]any{"timeZone": name}), http.StatusOK, "set the time zone")
	}
	for i, c := range []struct {
		zone, at, want string
	}{
		{"", "2027-01-01T00:00:00Z", ""},
		{"", "2026-12-31T23:30:00Z", "doors earliest"},
		{"Europe/Copenhagen", "2026-12-31T23:30:00Z", ""},
		{"Europe/Copenhagen", "2026-12-31T22:30:00Z", "doors earliest"},
		{"Europe/Copenhagen", "2027-12-31T23:30:00Z", "doors latest"},
		{"America/New_York", "2028-01-01T04:30:00Z", ""},
	} {
		body := map[string]any{"doors": c.at}
		slug := string(rune('a' + i))
		// A page that is live with a value that is fine on every clock.
		setZone("")
		live := e.createDoc(t, "Gig", "live-"+slug, map[string]any{"doors": "2027-06-01T12:00:00Z"})
		publish := func(id uuid.UUID) int {
			return do(t, e.h, http.MethodPost, "/api/v1/documents/"+id.String()+"/publish", tenantA, map[string]any{}).Code
		}
		if got := publish(live.ID); got != http.StatusOK {
			t.Fatalf("publish = %d", got)
		}
		d := e.createDoc(t, "Gig", "draft-"+slug, body)

		setZone(c.zone)
		name := c.at + " in " + c.zone
		if got := rulesOf(e.unsavedProblems(t, tenantA, "Gig", body)); got != c.want {
			t.Errorf("%s: while typing %q, want %q", name, got, c.want)
		}
		if got := rulesOf(e.problems(t, d.ID)); got != c.want {
			t.Errorf("%s: the draft %q, want %q", name, got, c.want)
		}
		if err := scheduled(t.Context(), uuid.MustParse(tenantA), content.EditorDocument{Type: "Gig", Body: d.Body}); (err == nil) != (c.want == "") {
			t.Errorf("%s: at its planned time: %v", name, err)
		}
		status := http.StatusOK
		if c.want != "" {
			status = http.StatusUnprocessableEntity
		}
		if got := publish(d.ID); got != status {
			t.Errorf("%s: publish = %d, want %d", name, got, status)
		}
		if got := do(t, e.h, http.MethodPut, "/api/v1/documents/"+live.ID.String(), tenantA, map[string]any{"body": body}).Code; got != status {
			t.Errorf("%s: a direct change of a live page = %d, want %d", name, got, status)
		}
	}
}

// US-R231: an API caller who takes away a used choice is told how many use it,
// and one who sends the confirmation back is not stopped. Which are used can be
// read first, by whoever may read the component.
func TestRemovingAUsedChoiceThroughTheAPI(t *testing.T) {
	e := newCompEnv(t)
	c := e.createComp(t, "album", schema.KindContentType, map[string]any{"name": "format", "type": "enum", "options": []string{"lp", "tape"}, "optionNames": map[string]any{"tape": map[string]any{"en": "Cassette tape"}}})
	e.createDoc(t, "album", "a", map[string]any{"format": "tape"})
	path := "/api/v1/components/" + c.ID.String()

	rec := do(t, e.h, http.MethodGet, path+"/fields/format/choices", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "choices in use")
	if got := rec.Body.String(); got != `{"choices":[{"value":"tape","documents":1,"live":0}]}`+"\n" {
		t.Errorf("in use = %s", got)
	}
	wantStatus(t, do(t, e.h, http.MethodGet, path+"/fields/nope/choices", tenantA, nil), http.StatusNotFound, "no such field")
	wantStatus(t, do(t, e.h, http.MethodGet, path+"/fields/format/choices", tenantB, nil), http.StatusNotFound, "another project")

	field := map[string]any{"name": "format", "type": "enum", "options": []string{"lp"}}
	save := func(want int, what string) map[string]any {
		t.Helper()
		rec := do(t, e.h, http.MethodPut, path, tenantA, map[string]any{"version": c.Version, "fields": []any{field}})
		wantStatus(t, rec, want, what)
		return decodeInto[map[string]any](t, rec)
	}
	told := save(http.StatusConflict, "unconfirmed")
	fields, _ := told["removed"].([]any)
	if told["code"] != "confirm_removed" || told["error"] == "" || len(fields) != 1 {
		t.Fatalf("answer = %v", told)
	}
	field["confirmRemoved"] = fields[0].(map[string]any)["confirm"]
	save(http.StatusOK, "confirmed")
	d := e.createDoc(t, "album", "b", map[string]any{"format": "tape"})
	if got := rulesOf(e.problems(t, d.ID)); got != "format choice" {
		t.Errorf("problems = %q, want the choice", got)
	}
}
