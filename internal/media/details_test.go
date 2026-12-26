package media

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/imagevariant"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// deflated is an object stream's text, packed as a PDF writer packs it.
func deflated(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	if _, err := z.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestPageCount(t *testing.T) {
	plain := func(count string) string {
		return "%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
			"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count " + count + " >>\nendobj\n" +
			"trailer\n<< /Root 1 0 R /Size 3 >>\n"
	}
	catalog, tree := "<< /Type /Catalog /Pages 12 0 R >> ", "<< /Type /Pages /Count 12 >>"
	head := fmt.Sprintf("11 0 12 %d ", len(catalog))
	packed := func(first string, body string) string {
		return "%PDF-1.5\n5 0 obj\n<< /Type /ObjStm /N 2 /First " + first + " /Filter /FlateDecode >>\nstream\n" + body +
			"\nendstream\nendobj\n7 0 obj\n<< /Type /XRef /Root 11 0 R >>\nstream\n"
	}
	for name, tc := range map[string]struct {
		pdf  string
		want int // 0 is not known
	}{
		"plain":                       {plain("3"), 3},
		"edited later in the file":    {plain("3") + "2 0 obj\n<< /Type /Pages /Count 5 >>\nendobj\ntrailer << /Root 1 0 R >>", 5},
		"in an object stream":         {packed(fmt.Sprint(len(head)), deflated(t, head+catalog+tree)), 12},
		"a cut object stream":         {packed(fmt.Sprint(len(head)), "x\x9c\x00"), 0},
		"an offset past the end":      {packed("999999", deflated(t, head+catalog+tree)), 0},
		"no count":                    {strings.Replace(plain("3"), "/Count 3", "", 1), 0},
		"zero pages":                  {plain("0"), 0},
		"more pages than can be":      {plain("999999999"), 0},
		"no root":                     {"%PDF-1.4\n%%EOF", 0},
		"a root that is not there":    {"%PDF-1.4\ntrailer << /Root 9 0 R >>", 0},
		"a tree that is not there":    {"1 0 obj << /Pages 2 0 R >> endobj trailer << /Root 1 0 R >>", 0},
		"an object without contents":  {"1 0 obj", 0},
		"a later root is the one":     {"trailer << /Root 9 0 R >>\n" + plain("3") + "/Root", 3},
		"as many objects as are read": {strings.Repeat("9 0 obj ", maxObjects-2) + plain("3"), 3},
		"more objects than are read":  {strings.Repeat("9 0 obj ", maxObjects-1) + plain("3"), 0},
		"a longer list of offsets than is read": {packed(fmt.Sprint(len(head)+maxObjectHead),
			deflated(t, head+strings.Repeat(" ", maxObjectHead)+catalog+tree)), 0},
	} {
		got := pageCount([]byte(tc.pdf))
		if (got == nil) != (tc.want == 0) || got != nil && *got != tc.want {
			t.Errorf("%s: %v, want %d", name, got, tc.want)
		}
	}
}

// A file of objects without an end is read once, not once for each object.
func TestPageCountTakesLinearTime(t *testing.T) {
	for _, object := range []string{"1 0 obj ", "1 0 obj /Type /ObjStm /First 1 "} {
		pdf := []byte("trailer << /Root 1 0 R >>\n" + strings.Repeat(object, 1<<18))
		done := make(chan struct{})
		go func() { pageCount(pdf); close(done) }()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatalf("%q: still reading after 20 seconds", object)
		}
	}
}

func TestUploadRecordsPagesAndContent(t *testing.T) {
	svc, _, _ := newLibrary(t)
	pdf := []byte("%PDF-1.4\n1 0 obj << /Pages 2 0 R >> endobj 2 0 obj << /Count 7 >> endobj trailer << /Root 1 0 R >>")
	a := mustAdd(t, svc, tenantA, "rider.pdf", pdf, nil)
	if a.Pages == nil || *a.Pages != 7 || a.ContentHash != contentHash(pdf) {
		t.Errorf("uploaded = %v pages, hash %q", a.Pages, a.ContentHash)
	}
	one := bytes.Replace(pdf, []byte("/Count 7"), []byte("/Count 1"), 1)
	b, err := svc.Replace(context.Background(), tenantA, a.ID, "rider.pdf", one)
	if err != nil || b.Pages == nil || *b.Pages != 1 || b.ContentHash != contentHash(one) {
		t.Errorf("replaced = %+v, %v", b, err)
	}
}

