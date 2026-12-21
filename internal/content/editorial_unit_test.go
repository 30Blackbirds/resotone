package content

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestDraftInputValidate(t *testing.T) {
	empty, bad := "", "Not A Slug"
	body := json.RawMessage(`{`)
	for name, in := range map[string]DraftInput{
		"empty title":  {Title: &empty},
		"invalid slug": {Slug: &bad},
		"broken body":  {Body: &body},
	} {
		if err := in.Validate(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := (DraftInput{}).Validate(); err != nil {
		t.Errorf("nothing to save: %v", err)
	}
}

func TestHistoryPageLimit(t *testing.T) {
	for in, want := range map[int]int{0: DefaultHistoryLimit, -1: DefaultHistoryLimit, 5: 5, 1000: MaxHistoryLimit} {
		if got := (HistoryPage{Limit: in}).limit(); got != want {
			t.Errorf("limit(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestEditorialErrorsReadAsTheirSentinels(t *testing.T) {
	var slug error = &SlugTakenError{By: slugHolder{Title: "Home"}}
	if slug.Error() != ErrSlugConflict.Error() || !errors.Is(slug, ErrSlugConflict) {
		t.Errorf("slug taken = %q", slug)
	}
	var ver error = &VersionConflictError{Version: 3, Editor: "a"}
	if ver.Error() != ErrVersionConflict.Error() || !errors.Is(ver, ErrVersionConflict) {
		t.Errorf("version conflict = %q", ver)
	}
}
