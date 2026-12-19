package secret

import (
	"bytes"
	"testing"
)

func TestNew(t *testing.T) {
	a, ha := New()
	b, _ := New()
	if a == b {
		t.Fatal("two tokens are equal")
	}
	if !WellFormed(a) || !bytes.Equal(ha, Hash(a)) || !bytes.Equal(Hash(a), Hash(" "+a+"\n")) {
		t.Errorf("token %q does not check out", a)
	}
	for _, bad := range []string{"", "short", a + "x", a[:42] + "!"} {
		if WellFormed(bad) {
			t.Errorf("WellFormed(%q) = true", bad)
		}
	}
}
