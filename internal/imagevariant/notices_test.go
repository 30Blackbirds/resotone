package imagevariant

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// THIRD_PARTY_NOTICES carries the license texts of the image pipeline's
// dependencies, and the container image ships it. A version bump in go.mod
// that leaves the file describing the old version is the drift this catches;
// the C library versions inside the modules are read from each module's
// lib/Makefile by whoever bumps them, which this test cannot see.
func TestThirdPartyNoticesFollowGoMod(t *testing.T) {
	gomod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	notices, err := os.ReadFile("../../THIRD_PARTY_NOTICES")
	if err != nil {
		t.Fatal(err)
	}
	for _, mod := range []string{
		"golang.org/x/image",
		"github.com/gen2brain/webp",
		"github.com/gen2brain/avif",
		"github.com/tetratelabs/wazero",
	} {
		m := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(mod) + `\s+(v\S+)`).FindSubmatch(gomod)
		if m == nil {
			t.Errorf("%s is not in go.mod: this list is out of date", mod)
			continue
		}
		want := mod + " " + string(m[1])
		if !strings.Contains(string(notices), want) {
			t.Errorf("THIRD_PARTY_NOTICES does not name %q", want)
		}
	}

	docker, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(docker), "COPY THIRD_PARTY_NOTICES /app/THIRD_PARTY_NOTICES") {
		t.Error("the Dockerfile does not copy THIRD_PARTY_NOTICES into the image")
	}
}
