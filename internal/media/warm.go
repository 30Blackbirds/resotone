package media

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/30blackbirds/resotone/internal/imagevariant"
)

// AssetServer serves stored bytes at /_assets (see ServeHTTP) and makes an
// image's WebP and AVIF versions right after it is stored, so the first
// visitor does not wait for them. Both go through the same variant pipeline,
// workers, flights and cache: warming is a request nobody is waiting for.
//
// A version that is not made yet is still answered: the asset route makes it
// on request, and a page that asks for the original gets the original. So a
// warm that fails costs speed, never a picture.
type AssetServer struct {
	bytes    ByteServer
	live     LiveKeys
	variants *variantConfig
	log      *slog.Logger
	attempts int
	backoff  time.Duration
	// failed is told about an image whose versions could not be made.
	failed func(context.Context, Asset)
}

// WarmOption adjusts how an AssetServer warms.
type WarmOption func(*AssetServer)

// WithWarmRetry sets how often a failed warm is tried and the first pause
// between tries, which doubles each time.
func WithWarmRetry(attempts int, backoff time.Duration) WarmOption {
	return func(s *AssetServer) { s.attempts, s.backoff = attempts, backoff }
}

// WithWarmLogger logs each version made and each that keeps failing.
func WithWarmLogger(l *slog.Logger) WarmOption { return func(s *AssetServer) { s.log = l } }

// WithWarmFailed is told about each image whose versions could not be made
// after every attempt. Being too busy to try is not a failure: the asset route
// makes the version when it is asked for.
func WithWarmFailed(f func(context.Context, Asset)) WarmOption {
	return func(s *AssetServer) { s.failed = f }
}

// NewAssetServer builds the asset route and its warmer on one pipeline. The
// route serves the files live names.
func NewAssetServer(b ByteServer, live LiveKeys, opts []AssetOption, warm ...WarmOption) *AssetServer {
	s := &AssetServer{bytes: b, live: live, variants: newVariantConfig(opts), attempts: 3, backoff: 5 * time.Second}
	for _, o := range warm {
		o(s)
	}
	return s
}

// ForgetVariants deletes the cached variants of the stored object key. The
// media service calls it after deleting the object's bytes.
func (s *AssetServer) ForgetVariants(key string) error {
	if s.variants.cache == nil {
		return nil
	}
	return s.variants.cache.RemoveSource(key)
}

// warmFormats are the versions made for every image.
var warmFormats = []string{"webp", "avif"}

// warmWidth is the width warmed: the largest srcset step the image reaches,
// the one a full-width picture on a large screen asks for.
func warmWidth(a Asset) (int, bool) {
	if a.Kind != KindImage || a.Width == nil || a.Mime == "image/gif" {
		return 0, false
	}
	if _, ok := imagevariant.SourceFormat(a.Mime); !ok {
		return 0, false
	}
	w := 0
	for _, s := range srcsetWidths {
		if s <= *a.Width {
			w = s
		}
	}
	return w, w > 0
}

// Warm makes the asset's versions in the background. Vector and non-image
// files, GIFs and images narrower than the smallest step get none.
func (s *AssetServer) Warm(a Asset) {
	if _, ok := warmWidth(a); !ok {
		return
	}
	go func() { _ = s.WarmNow(context.Background(), a) }()
}

// WarmNow makes the versions and returns when they are made or have failed
// every attempt.
func (s *AssetServer) WarmNow(ctx context.Context, a Asset) error {
	width, ok := warmWidth(a)
	if !ok {
		return nil
	}
	var errs []error
	for _, fm := range warmFormats {
		if err := s.warmOne(ctx, a, width, fm); err != nil {
			errs = append(errs, err)
		}
	}
	if s.failed != nil && slices.ContainsFunc(errs, func(err error) bool {
		return !errors.Is(err, imagevariant.ErrBusy) && ctx.Err() == nil
	}) {
		s.failed(ctx, a)
	}
	return errors.Join(errs...)
}

func (s *AssetServer) warmOne(ctx context.Context, a Asset, width int, fm string) error {
	p, _, err := imagevariant.Parse(url.Values{"w": {strconv.Itoa(width)}, "fm": {fm}})
	if err != nil {
		return err
	}
	source, _ := imagevariant.SourceFormat(a.Mime)
	out, _, err := p.Resolve(source, "")
	if err != nil {
		return err
	}
	id := variantCacheID(a.StorageKey, p.Canonical(out))
	pause := s.backoff
	for attempt := 1; ; attempt++ {
		err = s.makeOne(ctx, a, id, p, out)
		if err == nil {
			s.logf(slog.LevelInfo, "media.variant_made", a, "format", fm, "attempt", attempt)
			return nil
		}
		if attempt >= s.attempts || !retryable(err) {
			s.logf(slog.LevelWarn, "media.variant_failed", a, "format", fm, "attempt", attempt, "err", err.Error())
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		pause *= 2
	}
}

func (s *AssetServer) makeOne(ctx context.Context, a Asset, id string, p imagevariant.Params, out imagevariant.Format) error {
	if c := s.variants.cache; c != nil {
		if _, ok := c.get(id); ok {
			return nil
		}
	}
	load := func() ([]byte, error) {
		f, _, err := s.bytes.Open(a.StorageKey)
		if err != nil {
			return nil, errSourceUnreadable
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, MaxTransformSourceBytes+1))
		if err != nil {
			return nil, errSourceUnreadable
		}
		if len(data) > MaxTransformSourceBytes {
			return nil, errSourceTooLarge
		}
		return data, nil
	}
	_, err := s.variants.produce(ctx, id, load, a.Mime, p, out)
	return err
}

// retryable: being busy or slow passes, a broken or oversized image does not.
func retryable(err error) bool {
	return errors.Is(err, imagevariant.ErrBusy) || errors.Is(err, errDeadline) || errors.Is(err, errSourceUnreadable)
}

func (s *AssetServer) logf(level slog.Level, event string, a Asset, kv ...any) {
	if s.log == nil {
		return
	}
	s.log.Log(context.Background(), level, event, append([]any{"tenant", a.TenantID.String(), "asset", a.ID.String()}, kv...)...)
}
