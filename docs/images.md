# Images

Resotone resizes, crops and re-encodes images itself on its asset route,
`/_assets/<key>`. It does so when it serves the asset bytes itself, with the disk or the
in-memory backend. With the Bunny backend, the URLs point at the CDN, and none of this
applies.

This page covers:

- the parameters;
- how a site gets the URLs;
- how to serve the URLs under the site's own path (`/media/…`);
- caching, limits and the security headers;
- what can be uploaded;
- how a static site can download the images at build time.

The API reference (`GET /docs/v1/openapi.yaml`, path `/_assets/{key}`) has the same
parameters.

## Parameters

A URL without any of these parameters returns the original bytes. As soon as one is
present, every parameter is checked strictly, and a mistake is a `400` that names the
allowed values. Each variant has exactly one spelling, so two URLs never name the same bytes
(`w=0640` and `w=640&w=640` are refused).

| Parameter | Values | Default | Meaning |
| --- | --- | --- | --- |
| `w`, `h` | 160, 240, 320, 400, 480, 520, 560, 640, 720, 800, 900, 960, 1080, 1200, 1280, 1400, 1600, 1920, 2400 | none | Width and height of the box, in pixels. |
| `fit` | `inside`, `cover`, `contain` | `inside` | `inside` scales to fit the box and keeps the aspect ratio. `cover` fills the box and crops around the center. `contain` fits inside and pads to the box with transparency (with white in a JPEG). `cover` and `contain` need both `w` and `h`. |
| `fm` | `auto`, `avif`, `webp`, `jpeg`, `png` | the source's format (PNG for a GIF) | `auto` picks AVIF or WebP from the `Accept` header, and otherwise JPEG (PNG for a PNG source). A `*/*` does not count as support. |
| `q` | 30, 40, 50, 60, 70, 75, 80, 85, 90 | 80 for JPEG and WebP, 60 for AVIF | Quality. Not allowed with PNG. |
| `up` | `1` | off | Allow a result larger than the source. Without it, a box larger than the source shrinks, keeping its shape, to what the source can fill. |

Other rules:

- The sizes and qualities are lists, not ranges, so that a public route cannot be asked for
  thousands of near-identical variants of one image.
- An AVIF result can be at most 1600 px on its longest side. `fm=avif` above that is a
  `400`. `fm=auto` above that answers WebP.
- Every result is at most 2400 px on its longest side. A tall image asked for at a large
  width comes back narrower than `w`.
- A JPEG's EXIF orientation, and an AVIF's rotation, are applied, so a variant is always
  the right way up. The original is served unchanged.
- A variant of a GIF is its first frame.
- Other query parameters, such as a cache buster, are ignored.

Examples, for a 4000 × 3000 photo:

| URL | Result |
| --- | --- |
| `/_assets/<key>?w=800` | 800 × 600 JPEG |
| `/_assets/<key>?w=640&fm=webp` | 640 × 480 WebP |
| `/_assets/<key>?w=1200&fm=auto` | 1200 × 900 AVIF, WebP or JPEG, by `Accept` |
| `/_assets/<key>?w=1400&h=800&fit=cover&fm=avif` | 1400 × 800 AVIF, cropped around the center |
| `/_assets/<key>?w=1920&fm=avif` | `400`, because 1920 is over the AVIF limit |
| `/_assets/<key>?w=1920&fm=auto` | 1920 × 1440 WebP (or JPEG), never AVIF |
| `/_assets/<key>?w=640&h=640&fit=contain&fm=png` | 640 × 640 PNG, the photo 640 × 480 in the middle |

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

## Alt text in delivery

An image asset in a delivered document always carries `alt` and `decorative`:

```json
{ "url": "https://…", "alt": "A red door", "decorative": false }
```

- `alt` is the file's alt text in the requested locale. A language without its own gets the
  text of the main language (`RESONANS_DEFAULT_LOCALE`). It is `""`, never missing, when the
  file has none.
- `decorative` is `true` when the file is marked "No alt text needed". `alt` is then `""`, and
  the site can render `alt=""` knowing that nobody forgot it. With `decorative` `false`, an
  empty `alt` means that the text is missing.
- Alt text stored beside an image in a document, `{"asset": "<id>", "alt": "…"}`, wins over the
  file's, and `decorative` is then `false`. Studio no longer offers a separate text for a new
  image, but keeps and delivers the ones that exist.

