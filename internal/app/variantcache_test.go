package app

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/media"
)

func TestNewVariantCacheFollowsTheBackend(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()

	t.Run("off at 0", func(t *testing.T) {
		c, err := newVariantCache(&config.Config{VariantCacheMB: 0, StorageDir: dir}, "disk", quiet)
		if c != nil || err != nil {
			t.Errorf("got %v, %v; want no cache", c, err)
		}
	})
	t.Run("none for bunny", func(t *testing.T) {
		c, err := newVariantCache(&config.Config{VariantCacheMB: 1024}, "bunny", quiet)
		if c != nil || err != nil {
			t.Errorf("got %v, %v; want no cache", c, err)
		}
	})
	t.Run("memory beside the memory backend, capped for a laptop", func(t *testing.T) {
		var logs bytes.Buffer
		c, err := newVariantCache(&config.Config{VariantCacheMB: 1024}, "", slog.New(slog.NewTextHandler(&logs, nil)))
		if c == nil || err != nil {
			t.Fatalf("got %v, %v", c, err)
		}
		if !strings.Contains(logs.String(), "mode=memory maxMB=64") {
			t.Errorf("log %q", logs.String())
		}
	})
	t.Run("disk inside the storage volume by default", func(t *testing.T) {
		c, err := newVariantCache(&config.Config{VariantCacheMB: 1, StorageDir: dir}, "disk", quiet)
		if c == nil || err != nil {
			t.Fatalf("got %v, %v", c, err)
		}
		defer func() { _ = c.Close() }()
		if st, err := os.Stat(filepath.Join(dir, media.VariantCacheDir)); err != nil || !st.IsDir() {
			t.Errorf("cache directory: %v", err)
		}
	})
	t.Run("an explicit directory wins", func(t *testing.T) {
		own := filepath.Join(t.TempDir(), "variants")
		c, err := newVariantCache(&config.Config{VariantCacheMB: 1, StorageDir: dir, VariantCacheDir: own}, "disk", quiet)
		if c == nil || err != nil {
			t.Fatalf("got %v, %v", c, err)
		}
		defer func() { _ = c.Close() }()
		if _, err := os.Stat(own); err != nil {
			t.Errorf("explicit directory not used: %v", err)
		}
	})

	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("an unusable explicit directory stops the boot", func(t *testing.T) {
		if _, err := newVariantCache(&config.Config{VariantCacheMB: 1, VariantCacheDir: blocked}, "disk", quiet); err == nil {
			t.Error("booted with a cache directory that cannot be used")
		}
	})
	t.Run("an unusable default directory only costs the cache", func(t *testing.T) {
		var logs bytes.Buffer
		c, err := newVariantCache(&config.Config{VariantCacheMB: 1, StorageDir: blocked}, "disk", slog.New(slog.NewTextHandler(&logs, nil)))
		if c != nil || err != nil {
			t.Errorf("got %v, %v; want no cache and no error", c, err)
		}
		if !strings.Contains(logs.String(), "variant_cache_unavailable") {
			t.Errorf("not logged: %q", logs.String())
		}
	})
}

func TestURLBuilderHintsOnlyWhereResotoneServesTheBytes(t *testing.T) {
	w := 1200
	img := media.Asset{StorageKey: "t/k.jpg", Mime: "image/jpeg", Width: &w}
	if _, ok := newURLBuilder("https://cms.example/_assets", media.NewMemoryBackend()).SrcSet(img); !ok {
		t.Error("no hint with Resotone serving the bytes")
	}
	if _, ok := newURLBuilder("https://cdn.example", media.NewBunnyBackend("storage.example", "zone", "key")).SrcSet(img); ok {
		t.Error("a hint behind Bunny, whose optimizer does not take these parameters")
	}
}
