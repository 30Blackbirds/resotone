package webhooks

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const testKey = "0123456789abcdef0123456789abcdef-not-a-real-key"

func newService(t *testing.T) *Service {
	t.Helper()
	sealer, err := NewSealer(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(NewMemoryStore(), sealer)
}

func ptr[T any](v T) *T { return &v }

func validInput() Input {
	return Input{Name: "Site rebuild", URL: "https://hooks.example.org/build", Events: []string{EventPublished}}
}

func TestCreateStoresDefaultsAndNormalizes(t *testing.T) {
	s := newService(t)
	tenant := uuid.New()
	in := validInput()
	in.Events = []string{EventDeleted, EventPublished, EventDeleted}
	in.ContentTypes = []string{"post", "page", "post"}
	got, err := s.Create(context.Background(), tenant, in)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || got.BodyMode != BodyJSON || !got.HasSecret || got.HeaderName != "" {
		t.Errorf("defaults = %+v; want enabled, json, signed, no header", got)
	}
	if strings.Join(got.Events, ",") != "published,deleted" {
		t.Errorf("events = %v; want one order, no duplicates", got.Events)
	}
	if strings.Join(got.ContentTypes, ",") != "page,post" {
		t.Errorf("contentTypes = %v; want sorted, no duplicates", got.ContentTypes)
	}
	if got.CreatedAt.IsZero() || got.ID == uuid.Nil {
		t.Errorf("id/createdAt not set: %+v", got)
	}
}

func TestInvalidInputIsRefusedAndNothingIsStored(t *testing.T) {
	long := strings.Repeat("x", 5000)
	cases := map[string]func(*Input){
		"no name":                 func(in *Input) { in.Name = "  " },
		"long name":               func(in *Input) { in.Name = long },
		"no url":                  func(in *Input) { in.URL = "" },
		"http url":                func(in *Input) { in.URL = "http://hooks.example.org/x" },
		"other scheme":            func(in *Input) { in.URL = "ftp://hooks.example.org/x" },
		"relative url":            func(in *Input) { in.URL = "/build" },
		"no host":                 func(in *Input) { in.URL = "https:///build" },
		"opaque":                  func(in *Input) { in.URL = "https:hooks.example.org" },
		"credentials in url":      func(in *Input) { in.URL = "https://user:pw@hooks.example.org/x" },
		"username in url":         func(in *Input) { in.URL = "https://user@hooks.example.org/x" },
		"fragment":                func(in *Input) { in.URL = "https://hooks.example.org/x#frag" },
		"empty fragment":          func(in *Input) { in.URL = "https://hooks.example.org/x#" },
		"space in url":            func(in *Input) { in.URL = " https://hooks.example.org/x" },
		"newline in url":          func(in *Input) { in.URL = "https://hooks.example.org/x\nHost: other" },
		"long url":                func(in *Input) { in.URL = "https://hooks.example.org/" + long },
		"unparsable url":          func(in *Input) { in.URL = "https://hooks.example.org/%zz" },
		"no events":               func(in *Input) { in.Events = nil },
		"unknown event":           func(in *Input) { in.Events = []string{"published", "saved"} },
		"unknown content type":    func(in *Input) { in.ContentTypes = []string{"nope"} },
		"empty content type":      func(in *Input) { in.ContentTypes = []string{""} },
		"too many content types":  func(in *Input) { in.ContentTypes = make([]string, 51) },
		"unknown body mode":       func(in *Input) { in.BodyMode = "xml" },
		"short secret":            func(in *Input) { in.Secret = ptr("short") },
		"long secret":             func(in *Input) { in.Secret = ptr(long) },
		"header value, no name":   func(in *Input) { in.HeaderValue = ptr("token") },
		"header name, no value":   func(in *Input) { in.HeaderName = "Authorization" },
		"header name with colon":  func(in *Input) { in.HeaderName = "X-A: b"; in.HeaderValue = ptr("v") },
		"header name with space":  func(in *Input) { in.HeaderName = "X A"; in.HeaderValue = ptr("v") },
		"long header name":        func(in *Input) { in.HeaderName = strings.Repeat("a", 65); in.HeaderValue = ptr("v") },
		"reserved header host":    func(in *Input) { in.HeaderName = "Host"; in.HeaderValue = ptr("v") },
		"reserved content-length": func(in *Input) { in.HeaderName = "content-LENGTH"; in.HeaderValue = ptr("1") },
		"reserved sender prefix":  func(in *Input) { in.HeaderName = "X-Resotone-Signature"; in.HeaderValue = ptr("v") },
		"reserved idempotency":    func(in *Input) { in.HeaderName = "Idempotency-Key"; in.HeaderValue = ptr("v") },
		"empty header value":      func(in *Input) { in.HeaderName = "X-Token"; in.HeaderValue = ptr("") },
		"header value newline":    func(in *Input) { in.HeaderName = "X-Token"; in.HeaderValue = ptr("a\r\nX-Other: b") },
		"header value non-ascii":  func(in *Input) { in.HeaderName = "X-Token"; in.HeaderValue = ptr("tøken") },
		"header value padded":     func(in *Input) { in.HeaderName = "X-Token"; in.HeaderValue = ptr(" token") },
		"long header value":       func(in *Input) { in.HeaderName = "X-Token"; in.HeaderValue = ptr(long) },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			s := newService(t)
			s.KnownType = func(_ context.Context, _ uuid.UUID, n string) bool { return n == "post" }
			tenant := uuid.New()
			in := validInput()
			breakIt(&in)
			_, err := s.Create(context.Background(), tenant, in)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v; want ErrInvalid", err)
			}
			if list, _ := s.List(context.Background(), tenant); len(list) != 0 {
				t.Fatalf("a refused create stored %d targets", len(list))
			}
		})
	}
	// Positive control: the unbroken input is accepted by the same service.
	s := newService(t)
	if _, err := s.Create(context.Background(), uuid.New(), validInput()); err != nil {
		t.Fatalf("control: %v", err)
	}
}