The details are read at each request, so a change shows on published pages without
publishing them again.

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

## Caching

A variant is computed the first time it is asked for, and then kept.

**In Resotone.** Variants are kept in a variant cache, and `X-Cache: HIT` or `MISS` says
which one answered.

| Setting | Default | Meaning |
| --- | --- | --- |
| `RESONANS_VARIANT_CACHE_MB` | `1024` | Size cap. `0` turns the cache off. |
| `RESONANS_VARIANT_CACHE_DIR` | `<RESONANS_STORAGE_DIR>/.variants` | Where the disk cache lives. |

- With the disk backend, the cache is on disk and survives a restart. With the in-memory
  backend, it is in memory and capped at 64 MB. With Bunny, there is none.
- When the cap is reached, the least recently used variants are removed. A single variant
  larger than an eighth of the cap is served but not kept.
- If many requests ask for the same new variant at once, it is computed once and all of
  them get the result.
- The cache is keyed on the result, not the spelling: `fm=auto` that resolves to AVIF
  shares its entry with `fm=avif`.

On one arm64 machine with Postgres beside it, a hit took 0.4–0.5 ms at the median, the
lookup in the database included. A miss took 0.3 s for a 480 px WebP and 1.0 s for a
1200 px AVIF from a 4000 × 3000 JPEG, and up to 3.6 s with the machine under load.

**In browsers and CDNs.** Originals and variants are sent with `Cache-Control: public,
max-age=3600` and an `ETag`. A key names one upload forever, because a new upload gets a
new key, so a revalidation with `If-None-Match` is answered `304` before any pixel is
decoded. `fm=auto` adds `Vary: Accept`. A cache that ignores `Vary` should be given
explicit formats instead.

## Files in the bin

A file in the bin has no public address: its original and every variant answer `404`, also
to a `HEAD`, a `Range` or a revalidation, and whatever the variant cache holds. Restoring
the file serves it again at the same address.

- A browser or a CDN that already has a copy may show it until the copy is an hour old.
  To stop it sooner, purge the address in the CDN, with every query string. A purge does
  not reach browsers.
- Answers from versions up to 3.26.2 said a copy may be kept for a year. Those copies are
  not asked about again. Purge the CDN once after the upgrade.
- With Bunny, the CDN serves the stored files itself, so a file stays at its address until
  it is deleted permanently and the CDN's own copy has expired.
- Studio shows the pictures in the bin through `GET /api/v1/assets/{id}/preview`, which
  needs a login and is never cached.
- Each request to `/_assets` asks the database whether the file is live. While the
  database does not answer, neither does `/_assets`: `503`.

## Limits and errors

| Answer | When |
| --- | --- |
| `400` | A parameter is wrong. The message lists the allowed values. |
| `404` | No such key, or the file is in the bin. A key that is not well-formed is also a `404`. |
| `415` | The asset is not an image that can be transformed (a PDF, say). |
| `422` | The source is larger than 32 MiB, has more than 50 million pixels, or cannot be decoded. |
| `503` with `Retry-After: 5` | Transforms are busy. Two run at once, with one AVIF encode at a time. Eight more may wait up to 10 s for a turn, and a request waits at most 30 s for its result. Also when the database does not answer. |

Every error is sent with `Cache-Control: no-store`, so a CDN keeps neither a `503`
nor the `404` of a file that is restored later. Only new variants are limited: originals and cache hits never wait for a turn.

## Security

- `/_assets` needs no login. A key contains a random UUID, so a URL cannot be guessed,
  but anyone who has one can fetch the image and every variant of it. Do not upload
  anything that must stay private.
- Originals and variants are sent with `X-Content-Type-Options: nosniff` and
  `Content-Security-Policy: default-src 'none'; sandbox`, and the type is judged again
  from the bytes on the way out.
- Keys whose path segments start with a dot are refused, so the variant cache and
  half-written uploads under the storage directory cannot be fetched.
- A decoder that crashes on hostile bytes costs that one request a `500`, not the process.
- The limits above bound the CPU and memory one public request can use.

## What can be uploaded

`POST /api/v1/assets` judges a file's type from its bytes, never from its name or the
`Content-Type` the client sends. The stored type and the key's extension follow from that.

