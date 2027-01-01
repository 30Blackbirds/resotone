# @resotone/client

Reads the pages of a site from [Resotone](https://github.com/30blackbirds/resotone), and shows
drafts beside the editor in Studio. It has no dependencies, holds its own types, and works with any
framework that runs JavaScript on a server: Node.js 22 or later, or an edge runtime.

## Read a page

```ts
// resotone.ts
import { createClient } from '@resotone/client'

export const resotone = createClient({
  url: process.env.RESOTONE_URL, // the installation, such as https://cms.example.com
  key: process.env.RESOTONE_TOKEN, // an API key with access Published
  previewKey: process.env.RESOTONE_PREVIEW_TOKEN, // one with access Drafts and published
  studio: process.env.RESOTONE_STUDIO, // where Studio is, such as https://studio.example.com
})
```

**The keys stay on the server.** `@resotone/client` does not load in a browser, and a bundler that
builds for one stops at the import. Only `@resotone/client/bridge` is for the browser.

```ts
// page.ts
import { resotone } from './resotone.ts'

interface Article {
  title: string
}

/** Answers for an address such as `releases/midnat-havn`. */
export async function show(slug: string): Promise<Response> {
  const page = await resotone.page<Article>(slug)
  if (!page) return new Response('Not found', { status: 404 })
  // A page that has moved is found at its old address too. Send the visitor on.
  // The page can move back, so nobody keeps this answer.
  if (page.slug !== slug) return new Response(null, { status: 301, headers: { Location: `/${encodeURI(page.slug)}`, 'Cache-Control': 'no-cache' } })
  return Response.json({ heading: page.data.title, components: page.components })
}
```

| Call | Answers with |
|---|---|
| `page(slug, { type, locale, signal })` | The published page. `slug` is `'a/b'` or `['a', 'b']`, and `type` is `page` when left out. |
| `draft({ type, slug, token, locale, signal })` | The draft Studio asks for. It is null without a token that opens it. |
| `single(name, { locale, signal })` | The published global settings or navigation with that name. |
| `previewHeaders()` | The headers of the preview page. |
| `bridge()` | What `start` needs in the browser. It holds no secret. |

- There is no such page: the answer is `null`. That is also the answer for an address no page can have.
- Anything else that goes wrong throws a `ResotoneError`. Its `status` is the HTTP status, or
  undefined when there was no answer. Its text never holds a key or a token.
- A setting that is missing or wrong throws an `Error` when it is used, so a site can be built without them.
- An answer may take 10 seconds. Change that with `timeout` (milliseconds) in `createClient`, and stop
  one request with `signal`.
- Without a `locale`, in the call or in `createClient`, you get the default language of the project.
  `localeFallback` is true when a text is not translated and is in the default language.

## Show drafts in Studio

Make a preview page on the site, and set its address in **Project settings > Preview**, such as
`https://www.example.com/preview/{type}/{slug}?token={token}&locale={locale}`.

```ts
// preview.ts
import { resotone } from './resotone.ts'

export async function preview(type: string, slug: string, query: URLSearchParams): Promise<Response> {
  const headers = resotone.previewHeaders()
  const page = await resotone.draft({ type, slug, token: query.get('token'), locale: query.get('locale') })
  if (!page) return new Response('Open the preview from Studio', { status: 404, headers })
  return Response.json({ page, bridge: resotone.bridge() }, { headers })
}
```

In the browser, `start` loads the bridge from your installation and hands you the page after each
change in Studio. It returns what stops it: call that when the page is left. Outside Studio it does
nothing.

```ts
// preview-in-browser.ts
import { attrs, start } from '@resotone/client/bridge'
import type { Page } from '@resotone/client'

/** Spread these on the element that shows the title, so a click on it in Studio finds the field. */
export const title = attrs({ path: 'data.title', text: true })

export function connect(bridge: { src: string; studioOrigin: string }, draw: (page: Page) => void): () => void {
  return start({ ...bridge, onUpdate: draw })
}
```

Use `attrs` on the preview page only, so the published pages load nothing from Resotone.

More: [the guide](https://github.com/30blackbirds/resotone/blob/main/docs/client.md).

## Licence

MIT, so a site that uses it can have any licence. Resotone itself is AGPL-3.0.