func TestBodyModes(t *testing.T) {
	for _, mode := range []string{"", BodyJSON, BodyEmpty, BodyGitHubDispatch} {
		s := newService(t)
		in := validInput()
		in.BodyMode = mode
		got, err := s.Create(context.Background(), uuid.New(), in)
		want := mode
		if want == "" {
			want = BodyJSON
		}
		if err != nil || got.BodyMode != want {
			t.Errorf("bodyMode %q: %q, %v", mode, got.BodyMode, err)
		}
	}
}

func TestSendTestWithoutAQueue(t *testing.T) {
	s := newService(t)
	tenant := uuid.New()
	target, _ := s.Create(context.Background(), tenant, validInput())
	if _, err := s.SendTest(context.Background(), tenant, target.ID, "u"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("= %v; want an error that is not ErrNotFound", err)
	}
}

func TestAcceptedURLs(t *testing.T) {
	for _, u := range []string{
		"https://api.vercel.example/v1/integrations/deploy/prj_x/abc",
		"https://hooks.example.org:8443/a?b=c&d=e",
		"https://[2606:4700:4700::1111]/hook",
		"https://1.1.1.1/hook",
	} {
		if err := ValidateURL(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}

func TestSecretsAreSealedHintedAndNeverSerialized(t *testing.T) {
	s := newService(t)
	tenant := uuid.New()
	const secret, token = "whsec-AAAABBBBCCCCDDDD-wxyz", "Bearer ghp_aaaaaaaaaaaaaaaaaaaa1234"
	in := validInput()
	in.Secret, in.HeaderName, in.HeaderValue = ptr(secret), "Authorization", ptr(token)
	got, err := s.Create(context.Background(), tenant, in)
	if err != nil {
		t.Fatal(err)
	}
	if !got.HasSecret || got.SecretHint != "…wxyz" || got.HeaderHint != "…1234" || got.HeaderName != "Authorization" {
		t.Errorf("hints = %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{secret, token, "ghp_", "Sealed", "sealed"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("JSON holds %q: %s", leak, raw)
		}
	}
	if strings.Contains(string(got.SecretSealed), secret) || strings.Contains(string(got.HeaderSealed), token) {
		t.Fatal("stored value is readable")
	}
	if v, err := s.Secret(got.Target); err != nil || v != secret {
		t.Errorf("Secret = %q, %v", v, err)
	}
	if v, err := s.HeaderValue(got.Target); err != nil || v != token {
		t.Errorf("HeaderValue = %q, %v", v, err)
	}
}

func TestShortValuesGetNoHint(t *testing.T) {
	if h := hint("0123456789abcde"); h != "" {
		t.Errorf("15 characters gave hint %q", h)
	}
	if h := hint("0123456789abcdef"); h != "…cdef" {
		t.Errorf("16 characters gave hint %q", h)
	}
}

func TestUpdateKeepsReplacesAndRemovesSecrets(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	tenant := uuid.New()
	in := validInput()
	in.Secret, in.HeaderName, in.HeaderValue = ptr("first-secret-0123456789"), "X-Token", ptr("first-token-0123456789")
	created, err := s.Create(ctx, tenant, in)
	if err != nil {
		t.Fatal(err)
	}

	// Left out: both stay, and other fields change.
	keep := validInput()
	keep.Name, keep.HeaderName, keep.Enabled = "Renamed", "x-token", ptr(false)
	kept, err := s.Update(ctx, tenant, created.ID, keep)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Secret(kept); v != "first-secret-0123456789" {
		t.Errorf("secret after an update that left it out = %q", v)
	}
	if v, _ := s.HeaderValue(kept); v != "first-token-0123456789" || kept.HeaderName != "x-token" {
		t.Errorf("header after an update that left the value out = %q %q", kept.HeaderName, v)
	}
	if kept.Name != "Renamed" || kept.Enabled || !kept.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("update = %+v", kept)
	}

	// A new header name without a value must not carry the old value along.
	renamed := keep
	renamed.HeaderName = "X-Other"
	if _, err := s.Update(ctx, tenant, created.ID, renamed); !errors.Is(err, ErrInvalid) {
		t.Fatalf("renaming the header without a value = %v; want ErrInvalid", err)
	}

	// Replaced.
	replace := keep
	replace.Secret, replace.HeaderValue = ptr("second-secret-0123456789"), ptr("second-token-0123456789")
	replaced, err := s.Update(ctx, tenant, created.ID, replace)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Secret(replaced); v != "second-secret-0123456789" {
		t.Errorf("replaced secret = %q", v)
	}
	if v, _ := s.HeaderValue(replaced); v != "second-token-0123456789" {
		t.Errorf("replaced header = %q", v)
	}

	// Removed: "" for the secret, no header name for the header.
	remove := validInput()
	remove.Secret = ptr("")
	removed, err := s.Update(ctx, tenant, created.ID, remove)
	if err != nil {
		t.Fatal(err)
	}
	if removed.HasSecret || removed.SecretHint != "" || len(removed.SecretSealed) != 0 ||
		removed.HeaderName != "" || removed.HeaderHint != "" || len(removed.HeaderSealed) != 0 {
		t.Errorf("after removing = %+v", removed)
	}
	if removed.Enabled {
		t.Errorf("enabled changed on an update that left it out")
	}
}

func TestWithoutAKeyASecretIsRefusedButATargetWithoutOneWorks(t *testing.T) {
	ctx := context.Background()
	s := NewService(NewMemoryStore(), nil)
	tenant := uuid.New()
	if s.CanStoreSecrets() {
		t.Fatal("CanStoreSecrets without a key")
	}
	in := validInput()
	in.Secret = ptr("a-secret-0123456789abc")
	if _, err := s.Create(ctx, tenant, in); !errors.Is(err, ErrNoKey) {
		t.Fatalf("secret without a key = %v; want ErrNoKey", err)
	}
	in = validInput()
	in.HeaderName, in.HeaderValue = "X-Token", ptr("v")
	if _, err := s.Create(ctx, tenant, in); !errors.Is(err, ErrNoKey) {
		t.Fatalf("header without a key = %v; want ErrNoKey", err)
	}
	if list, _ := s.List(ctx, tenant); len(list) != 0 {
		t.Fatalf("a refused create stored %d targets", len(list))
	}
	// JSON is always signed, so it needs the key too.
	if _, err := s.Create(ctx, tenant, validInput()); !errors.Is(err, ErrNoKey) {
		t.Fatalf("signed JSON without a key = %v; want ErrNoKey", err)
	}
	in = validInput()
	in.BodyMode = BodyEmpty
	if _, err := s.Create(ctx, tenant, in); err != nil {
		t.Fatalf("target without secrets: %v", err)
	}
	// A row sealed earlier cannot be opened once the key is gone.
	if _, err := s.Secret(Target{SecretSealed: []byte{1, 2, 3}}); !errors.Is(err, ErrNoKey) {
		t.Fatalf("opening without a key = %v", err)
	}
}

func TestSealedValueOpensOnlyForItsOwnRowFieldAndKey(t *testing.T) {
	a, err := NewSealer(testKey)
	if err != nil {
		t.Fatal(err)
	}
	tenant, target := uuid.New(), uuid.New()
	sealed := a.Seal(tenant, target, fieldSecret, "the-value")
	if got, err := a.Open(tenant, target, fieldSecret, sealed); err != nil || got != "the-value" {
		t.Fatalf("control: %q, %v", got, err)
	}
	again := a.Seal(tenant, target, fieldSecret, "the-value")
	if string(again) == string(sealed) {
		t.Error("two seals of one value are identical: the nonce is not random")
	}
	other, _ := NewSealer(testKey + "x")
	flipped := append([]byte(nil), sealed...)
	flipped[len(flipped)-1] ^= 1
	wrongVersion := append([]byte{9}, sealed[1:]...)
	for name, open := range map[string]func() (string, error){
		"other tenant": func() (string, error) { return a.Open(uuid.New(), target, fieldSecret, sealed) },
		"other target": func() (string, error) { return a.Open(tenant, uuid.New(), fieldSecret, sealed) },
		"other field":  func() (string, error) { return a.Open(tenant, target, fieldHeader, sealed) },
		"other key":    func() (string, error) { return other.Open(tenant, target, fieldSecret, sealed) },
		"changed byte": func() (string, error) { return a.Open(tenant, target, fieldSecret, flipped) },
		"version":      func() (string, error) { return a.Open(tenant, target, fieldSecret, wrongVersion) },
		"truncated":    func() (string, error) { return a.Open(tenant, target, fieldSecret, sealed[:5]) },
		"empty":        func() (string, error) { return a.Open(tenant, target, fieldSecret, nil) },
	} {
		if got, err := open(); !errors.Is(err, ErrSealed) || got != "" {
			t.Errorf("%s: %q, %v; want ErrSealed", name, got, err)
		}
	}
	if _, err := NewSealer(strings.Repeat("k", MinKeyLen-1)); err == nil {
		t.Error("a 31-character key was accepted")
	}
}

// A value stored by an earlier release opens: the sealed format did not move.
func TestAValueSealedByAnEarlierReleaseOpens(t *testing.T) {
	s, err := NewSealer(strings.Repeat("k", MinKeyLen))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := hex.DecodeString("01e71795fdbd916f4019a9fac22410a3e00bef765699990d1b1814a3b5cd8e2e74bf8c672efa")
	if err != nil {
		t.Fatal(err)
	}
	tenant, target := uuid.MustParse("6f1d2a3e-0000-4000-8000-000000000001"), uuid.MustParse("6f1d2a3e-0000-4000-8000-000000000002")
	if got, err := s.Open(tenant, target, fieldSecret, stored); err != nil || got != "the-value" {
		t.Errorf("opened %q, %v", got, err)
	}
}

func TestStoreIsScopedToTheTenant(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	a, b := uuid.New(), uuid.New()
	mine, err := s.Create(ctx, a, validInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, b, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant Get = %v", err)
	}
	if _, err := s.Update(ctx, b, mine.ID, validInput()); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant Update = %v", err)
	}
	if err := s.Delete(ctx, b, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant Delete = %v", err)
	}
	if list, _ := s.List(ctx, b); len(list) != 0 {
		t.Errorf("other tenant lists %d", len(list))
	}
	// Control: the owner can do all of it.
	if _, err := s.Get(ctx, a, mine.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, a, mine.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, a, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete = %v", err)
	}
	if err := s.Delete(ctx, a, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete = %v", err)
	}
}

