package app

import (
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/media"
)

// devVariantCacheMB caps the in-memory variant cache. The memory backend is
// for development only, and a gigabyte of a laptop's memory is not the
// operator's to take.
const devVariantCacheMB = 64

// newVariantCache picks the variant cache for the storage backend: on disk
// beside the disk backend's objects, in memory beside the in-memory backend,
// none for Bunny (whose CDN serves assets; the route is not mounted).
//
// A cache that cannot be opened at its default place is logged and skipped
// rather than fatal: variants are still served, only computed every time. A
// directory the operator named explicitly is fatal, because then the setting
// is wrong and saying so at boot is cheaper than finding out from the CPU.
func newVariantCache(cfg *config.Config, backend string, logger *slog.Logger) (*media.VariantCache, error) {
	if cfg.VariantCacheMB == 0 || backend == "bunny" {
		logger.Info("variant_cache", "mode", "off")
		return nil, nil
	}
	limit := int64(cfg.VariantCacheMB) << 20
	dir := cfg.VariantCacheDir
	if dir == "" && backend == "disk" {
		dir = filepath.Join(cfg.StorageDir, media.VariantCacheDir)
	}
	if dir == "" {
		mb := min(cfg.VariantCacheMB, devVariantCacheMB)
		logger.Info("variant_cache", "mode", "memory", "maxMB", mb)
		return media.NewMemoryVariantCache(int64(mb) << 20), nil
	}
	cache, err := media.NewDiskVariantCache(dir, limit)
	if err != nil {
		if cfg.VariantCacheDir != "" {
			return nil, fmt.Errorf("RESONANS_VARIANT_CACHE_DIR: %w", err)
		}
		logger.Warn("variant_cache_unavailable", "error", err.Error())
		return nil, nil
	}
	s := cache.Stats()
	logger.Info("variant_cache", "mode", "disk", "maxMB", cfg.VariantCacheMB, "entries", s.Entries, "bytes", s.Bytes)
	return cache, nil
}

// newURLBuilder builds asset URLs on cdnBase. Resotone serves the bytes itself
// whenever the backend can read them back, so then the URLs reach the
// transform route and delivered images can carry a srcset hint. Bunny's bytes
// are served by its CDN, whose optimizer takes other parameters.
func newURLBuilder(cdnBase string, backend media.StorageBackend) *media.URLBuilder {
	if _, own := backend.(media.ByteServer); own {
		return media.NewURLBuilder(cdnBase, media.WithVariantHints())
	}
	return media.NewURLBuilder(cdnBase)
}
