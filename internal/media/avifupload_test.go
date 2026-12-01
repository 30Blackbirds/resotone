package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"strings"
	"testing"

	"github.com/gen2brain/avif"
)

func avifBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	var b bytes.Buffer
	if err := avif.Encode(&b, img, avif.Options{Quality: 60, Speed: 10}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A still AVIF is recognized from its bytes, stored as image/avif with its
// size, and a variant can be made from it.
func TestUploadAcceptsAStillAVIF(t *testing.T) {
	data := avifBytes(t, 400, 300)
	b := NewMemoryBackend()
	svc := NewService(NewMemoryStore(), b, NewURLBuilder("https://cdn.test"))
	a, err := svc.Upload(context.Background(), tenantA, "photo.bin", "application/octet-stream", data)
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if a.Mime != "image/avif" || a.Kind != KindImage || !strings.HasSuffix(a.StorageKey, ".avif") {
		t.Errorf("asset = %+v", a)
	}
	if a.Width == nil || *a.Width != 400 || a.Height == nil || *a.Height != 300 {
		t.Errorf("size = %v x %v, want 400 x 300", a.Width, a.Height)
	}

	h, _ := handlerWith(b)
	if rec := get(h, AssetPath+a.StorageKey); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/avif" || !bytes.Equal(rec.Body.Bytes(), data) {
		t.Fatalf("original: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	rec := get(h, AssetPath+a.StorageKey+"?w=160&fm=png")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("variant of an AVIF: %d %s %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	cfg, _, err := image.DecodeConfig(rec.Body)
	if err != nil || cfg.Width != 160 || cfg.Height != 120 {
		t.Errorf("variant = %+v, %v; want 160 x 120", cfg, err)
	}
}

// Only a still image counts: an image sequence, and other ISO BMFF files
// such as HEIC, stay refused.
func TestUploadRefusesOtherISOBMFF(t *testing.T) {
	still := avifBytes(t, 8, 8)
	for name, brand := range map[string]string{"AVIF sequence": "avis", "HEIC": "heic", "MP4": "isom"} {
		data := append([]byte(nil), still...)
		copy(data[8:12], brand)
		if _, _, err := DetectType(data); !errors.Is(err, ErrUnsupportedType) {
			t.Errorf("%s: err = %v, want ErrUnsupportedType", name, err)
		}
	}
	if _, _, err := DetectType([]byte("\x00\x00\x00\x18ftypavi")); !errors.Is(err, ErrUnsupportedType) {
		t.Errorf("a cut-off header: err = %v", err)
	}
}

// A portrait photo stored landscape, with EXIF orientation 6, is recorded at
// its displayed size, which is what its variants and the srcset hint use.
func TestUploadRecordsTheDisplayedSizeOfATurnedJPEG(t *testing.T) {
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 400, 300)), nil); err != nil {
		t.Fatal(err)
	}
	// An EXIF APP1 segment with one tag, orientation = 6, after the SOI marker.
	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01" +
		"\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	data := append(append(append([]byte(nil), jpg.Bytes()[:2]...), exif...), jpg.Bytes()[2:]...)

	svc := NewService(NewMemoryStore(), NewMemoryBackend(), NewURLBuilder("https://cdn.test"))
	a, err := svc.Upload(context.Background(), tenantA, "portrait.jpg", "image/jpeg", data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Width == nil || *a.Width != 300 || a.Height == nil || *a.Height != 400 {
		t.Errorf("recorded %v x %v, want the displayed 300 x 400", a.Width, a.Height)
	}
}
