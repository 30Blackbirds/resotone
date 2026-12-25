# Multi-stage build for the Resotone CMS (Go REST content-API), for a Docker
# Compose deployment behind a reverse proxy (not Kubernetes).
# 🔴 THIS IMAGE DOES NOT BUILD WITH GO.MOD'S GO, and CI cannot see the gap.
# go.mod's `go` directive is what CI tests and scans with (go-version-file).
# The image builds with a newer 1.27 patch: #147 moved it to 1.27 and #207 to
# the patch carrying the fixes. So CI's govulncheck scans go.mod's stdlib, not
# the one we ship, and a stdlib fix in go.mod is NOT a fix in the image until
# the tag below moves too. Measured 2026-12-13 (#292): go.mod's go1.26.12 was
# clean while a binary built on go1.27.4 carried GO-2026-7037, 7038, 7039,
# 7049, 7051 and 7052, all fixed in go1.27.5. When a stdlib advisory lands,
# check this version as well: build ./cmd/resotone with it and run
# `govulncheck -mode=binary` on the result (#207 and #292 show the method).
# 🔴 PINNED AS `tag@digest`, AND THE TAG IS LOAD-BEARING — not decoration.
#
# A tag is a promise about an object; only the digest IS the object. So the
# digest is what pins the bytes. But the TAG is what Dependabot tracks, and
# #110 shipped these as digest ONLY. Measured consequence, within minutes:
# Dependabot opened #114 proposing distroless `afa5c872…` -> `d75cdd72…`, and
# one layer below the platform manifest both have the SAME 12 layers with an
# identical layer signature — only the config differed, `User` 65532 -> 0 and
# `WorkingDir` /home/nonroot -> /. Zero new content: it was a silent switch
# from the `:nonroot` variant to the `:latest` one, because a digest with no
# tag leaves `latest` as the only thing to track.
#
# 🔴 So a lifting mechanism is not enough; it has to lift toward the RIGHT
# object. With the tag present, Dependabot lifts the tag and the digest still
# fixes the bytes. #114 was closed rather than merged. It also lifts ACROSS
# minors (#147: 1.26.11 -> 1.27.0), and a new minor's early patches can lack a
# fix an older line already had (#207), so judge a lift by vuln.go.dev, not by
# the bigger number.
#
# Digests resolved 2026-10-10 by this repository's own registry requests, each
# with an invented tag returning 404 and no digest as the control. The Scalar
# renderer below has been SHA-pinned since it was added.
#
# 🔴 AND A MANIFEST DIGEST IS NOT CONTENT. It changes with the config too. When
# a lift arrives, compare LAYERS — not the manifest digest, and not the diff.
#
# 🔴 BOTH STAGES (build, apidocs) MOVE TOGETHER, tag and digest. When go.mod's
# directive reaches 1.27, the image and go.mod can be aligned again; then the
# pinned gosec, golangci-lint and govulncheck in ci-go.yml must still be able
# to read what that toolchain emits.
# --platform=$BUILDPLATFORM: this stage runs natively and cross-compiles for the
# target, so an arm64 image needs no emulation. CGO is off, so nothing below links
# target libraries. `-tags nodynamic` keeps it that way: without it the WebP and
# AVIF encoders' optional system-library loader makes the Linux binary dynamically
# linked even with CGO off (internal/imagevariant explains and tests this). The runtime stage only copies files, so nothing executes for the
# target at all.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
ARG VERSION=dev
# REVISION = full git sha. Stamped into the binary so /healthz can report which
# build is running — the OCI label alone is invisible to a running process.
ARG REVISION=unknown
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -tags nodynamic \
    -ldflags="-s -w -X github.com/30blackbirds/resotone/internal/app.version=${VERSION} -X github.com/30blackbirds/resotone/internal/app.revision=${REVISION}" \
    -o /out/resotone ./cmd/resotone
# An empty directory for the asset volume; the runtime stage has no shell to make it.
RUN mkdir -p /out/assets