| Type | Variants | Notes |
| --- | --- | --- |
| JPEG, PNG, WebP | yes | A JPEG's EXIF orientation is applied, and the recorded `width` and `height` are the displayed size. |
| AVIF (still) | yes | AVIF image sequences (`avis`) are refused. The rotation property of an AVIF is applied to variants, but not to the recorded size. |
| GIF | yes, first frame only | No `srcset` hint, so an animation is not stopped by accident. |
| PDF, ZIP, MP3 | no | Served as uploaded. |

The number of pages of a PDF is read when it is uploaded or replaced, and left out when it
cannot be. When the WebP and AVIF versions of an image cannot be made, the file is marked
(`variantsFailed`) and Studio says so; the original is served as before.

The project decides how large a file may be, which of these types it takes and whether an image
needs alt text before it is used (Project settings > Media, `GET` and `PUT /api/v1/settings/media`).
A new project takes files up to 50 MB and asks for alt text; a project from before there was a
choice takes 25 MB and does not ask. No project goes above the installation's own limit,
`RESONANS_MAX_UPLOAD_MB` (50 by default). A larger file is answered with `413` and, for example,
`{"error": "the file is larger than 25 MiB"}`. Any other type is answered with `415` and
the list of accepted types. The rules are for what is uploaded from then on: a file that is there
already stays and is served.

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

## Downloading images at build time

A site that is built once and served as static files can download the images it needs
during the build, so that it does not depend on Resotone at runtime. The script below reads
a delivered document (or a list of them, saved as JSON). It downloads the original of every
image asset with a `srcset` hint, and each variant the hint lists. It also writes a
`manifest.json` that maps each remote URL to its local file.

```js
// Downloads every image a delivered document refers to, with its srcset variants.
// Usage: node download-images.mjs <document.json> <out-dir>
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

const [file, outDir] = process.argv.slice(2)
const doc = JSON.parse(await readFile(file, 'utf8'))

// Every asset with a srcset hint: its original and each listed variant.
const urls = new Set()
;(function walk(v) {
  if (Array.isArray(v)) return v.forEach(walk)
  if (!v || typeof v !== 'object') return
  if (typeof v.url === 'string' && v.srcset) {
    urls.add(v.url)
    for (const list of Object.values(v.srcset)) {
      for (const entry of list.split(', ')) urls.add(entry.split(' ')[0])
    }
  }
  Object.values(v).forEach(walk)
})(doc)

// One at a time: the server transforms two images at once and answers 503 with
// Retry-After beyond its queue, so a build should not fire all of them together.
async function get(url) {
  for (let attempt = 1; ; attempt++) {
    const res = await fetch(url)
    if (res.ok) return Buffer.from(await res.arrayBuffer())
    if (res.status !== 503 || attempt === 5) throw new Error(`${res.status} ${url}`)
    const wait = Number(res.headers.get('retry-after')) || 5
    await new Promise((r) => setTimeout(r, wait * 1000))
  }
}

const manifest = {}
for (const url of urls) {
  const u = new URL(url)
  const key = u.pathname.split('/_assets/').pop()
  if (!/^[a-z0-9_-][a-z0-9._/-]*$/.test(key) || key.includes('..')) {
    throw new Error(`unexpected key in ${url}`)
  }
  const w = u.searchParams.get('w')
  const name = w ? `${key}.${w}w.${u.searchParams.get('fm')}` : key
  const path = join(outDir, name)
  await mkdir(dirname(path), { recursive: true })
  await writeFile(path, await get(url))
  manifest[url] = name
}
await writeFile(join(outDir, 'manifest.json'), JSON.stringify(manifest, null, 2) + '\n')
console.log(`${urls.size} files in ${outDir}`)
```

Run it after fetching the content, for example:

```bash
curl -fsS -H "Authorization: Bearer $RESOTONE_DELIVERY_KEY" \
  "https://cms.example.com/delivery/v1/post/harbour" > harbour.json
node download-images.mjs harbour.json public/media
```

Then replace each URL in the page with `/media/` plus its entry in `manifest.json`.

- It downloads one file at a time. Resotone transforms two images at once and answers
  `503` with `Retry-After` beyond its queue, which the script waits out.
- A second build asks for the same URLs, so the server answers from its variant cache. In a
  run against a local server, 10 files for one image took 2.0 s the first time and 0.07 s
  the second.
- The key check refuses any path that could climb out of the output directory.
- The script finds the key after `/_assets/` in each URL. If `BUNNY_CDN_BASE` points the
  URLs at another path, such as `/media/`, change that string to match.
