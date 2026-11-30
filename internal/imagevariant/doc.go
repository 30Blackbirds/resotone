// Package imagevariant turns an uploaded image into a resized, cropped or
// re-encoded variant. It is the whole of Resotone's own image pipeline: decode
// with the standard library, scale with golang.org/x/image, encode JPEG and PNG
// with the standard library and WebP and AVIF with libwebp and libaom compiled
// to WebAssembly — so the binary stays free of cgo and of any image service.
//
// The package knows nothing about HTTP, tenants or storage. It takes bytes and
// a validated request and returns bytes; internal/media decides who may ask.
//
// 🔴 Builds for Linux MUST pass `-tags nodynamic`. Without the tag the WebP and
// AVIF modules try to load a system libwebp/libavif at run time, and on Linux
// that support makes a CGO_ENABLED=0 binary DYNAMICALLY linked (measured: `file`
// reports an ld-linux interpreter). Such a binary does not start on a static
// base image. TestDockerfileBuildsWithoutDynamicLoading keeps the tag in place.
package imagevariant