func TestTargetLimitIsPerTenant(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	a, b := uuid.New(), uuid.New()
	for i := range MaxTargets {
		if _, err := s.Create(ctx, a, validInput()); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	if _, err := s.Create(ctx, a, validInput()); !errors.Is(err, ErrTooMany) {
		t.Fatalf("create past the limit = %v", err)
	}
	if _, err := s.Create(ctx, b, validInput()); err != nil {
		t.Fatalf("another tenant at zero: %v", err)
	}
	list, _ := s.List(ctx, a)
	if len(list) != MaxTargets {
		t.Fatalf("listed %d", len(list))
	}
	for i := 1; i < len(list); i++ {
		if list[i].CreatedAt.Before(list[i-1].CreatedAt) {
			t.Fatal("list is not oldest first")
		}
	}
}

func TestMemoryStoreDoesNotShareSlices(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	tenant := uuid.New()
	created, _ := s.Create(ctx, tenant, validInput())
	created.Events[0] = "changed"
	got, _ := s.Get(ctx, tenant, created.ID)
	if got.Events[0] != EventPublished {
		t.Errorf("a caller changed the stored target: %v", got.Events)
	}
}

func TestWants(t *testing.T) {
	base := Target{Enabled: true, Events: []string{EventPublished, EventDeleted}}
	typed := base
	typed.ContentTypes = []string{"post"}
	off := base
	off.Enabled = false
	cases := []struct {
		name  string
		t     Target
		event string
		typ   string
		want  bool
	}{
		{"event asked for", base, EventPublished, "page", true},
		{"event not asked for", base, EventUnpublished, "page", false},
		{"type asked for", typed, EventDeleted, "post", true},
		{"type not asked for", typed, EventDeleted, "page", false},
		{"disabled", off, EventPublished, "page", false},
	}
	for _, c := range cases {
		if got := c.t.Wants(c.event, c.typ); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestStatusSaysWhetherTheLastCallWorked(t *testing.T) {
	code := 502
	for state, worked := range map[string]bool{StateSucceeded: true, StateFailed: false, StatePending: false} {
		target := Target{Name: "Site", BodyMode: BodyEmpty, Enabled: true, LastCall: &LastCall{State: state, Status: &code, Error: "the receiver's words"}}
		if got := target.Status(); got.LastCall == nil || got.LastCall.Succeeded != worked || !got.CanRun {
			t.Errorf("%s = %+v", state, got)
		}
	}
	if got := (&Target{}).Status(); got.LastCall != nil {
		t.Errorf("never called = %+v", got)
	}
}
