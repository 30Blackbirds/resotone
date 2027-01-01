# Visual editing

Storyblok-style editing: the Studio shows the tenant's own frontend in an
iframe next to the form, updates it live from the **unsaved** document, and a
click on an element in the preview jumps to its field. Plain texts can also be typed
straight on the page.

This directory is a dependency-free reference site (`server.mjs`, `index.html`, and
`preview.html`, which only a preview gets).
It is both the local test bed and the integration guide for real frontends
(a learning platform, a blog).

## How it fits together

```
Studio (editor)                          Frontend preview route (iframe)
───────────────                          ───────────────────────────────
POST /api/v1/preview-token  ─ token ─►   GET /delivery/v1/preview/{type}/{slug}?token=…
                                         renders the draft server-side (first paint)
                             ◄─ ready ─  bridge loaded, ResotoneBridge.init(...)
POST /api/v1/preview/envelope
(unsaved body → envelope)   ─ update ─►  onUpdate(envelope) → re-render
select a component          ─ select ─► frame with its name on [data-resotone-key]
select component and field ◄─ select ─  click on a component or a value
field in the panel follows ◄─── text ─  typing in [data-resotone-text]
```

All messages are `{ source, v: 2, type, ... }`. The Studio accepts messages only
from the iframe's window **and** the origin of the preview address that is shown,
and posts only to that origin. The bridge accepts messages only from
`window.parent` **and** its configured `studioOrigin`, and posts only to it.

## Integrating a frontend

1. **Preview route.** Add a route matching the project's preview address,
   for example `/preview/{type}/{slug}?token={token}&locale={locale}`. Render the
   draft server-side from `GET /delivery/v1/preview/{type}/{slug}?token=…&locale=…`, with a
   delivery key of access **Drafts and published** in `Authorization: Bearer <key>`. The key is a
   setting of the site's server (`RESONANS_DELIVERY_KEY` here) and never reaches a browser.
   Without a valid token, show the published page or your own 404: whoever opens the address
   by hand is a visitor.
   The slug of a page in a folder has `/` in it (`releases/midnat-havn`), so the route
   must take several parts: `[...slug]` in Nuxt and Next.js. The same goes for the site's
   own route for a page.
   The token is scoped to one tenant, type, and slug, and expires after 15 minutes.
   Send `Cache-Control: no-store`.
2. **Frame protection.** On the preview route only, send
   `Content-Security-Policy: frame-ancestors <studio origin>`, so no other site
   can frame the draft. Studio also asks for the front page of the address when the bridge has
   not answered in 10 seconds, without token, path or cookies. A front page with
   `Cross-Origin-Resource-Policy: same-origin` refuses that, and a site without the bridge then
   counts as not answering.
3. **Bridge.** On the preview route only, load
   `<resotone>/bridge/v2/resotone-bridge.js` and call:

   ```js
   ResotoneBridge.init({
     studioOrigin: 'https://studio.example', // site configuration, NOT from the URL
     onUpdate: (envelope) => render(envelope),
     accent: '#0059b3', // optional: color of the hover and selection frames
   })
   ```

   `studioOrigin` must come from the site's own configuration. Reading it from
   the query string would let any page that frames the preview drive it.
4. **Mark the page up** with four attributes. `ResotoneBridge.attrs()` spells them; in Vue,
   `v-bind="ResotoneBridge.attrs({ key: c._key, component: c._type })"`.

   | `attrs()` | Attribute | On |
   | --- | --- | --- |
   | `key` | `data-resotone-key` | The outer element of a component: its `_key`. Two components of one type are told apart by it, and one inside another is selected on its own |
   | `component` | `data-resotone-component` | The same element: the component's `_type`, shown on the frame |
   | `path` | `data-resotone-path` | The element of a value: its path in the envelope, such as `components.2.items.0.title` or `data.summary` |
   | `text: true` | `data-resotone-text` | The same element, when it shows a plain text and nothing else. It can be typed in |

   Only mark elements in a preview.
5. **Render from the envelope.** `onUpdate` receives the same shape as the
   delivery API, so the production renderer is reused as is. Render draft strings
   as text, never through `innerHTML` without the site's normal sanitizing.

### Text typed on the page

An editor turns it on with **Edit text on the page**. What is typed goes to the field in Studio
and is saved with the draft. Studio takes it for a field of plain text, of one line or several;
in a field of one line a line break becomes a space. Rich text is edited in Studio's panel, also
if the site marks it as text, and so is everything else, such as a title of the page, a choice or
a link.

`onUpdate` is not called while the cursor is in a text, since drawing the page again would take
the cursor away. The newest envelope is kept, and `onUpdate` gets it when the text is left. An
element with `data-resotone-text` must hold the text alone: the bridge writes the draft's text
into it when a site that only draws what changed leaves an undone text standing.

### Without the bridge, and with v1

A preview without the bridge is shown, and Studio says that clicks do not select. A site that
loads `/bridge/v1/resotone-bridge.js` (`ResonansBridge.init` and `ResonansBridge.attr(path)`)
keeps working: clicks select by path, and **Edit text on the page** is off. To move to v2, change
the address and the name, and mark components and texts as above.

Then add the address under **Project settings > Preview** in Studio. A project can have several,
such as the live site and one on your own machine; each editor picks which one to see.
`{path}` is the page's path on the site, such as `/releases/midnat-havn`, and `/` for the front page.
An address must be `https` (plain `http` only for `localhost`), have a fixed host, and
contain `{token}`.

## Run locally

Start the Resotone API with a preview secret, the Studio, and this site:

```bash
GOTOOLCHAIN=go1.26.9 PORT=3998 RESONANS_DEV_AUTH=1 RESONANS_PREVIEW_SECRET=local-secret go run ./cmd/resotone
```

```bash
cd studio && RESONANS_DEV_API=http://localhost:3998 NUXT_PUBLIC_DEV_TENANT=11111111-1111-1111-1111-111111111111 npx nuxt dev --port 3030
```

```bash
cd examples/visual-editing && RESONANS_URL=http://localhost:3998 STUDIO_ORIGIN=http://localhost:3030 node server.mjs
```

Add the preview address
`http://localhost:4100/preview/{type}/{slug}?token={token}&locale={locale}`,
create a `page` document, and open it with **Visual**.

The bridge is served with `Cache-Control: max-age=300`. After changing the
bridge, a browser can keep running the old script for up to five minutes; the
example appends `?started=` to avoid that during development.