func TestAltTextPerLanguage(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newLibrary(t)
	a := mustAdd(t, svc, tenantA, "stage.png", pngBytes(t, 2, 2), nil)
	main, english := testfake.Text(0), testfake.Text(1)

	got, err := svc.Update(ctx, tenantA, a.ID, Patch{Alt: &main, AltTexts: map[string]string{"en": " " + english + " ", "de": testfake.Text(2)}})
	if err != nil {
		t.Fatal(err)
	}
	for locale, want := range map[string]string{"da": main, "en": english, "de": testfake.Text(2), "sv": main, "": main} {
		if alt := got.AltFor(locale); alt != want {
			t.Errorf("alt in %q = %q, want %q", locale, alt, want)
		}
	}
	// Another save of one language leaves the rest; "" takes one away.
	got, err = svc.Update(ctx, tenantA, a.ID, Patch{AltTexts: map[string]string{"de": ""}})
	if err != nil || !maps.Equal(got.AltTexts, map[string]string{"en": english}) || got.Alt != main {
		t.Errorf("after taking German away: %q %v, %v", got.Alt, got.AltTexts, err)
	}
	if page, err := svc.List(ctx, tenantA, ListFilter{Query: english}); err != nil || page.Total != 1 {
		t.Errorf("search by the English text: %d, %v", page.Total, err)
	}

	many := map[string]string{}
	for i := range 51 {
		many[fmt.Sprintf("a%c%c", 'a'+i/26, 'a'+i%26)] = english
	}
	for name, in := range map[string]map[string]string{
		"not a language": {"English!": english}, "too long": {"en": strings.Repeat("x", MaxAltLen+1)}, "too many": many,
	} {
		if _, err := svc.Update(ctx, tenantA, a.ID, Patch{AltTexts: in}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

func TestDecorativeImage(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newLibrary(t)
	yes, no, text := true, false, testfake.Text(0)
	img := mustAdd(t, svc, tenantA, "line.png", pngBytes(t, 2, 2), nil)
	if img.Described() {
		t.Error("a new image without alt text counts as described")
	}
	got, err := svc.Update(ctx, tenantA, img.ID, Patch{Alt: &text, AltTexts: map[string]string{"en": text}, Decorative: &yes})
	if err != nil || !got.Described() || got.AltFor("da") != "" || got.AltFor("en") != "" || got.Alt != text {
		t.Errorf("decorative = %+v, %v", got, err)
	}
	if got, err = svc.Update(ctx, tenantA, img.ID, Patch{Decorative: &no}); err != nil || got.AltFor("en") != text {
		t.Errorf("mark taken off = %+v, %v", got, err)
	}
	pdf := mustAdd(t, svc, tenantA, "rider.pdf", []byte("%PDF-1.4 x"), nil)
	if _, err := svc.Update(ctx, tenantA, pdf.ID, Patch{Decorative: &yes}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a decorative PDF: %v, want ErrInvalid", err)
	}
}

func TestDuplicateIsFoundByContentInTheProjectOnly(t *testing.T) {
	ctx := context.Background()
	svc, store, _ := newLibrary(t)
	data := pngBytes(t, 3, 3)
	first := mustAdd(t, svc, tenantA, "stage.png", data, nil)
	again := func(tenant uuid.UUID, name string, data []byte) (Asset, error) {
		return svc.Add(ctx, tenant, UploadInput{Filename: name, Data: data, RefuseDuplicate: true})
	}
	refused := func(name string, err error, want uuid.UUID) {
		t.Helper()
		var dup *DuplicateError
		if !errors.As(err, &dup) || dup.Asset.ID != want {
			t.Errorf("%s: %v, want the file %s", name, err, want)
		}
	}
	_, err := again(tenantA, "another-name.png", data)
	refused("same content, another name", err, first.ID)
	if _, err := again(tenantA, "stage.png", pngBytes(t, 4, 4)); err != nil {
		t.Errorf("same name, other content: %v", err)
	}
	if _, err := again(tenantB, "stage.png", data); err != nil {
		t.Errorf("the file of another project: %v", err)
	}
	mustAdd(t, svc, tenantA, "stage.png", data, nil) // without the check it is stored

	// A file from before hashes were kept is compared by its bytes, and its
	// hash is recorded then.
	old := mustAdd(t, svc, tenantA, "old.png", pngBytes(t, 5, 5), nil)
	none := ""
	if err := store.SetFacts(ctx, old, Facts{Hash: &none}); err != nil {
		t.Fatal(err)
	}
	other := pngBytes(t, 5, 5)
	other[len(other)-1] ^= 1 // as long, but another file
	if _, err := again(tenantA, "old.png", other); err != nil {
		t.Errorf("same length, other content: %v", err)
	}
	if err := store.SetFacts(ctx, old, Facts{Hash: &none}); err != nil {
		t.Fatal(err)
	}
	_, err = again(tenantA, "new.png", pngBytes(t, 5, 5))
	refused("a file without a hash", err, old.ID)
	if a, _ := store.Get(ctx, tenantA, old.ID); a.ContentHash != contentHash(pngBytes(t, 5, 5)) {
		t.Errorf("recorded hash = %q", a.ContentHash)
	}

	// A file in the bin is no longer in the library.
	if _, err := svc.Delete(ctx, tenantA, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := again(tenantA, "new.png", pngBytes(t, 5, 5)); err != nil {
		t.Errorf("a file in the bin: %v", err)
	}
}

// brokenStore fails to write records. wrote makes it fail after writing, as a
// lost answer does; blind makes it fail to say what it holds.
type brokenStore struct {
	*MemoryStore
	wrote, blind bool
}

var errRecord = errors.New("database down")

func (s *brokenStore) Create(ctx context.Context, tenant uuid.UUID, a Asset) (Asset, error) {
	if s.wrote {
		if _, err := s.MemoryStore.Create(ctx, tenant, a); err != nil {
			return Asset{}, err
		}
	}
	return Asset{}, errRecord
}

func (s *brokenStore) SetContent(context.Context, uuid.UUID, uuid.UUID, Content) (Asset, error) {
	return Asset{}, errRecord
}

func (s *brokenStore) LiveKey(ctx context.Context, key string) (bool, error) {
	if s.blind {
		return false, errRecord
	}
	return s.MemoryStore.LiveKey(ctx, key)
}

// patientBackend deletes only for a caller who is still there.
type patientBackend struct{ *MemoryBackend }

func (b *patientBackend) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return b.MemoryBackend.Delete(ctx, key)
}

func TestAFailedRecordLeavesNoBytes(t *testing.T) {
	for name, tc := range map[string]struct {
		wrote, blind bool
		left         int
	}{
		"not written":               {false, false, 0},
		"written, the answer lost":  {true, false, 1},
		"not known: bytes are kept": {false, true, 1},
	} {
		backend := &patientBackend{NewMemoryBackend()}
		store := &brokenStore{MemoryStore: NewMemoryStore(), wrote: tc.wrote, blind: tc.blind}
		svc := NewService(store, backend, NewURLBuilder("https://cdn.test"))
		// The person has left: the cleaning up still runs.
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := svc.Add(ctx, tenantA, UploadInput{Filename: "stage.png", Data: pngBytes(t, 2, 2)}); !errors.Is(err, errRecord) {
			t.Fatalf("%s: %v", name, err)
		}
		if got := len(backend.objects); got != tc.left {
			t.Errorf("%s: %d stored files, want %d", name, got, tc.left)
		}
	}
}

func TestAFailedReplaceKeepsTheOldBytesOnly(t *testing.T) {
	ctx := context.Background()
	backend, store := NewMemoryBackend(), NewMemoryStore()
	a := mustAdd(t, NewService(store, backend, NewURLBuilder("https://cdn.test")), tenantA, "stage.png", pngBytes(t, 2, 2), nil)
	svc := NewService(&brokenStore{MemoryStore: store}, backend, NewURLBuilder("https://cdn.test"))
	if _, err := svc.Replace(ctx, tenantA, a.ID, "stage.png", pngBytes(t, 3, 3)); !errors.Is(err, errRecord) {
		t.Fatalf("replace: %v", err)
	}
	if _, ok := backend.objects[a.StorageKey]; !ok || len(backend.objects) != 1 {
		t.Errorf("stored files after a failed replace: %d, the old one there: %v", len(backend.objects), ok)
	}
}

func TestFailedVersionsAreFlaggedUntilReplaced(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"broken":   {imagevariant.ErrNotImage, true},
		"too busy": {imagevariant.ErrBusy, false},
	} {
		var log bytes.Buffer
		s := warmServer(t, &warmTransform{fail: 100, err: tc.err}, nil, &log)
		var mu sync.Mutex
		var told []uuid.UUID
		WithWarmFailed(func(_ context.Context, a Asset) { mu.Lock(); told = append(told, a.ID); mu.Unlock() })(s)
		a := warmAsset(800)
		if err := s.WarmNow(ctx, a); !errors.Is(err, tc.err) {
			t.Fatalf("%s: %v", name, err)
		}
		if flagged := len(told) == 1 && told[0] == a.ID; flagged != tc.want {
			t.Errorf("%s: told %v, want a flag: %v", name, told, tc.want)
		}
	}

	svc, store, _ := newLibrary(t)
	a := mustAdd(t, svc, tenantA, "stage.png", pngBytes(t, 2, 2), nil)
	failed := true
	if err := store.SetFacts(ctx, a, Facts{VariantsFailed: &failed}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, tenantA, a.ID); !got.VariantsFailed || !got.UpdatedAt.Equal(a.UpdatedAt) {
		t.Errorf("flagged = %+v", got)
	}
	b, err := svc.Replace(ctx, tenantA, a.ID, "stage.png", pngBytes(t, 3, 3))
	if err != nil || b.VariantsFailed {
		t.Errorf("after a replace: %v, %v", b.VariantsFailed, err)
	}
	// The verdict on the old bytes comes too late.
	if err := store.SetFacts(ctx, a, Facts{VariantsFailed: &failed}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a flag for replaced bytes: %v", err)
	}
}
