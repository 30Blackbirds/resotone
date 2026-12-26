package main

import (
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// The help text describes the product, not who made it (US-R384 AC-8, US-R385 AC-5).
func TestHelpTextIsNeutral(t *testing.T) {
	var out strings.Builder
	usage(&out)
	if !strings.Contains(out.String(), "resotone seed") {
		t.Fatalf("the help text lists no commands: %q", out.String())
	}
	if found := testfake.NotNeutral(out.String()); found != nil {
		t.Errorf("the help text names %q", found)
	}
}
