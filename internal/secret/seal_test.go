package secret

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestASealedValueOpensOnlyForItsOwnContextPurposeAndKey(t *testing.T) {
	key := strings.Repeat("k", MinKeyLen)
	sealer := func(key, purpose string) *Sealer {
		t.Helper()
		s, err := NewSealer(key, purpose)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := sealer(key, "one")
	sealed := a.Seal("row 1", "the-value")
	if got, err := a.Open("row 1", sealed); err != nil || got != "the-value" {
		t.Fatalf("control: %q, %v", got, err)
	}
	if bytes.Contains(sealed, []byte("the-value")) {
		t.Error("the sealed value holds the plain one")
	}
	if bytes.Equal(a.Seal("row 1", "the-value"), sealed) {
		t.Error("two seals of one value are identical: the nonce is not random")
	}
	flipped := bytes.Clone(sealed)
	flipped[len(flipped)-1] ^= 1
	for name, open := range map[string]func() (string, error){
		"other context": func() (string, error) { return a.Open("row 2", sealed) },
		"other purpose": func() (string, error) { return sealer(key, "two").Open("row 1", sealed) },
		"other key":     func() (string, error) { return sealer(key+"x", "one").Open("row 1", sealed) },
		"changed byte":  func() (string, error) { return a.Open("row 1", flipped) },
		"other version": func() (string, error) { return a.Open("row 1", append([]byte{9}, sealed[1:]...)) },
		"truncated":     func() (string, error) { return a.Open("row 1", sealed[:5]) },
		"empty":         func() (string, error) { return a.Open("row 1", nil) },
	} {
		if got, err := open(); !errors.Is(err, ErrSealed) || got != "" {
			t.Errorf("%s: %q, %v; want ErrSealed", name, got, err)
		}
	}
	if _, err := NewSealer(key[1:], "one"); err == nil {
		t.Error("a key that is one character short was accepted")
	}
}
