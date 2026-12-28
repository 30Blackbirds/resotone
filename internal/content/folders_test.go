package content

import (
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	if got := Slugify("Café  — déjà vu"); got != "cafe-deja-vu" {
		t.Errorf("Slugify = %q", got)
	}
	if got := Slugify(strings.Repeat("a", 250)); len(got) != 200 {
		t.Errorf("long slug = %d chars", len(got))
	}
}
