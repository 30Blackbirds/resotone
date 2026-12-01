# Images

Resotone resizes, crops and re-encodes images itself on its asset route,
`/_assets/<key>`. This page covers how a site gets the URLs, and how to serve them under
the site's own path (`/media/…`). The full parameter list is in the API reference
(`GET /docs/v1/openapi.yaml`, path `/_assets/{key}`).

## The `srcset` hint in delivery

When Resotone serves the asset bytes itself (the disk or in-memory backend), an image asset
in a delivered document carries a `srcset` object next to its `url`:

```json
{
  "id": "6f1c…",
  "url": "https://cms.example.com/_assets/<tenant>/<id>-harbour.jpg",
  "width": 4000,
  "height": 3000,
  "srcset": {
    "avif": "https://cms.example.com/_assets/…-harbour.jpg?w=320&fm=avif 320w, … 1280w",
    "webp": "https://cms.example.com/_assets/…-harbour.jpg?w=320&fm=webp 320w, … 1920w"
  }
}
```

Each value can go straight into a `<source>`:

```html
<picture>
  <source type="image/avif" :srcset="asset.srcset.avif" sizes="(min-width: 60rem) 50vw, 100vw">
  <source type="image/webp" :srcset="asset.srcset.webp" sizes="(min-width: 60rem) 50vw, 100vw">
  <img :src="asset.url" :width="asset.width" :height="asset.height" :alt="asset.alt" loading="lazy">
</picture>
```

- The widths come from one short ladder, 320, 640, 960, 1280 and 1920. A width is offered
  only if it is no wider than the source, and only if the server returns exactly that width.
  The server caps the longest side at 1600 px for AVIF and 2400 px for other formats, so a
  tall image gets fewer widths, and AVIF stops before 1920.
- The format is written into each URL (`fm=avif`, `fm=webp`). The browser picks the format
  through `type=`. Nothing depends on the `Accept` header, so a proxy or cache in between
  cannot pick the wrong format.
- There is no hint for a GIF, because a variant of an animated GIF is its first frame. There
  is also none for an image narrower than 320 px, for one whose width is not known, or
  behind Bunny, whose CDN optimizer takes other parameters.
- `url` is still the original, so leaving the hint unused changes nothing.

Every page that uses the hint asks for the same few variants, so they are computed once and
then served from the variant cache.

## Serving images under the site's own path

A site often wants images under its own origin, for example `https://www.example.com/media/<key>`.
This avoids a second origin and lets the site's CDN cache the images. Any reverse proxy can do
this if it does three things:

1. It maps `/media/<key>` to `/_assets/<key>`, keeping the key exactly as it is.
2. It forwards the query string unchanged. Without it, `?w=640&fm=webp` would return the
   full-size original.
3. Its cache key includes the query string. If you use `fm=auto`, the cache must also
   honour `Vary: Accept`, or use the explicit formats from the hint.

| Site URL | Resotone URL |
| --- | --- |
| `/media/<key>` | `/_assets/<key>`, the original bytes |
| `/media/<key>?w=640&fm=webp` | `/_assets/<key>?w=640&fm=webp` |
| `/media/<key>?w=1400&h=800&fit=cover&fm=avif` | `/_assets/<key>?w=1400&h=800&fit=cover&fm=avif` |

To make delivered URLs (and the hint) use the site's path directly, set `BUNNY_CDN_BASE`
to it, for example `https://www.example.com/media`. Despite its name, this variable is the
public base of every asset URL. The setting applies to every tenant of the instance, so a
multi-site instance should rewrite the prefix in each site instead.

### Nuxt (Nitro route rules)

```ts
// nuxt.config.ts
export default defineNuxtConfig({
  routeRules: {
    '/media/**': { proxy: 'https://cms.example.com/_assets/**' },
  },
})
```

This was checked against the source of nitropack 2.14.0 and h3 1.15.11:

- With `/**` on both sides, the rule strips `/media` and keeps the rest of the path and the
  whole query string.
