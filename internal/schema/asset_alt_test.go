package schema

import (
	"errors"
	"strings"
	"testing"
)

// The asset field accepts a bare id (as before) or {asset, alt}. post.coverImage
// is a shipped doc-level asset field.
func TestAssetFieldWithAlt(t *testing.T) {
	for _, good := range []string{
		`{"coverImage":"a1"}`,
		`{"coverImage":{"asset":"a1"}}`,
		`{"coverImage":{"asset":"a1","alt":"A red door"}}`,
		`{"coverImage":{"asset":"a1","alt":""}}`,
		`{"coverImage":{"asset":"a1","alt":null}}`,
		`{"coverImage":{"asset":"a1","alt":{"da":"En rod dor","en":"A red door"}}}`,
	} {
		if err := validate(t, "post", good); err != nil {
			t.Errorf("%s rejected: %v", good, err)
		}
	}
	long := strings.Repeat("a", maxAltLength+1)
	for name, bad := range map[string]string{
		"number":              `{"coverImage":5}`,
		"array":               `{"coverImage":["a1"]}`,
		"object no asset":     `{"coverImage":{"alt":"x"}}`,
		"empty asset":         `{"coverImage":{"asset":""}}`,
		"asset not string":    `{"coverImage":{"asset":7}}`,
		"extra key":           `{"coverImage":{"asset":"a1","alt":"x","url":"https://evil.example/x.png"}}`,
		"alt number":          `{"coverImage":{"asset":"a1","alt":5}}`,
		"alt array":           `{"coverImage":{"asset":"a1","alt":["x"]}}`,
		"alt locale number":   `{"coverImage":{"asset":"a1","alt":{"da":5}}}`,
		"alt too long":        `{"coverImage":{"asset":"a1","alt":"` + long + `"}}`,
		"alt locale too long": `{"coverImage":{"asset":"a1","alt":{"da":"` + long + `"}}}`,
	} {
		if err := validate(t, "post", bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	// A reference field is still a string only.
	if err := validate(t, "lesson", `{"body":[{"_type":"quiz","quizRef":{"asset":"x"}}]}`); !errors.Is(err, ErrInvalid) {
		t.Errorf("object accepted for a reference field: %v", err)
	}
}
