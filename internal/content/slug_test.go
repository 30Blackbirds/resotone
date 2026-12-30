package content

import (
	"errors"
	"strings"
	"testing"
)

func TestValidSlug(t *testing.T) {
	for _, s := range []string{"a", "organisk-kemi", "musikeren-er-kunden", "q1", "2026-plan", "releases/midnat-havn", "a/b-c/d/e", strings.Repeat("a", 200), "snake_case", "_draft", "æble", "crème-brûlée/smørrebrød", "日本語", strings.Repeat("æ", 200)} {
		if !ValidSlug(s) {
			t.Errorf("ValidSlug(%q) = false, want true", s)
		}
	}
	for _, s := range []string{
		"", "/evil.example", `\evil.example`, "//evil", "evil.example", "UPPER", "a--b", "-a", "a-",
		"ÆBLE", "cafe\u0301", "a b", "a\u200bb", "a½", "\u0301a", "/a/b", "a/b/", "a//b", `a\b`, "a/../b", "a/-b", "a-/b", "a/", "/", strings.Repeat("a", 100) + "/" + strings.Repeat("a", 100), "a?b", "a#b", "a%2Fb", "a\tb", strings.Repeat("a", 201),
	} {
		if ValidSlug(s) {
			t.Errorf("ValidSlug(%q) = true, want false", s)
		}
	}
}

// US-R310: what a project that did not ask for other letters may use.
func TestPlainSlug(t *testing.T) {
	for s, want := range map[string]bool{"a": true, "organisk-kemi": true, "snake_case/q1": true, "æble": false, "a/é": false, "a--b": false, "": false} {
		if PlainSlug(s) != want {
			t.Errorf("PlainSlug(%q) = %v", s, !want)
		}
	}
}

// Cutting a slug never cuts a letter in two.
func TestSlugCandidatesKeepLettersWhole(t *testing.T) {
	for _, c := range SlugCandidates("mad/" + strings.Repeat("ø", 300)) {
		if !ValidSlug(c) {
			t.Fatalf("candidate %q is not a slug", c)
		}
	}
}

func TestCreateInputRejectsInvalidSlug(t *testing.T) {
	in := CreateInput{Type: "page", Slug: "/evil.example", Title: "T"}
	if err := in.Validate(); !errors.Is(err, ErrInvalidSlug) || !errors.Is(err, ErrInvalid) {
		t.Fatalf("Validate() = %v, want ErrInvalidSlug (wrapping ErrInvalid)", err)
	}
}