- h3's `proxyRequest` does **not** forward the `Accept` header. Through this rule,
  `fm=auto` always gets JPEG (PNG for a PNG source).
- Use explicit formats, as the hint does. If you want `fm=auto`, use a server route that
  passes `Accept` on:

```ts
// server/routes/media/[...key].ts
export default defineEventHandler((event) => {
  const key = getRouterParam(event, 'key') ?? ''
  // Keys are lower-case slash paths; refuse anything else, so the request
  // cannot climb out of /_assets on the CMS host.
  if (!/^[a-z0-9_-][a-z0-9._/-]*$/.test(key) || key.includes('..')) {
    throw createError({ statusCode: 404 })
  }
  const query = getRequestURL(event).search
  return proxyRequest(event, `https://cms.example.com/_assets/${key}${query}`, {
    headers: { accept: getRequestHeader(event, 'accept') ?? '' },
  })
})
```

### nginx

```nginx
location /media/ {
    proxy_pass https://cms.example.com/_assets/;
    proxy_set_header Host cms.example.com;
    proxy_ssl_server_name on;
}
```

When `proxy_pass` has a URI, nginx replaces the matched prefix (`/media/`) with that URI and
passes the query string on. The default `proxy_cache_key` includes the query string.

### Caddy

```caddyfile
handle_path /media/* {
    rewrite * /_assets{uri}
    reverse_proxy https://cms.example.com {
        header_up Host {upstream_hostport}
    }
}
```

`handle_path` strips `/media`. `{uri}` is the rest of the path and the query string, and
`rewrite` puts `/_assets` in front of it.

The nginx and Caddy examples follow those servers' documented behaviour and were not run as
part of this change.

### What a rewrite must not do

- Do not decode or re-encode the key. Keys contain only `a-z`, `0-9`, `.`, `-`, `_` and `/`.
- Do not add query parameters of its own. Unknown parameters are ignored, but each extra
  spelling becomes a separate entry in a cache that keys on the full URL.
- Do not cache an error. Resotone sends `Cache-Control: no-store` on every error, including
  the `503` with `Retry-After` that a busy server sends, and a proxy should respect it.
- Keep `ETag` and `If-None-Match`. Resotone answers a revalidation with `304` without
  decoding the image.

## What can be uploaded

`POST /api/v1/assets` judges a file's type from its bytes, never from its name or the
`Content-Type` the client sends. The stored type and the key's extension follow from that.

| Type | Variants | Notes |
| --- | --- | --- |
| JPEG, PNG, WebP | yes | A JPEG's EXIF orientation is applied, and the recorded `width` and `height` are the displayed size. |
| AVIF (still) | yes | AVIF image sequences (`avis`) are refused. The rotation property of an AVIF is applied to variants, but not to the recorded size. |
| GIF | yes, first frame only | No `srcset` hint, so an animation is not stopped by accident. |
| PDF, ZIP, MP3 | no | Served as uploaded. |

The file may be up to 25 MiB. A larger one is answered with `413` and
`{"error": "the file is larger than 25 MiB"}`. Any other type is answered with `415` and
the list of accepted types.

### SVG is refused

An SVG is a document, not a picture: it can carry `<script>`, event handlers such as
`onload`, `<foreignObject>` with HTML inside, and links to other resources. Opened from the
asset origin, it runs with that origin's rights. Its bytes sniff as `text/xml` or `text/plain`,
so no reliable type check can tell a safe SVG from a hostile one. Resotone refuses every SVG,
whatever it contains.

For logos and icons, export a PNG or WebP at twice the displayed size, or keep the SVG in the
site's own code.

A future path to accepting SVG would need all of these, and is not implemented:

- an allow-list sanitizer that rebuilds the file from known-safe elements and attributes,
  rather than removing known-bad ones;
- serving SVG with `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'`
  and `Content-Disposition: attachment` when it is opened directly;
- an opt-in per instance, off by default.
