package media

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/webp"

	"github.com/gen2brain/avif"
)

func intp(n int) *int { return &n }

func TestSrcSetOffersTheLadderUpToTheSource(t *testing.T) {
	u := NewURLBuilder("https://cms.example/_assets/", WithVariantHints())
	a := Asset{StorageKey: "t/k-photo.jpg", Mime: "image/jpeg", Width: intp(2000), Height: intp(1000)}
	set, ok := u.SrcSet(a)
	if !ok {
		t.Fatal("no hint for a wide JPEG")
	}
	base := "https://cms.example/_assets/t/k-photo.jpg"
	wantWebP := base + "?w=320&fm=webp 320w, " + base + "?w=640&fm=webp 640w, " + base + "?w=960&fm=webp 960w, " +
		base + "?w=1280&fm=webp 1280w, " + base + "?w=1920&fm=webp 1920w"
	if set.WebP != wantWebP {
		t.Errorf("webp\n got %s\nwant %s", set.WebP, wantWebP)
	}
	// AVIF stops at its own cap: 1920 would be refused by the route.
	if strings.Contains(set.AVIF, "w=1920") || !strings.HasSuffix(set.AVIF, base+"?w=1280&fm=avif 1280w") {
		t.Errorf("avif %s", set.AVIF)
	}

	// Never larger than the source: a 700 px wide image is offered 320 and 640.
	a.Width, a.Height = intp(700), intp(500)
	set, _ = u.SrcSet(a)
	if strings.Contains(set.WebP, "w=960") || !strings.Contains(set.WebP, "w=640") {
		t.Errorf("700 px source: %s", set.WebP)
	}
}

func TestSrcSetIsOnlyOfferedWhereItWorks(t *testing.T) {
	jpeg := Asset{StorageKey: "t/k.jpg", Mime: "image/jpeg", Width: intp(1200), Height: intp(800)}
	for name, c := range map[string]struct {
		u *URLBuilder
		a Asset
	}{
		"hints off (Bunny serves the bytes)": {NewURLBuilder("https://cdn.example"), jpeg},
		"no width known":                     {NewURLBuilder("https://x", WithVariantHints()), Asset{StorageKey: "t/k.jpg", Mime: "image/jpeg"}},
		"narrower than the smallest width":   {NewURLBuilder("https://x", WithVariantHints()), Asset{StorageKey: "t/k.jpg", Mime: "image/jpeg", Width: intp(300)}},
		"a GIF, whose variant would freeze":  {NewURLBuilder("https://x", WithVariantHints()), Asset{StorageKey: "t/k.gif", Mime: "image/gif", Width: intp(1200)}},
		"not a transformable image":          {NewURLBuilder("https://x", WithVariantHints()), Asset{StorageKey: "t/k.pdf", Mime: "application/pdf", Width: intp(1200)}},
		"too tall for even the first width":  {NewURLBuilder("https://x", WithVariantHints()), Asset{StorageKey: "t/k.png", Mime: "image/png", Width: intp(400), Height: intp(4000)}},
	} {
		if set, ok := c.u.SrcSet(c.a); ok {
			t.Errorf("%s: offered %+v", name, set)
		}
	}
}

// Every hinted URL is one the asset route accepts, and returns an image as
// wide as its descriptor says. A tall source shows the cap at work: AVIF is
// offered only where its longest side fits 1600, WebP where it fits 2400.
func TestSrcSetURLsAreServedAtTheirDescribedWidth(t *testing.T) {
	const key = "tenant-a/0f8c-tall.png"
	src := image.NewRGBA(image.Rect(0, 0, 640, 1920))
	for i := range src.Pix {
		src.Pix[i] = uint8(i)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	b := NewMemoryBackend()
	if err := b.Put(context.Background(), key, "image/png", buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	// Real encodes under -race on a shared runner are slow; this test is
	// about widths, not about the time limits.
	h, _ := handlerWith(b, WithVariantLimits(2, 8, time.Minute, 5*time.Minute))

	u := NewURLBuilder(AssetPath, WithVariantHints())
	set, ok := u.SrcSet(Asset{StorageKey: key, Mime: "image/png", Width: intp(640), Height: intp(1920)})
	if !ok {
		t.Fatal("no hint")
	}
	if strings.Count(set.WebP, ", ")+1 != 2 || strings.Count(set.AVIF, ", ")+1 != 1 {
		t.Fatalf("tall 640x1920: webp %q, avif %q; want widths 320 and 640 for WebP, 320 for AVIF", set.WebP, set.AVIF)
	}
	for format, list := range map[string]string{"webp": set.WebP, "avif": set.AVIF} {
		for _, entry := range strings.Split(list, ", ") {
			target, desc, _ := strings.Cut(entry, " ")
			rec := get(h, target)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", target, rec.Code, rec.Body)
			}
			var cfg image.Config
			var err error
			if format == "webp" {
				cfg, err = webp.DecodeConfig(rec.Body)
			} else {
				cfg, err = avif.DecodeConfig(rec.Body)
			}
			if err != nil {
				t.Fatalf("%s: %v", target, err)
			}
			if want, _ := strconv.Atoi(strings.TrimSuffix(desc, "w")); cfg.Width != want {
				t.Errorf("%s: %d px wide, descriptor says %s", target, cfg.Width, desc)
			}
		}
	}
}