# ─── API-reference renderer ──────────────────────────────────────────────────
# Fetched HERE rather than vendored into git. Measured 2026-10-02: the bundle is
# 4 381 105 bytes raw, and over 1.2 MB gzipped, against a .git of 4.2 MB whose
# largest tracked file is 244 KB — so vendoring would be a 29 % permanent
# increase in a history that is about to become public. Fetching at IMAGE build
# time keeps `go build` offline and reproducible (the binary does not need the
# asset) and puts the download where a sha256 pin can be verified.
#
# The same golang image as the build stage, deliberately: it is already pinned
# and already has wget, so this adds no second base image to keep fresh.
#
# 🔴 FAILS CLOSED. If the download fails or the digest does not match, the RUN
# fails and no image is produced. The alternative — skipping the asset — would
# build an image whose documentation page degrades exactly like a development
# binary, which is the one failure that would look normal.
#
# scripts/apidocs_pin_guard.py reads these two ARGs as the single source of
# truth and compares SCALAR_VERSION against the registry's dist-tags.latest.
#
# 🔴 DO NOT COMPARE COMPRESSED BYTE COUNTS. The gzipped size depends on which
# gzip ran, and an earlier version of this comment recorded one machine's
# figure, which sent a reader chasing a 1 375-byte "drift" that was not one.
# Measured 2026-10-03 on byte-identical input (1.72.4): python zlib -9 gives 1 263 386,
# macOS gzip -9 gives 1 263 396, busybox gzip -9 in this stage gives
# 1 264 771, python level 6 gives 1 266 487 — a 3 101-byte spread.
#
# The reproducible invariants are the RAW sha256 pinned below and the
# decompressed size (4 904 677 for 1.89.0). Both are verified in the build: the digest by
# sha256sum, which logs `/tmp/renderer.js: OK`, and the archive by `gzip -t`.
# Downloads a JavaScript bundle: the same bytes for every target.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS apidocs
ARG SCALAR_VERSION=1.89.0
ARG SCALAR_SHA256=022dce79c4b43771ac3cc1e2e258c6c6267eab683aaa00369e9a358aa7ba1ecd
# 🔴 THE PIN'S FORMAT IS ASSERTED BEFORE IT IS USED, and that is not belt and
# braces. Measured 2026-10-02: `echo "deadbeef  file" | sha256sum -c -` prints
# "WARNING: 1 line is improperly formatted" and exits 0 -- a MALFORMED digest
# PASSES. So a truncated or mistyped SCALAR_SHA256 would silently verify
# nothing. That was measured with GNU coreutils; busybox's sha256sum, which is
# what actually runs here, could NOT be measured (no Docker daemon available at
# the time of writing), so this does not rely on either one's behaviour: a pin
# that is not exactly 64 lowercase hex characters fails the build on its own.
RUN mkdir -p /out \
 && printf '%s' "${SCALAR_SHA256}" | grep -Eq '^[0-9a-f]{64}$' \
      || { echo "SCALAR_SHA256 is not 64 lowercase hex characters: refusing to verify nothing"; exit 1; }
RUN wget -q -O /tmp/renderer.js \
      "https://cdn.jsdelivr.net/npm/@scalar/api-reference@${SCALAR_VERSION}/dist/browser/standalone.js" \
 && echo "${SCALAR_SHA256}  /tmp/renderer.js" | sha256sum -c - \
 && gzip -9 -c /tmp/renderer.js > /out/renderer.js.gz \
 && gzip -t /out/renderer.js.gz

# 🔴 THE RUNTIME BASE, and the one that actually SHIPS — pinned last and found
# late: this change began as "two pins" and the enumeration of the whole path
# turned up three. `nonroot` is a moving tag on distroless, so the image running
# in production was the least pinned of the three.
#
# `gcr.io/distroless/static-debian12@sha256:afa5c872…` IS `:nonroot`, resolved
# 2026-10-10 from gcr.io by this repository's own request, with an invented tag
# returning 404 and no digest as the control.
#
# Watched by the `docker` ecosystem in .github/dependabot.yml together with the
# golang stages above; the same REVISIT note applies.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
WORKDIR /app
COPY --from=build /out/resotone /app/resotone
# The renderer, pre-gzipped. internal/apiref serves it with Content-Encoding:
# gzip, so these bytes are never decompressed on our side at all.
COPY --from=apidocs /out/renderer.js.gz /app/apidocs/renderer.js.gz
# Licence notices of the image pipeline's bundled libraries (libwebp, libavif,
# aom, dav1d, wazero). Their licences ask for them to travel with binary copies.
COPY THIRD_PARTY_NOTICES /app/THIRD_PARTY_NOTICES
# Migrations bundled as immutable deploy artifacts (also run at boot from embed).
COPY --from=build /src/migrations /app/migrations
# The asset directory compose.yml mounts a volume on (RESONANS_STORAGE_DIR), owned
# by nonroot. Docker copies this ownership into an empty named volume the first
# time it is mounted. Without it a fresh volume is root-owned and every upload
# fails. A bind-mounted host directory keeps its own owner.
COPY --from=build --chown=65532:65532 /out/assets /var/lib/resotone/assets
USER nonroot:nonroot
# Content-API port. A reverse proxy forwards to this. Deploy contract — do not
# change it without changing the deployment that forwards here; compose.yml in
# this repository is the reference.
EXPOSE 3000
# Distroless ships no shell or wget/curl, so the healthcheck invokes the binary
# itself in `healthcheck` mode (probes /healthz on the configured PORT).
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=5 \
    CMD ["/app/resotone", "healthcheck"]
ENTRYPOINT ["/app/resotone"]
