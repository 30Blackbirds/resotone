# The client for sites

`@resotone/client` is the npm package a site uses to read its pages from Resotone and to show
drafts beside the editor. It does what a site would otherwise write itself with `fetch`, and it
works with Nuxt, Next.js, Astro, SvelteKit and anything else that runs JavaScript on a server.
For Nuxt there is [a module](nuxt.md) that also makes the routes and the preview page.

Its [README](../packages/client/README.md) shows each call with an example. This page is about
putting it into a site. **Getting started** in Studio shows every file of a site in Next.js, Astro
and SvelteKit, filled in for your project.

- [Install it](#install-it)
- [What goes where](#what-goes-where)
- [The route for a page](#the-route-for-a-page)
- [Draw the components](#draw-the-components)
- [Languages](#languages)
- [When Resotone does not answer](#when-resotone-does-not-answer)
- [The preview page](#the-preview-page)
- [Next.js](#nextjs)
- [Astro](#astro)
- [SvelteKit](#sveltekit)
- [What it does not do](#what-it-does-not-do)

## Install it

The package is not on npm yet. Until then, build the file in a checkout of this repository and
install it from there. You need Node.js 22 or later and pnpm:

```bash
cd packages
pnpm install --frozen-lockfile
pnpm build
cd client && pnpm pack                          # writes resotone-client-0.0.0.tgz
cd /path/to/your/site && npm install /path/to/resotone-client-0.0.0.tgz
```

The site needs these settings. Getting started in Studio makes the two keys and shows all of them:

| Setting | What it is | Secret |
|---|---|---|
| `RESOTONE_URL` | The address of the installation | No |
| `RESOTONE_TOKEN` | A delivery key with access **Published** | Yes |
| `RESOTONE_PREVIEW_TOKEN` | A delivery key with access **Drafts and published** | Yes |
| `RESOTONE_STUDIO` | The address of Studio | No |

The names are only a habit: you hand the values to `createClient`.

## What goes where

```mermaid
flowchart LR
  V[Visitor] --> S[The site's server<br/>@resotone/client, holds the keys]
  S -- "page, single: the published key" --> R[Resotone]
  S -- "draft: the preview key and the token" --> R
  E[Studio] -- "opens the preview page with a token" --> P[The preview page in the browser<br/>@resotone/client/bridge, no keys]
  P --> S
  P -- "loads the bridge script" --> R
  E <-- "changes and clicks" --> P
```

| Import | Runs | Holds |
|---|---|---|
| `@resotone/client` | On the server only | The keys |
| `@resotone/client/bridge` | In the browser, on the preview page | Nothing secret |

If the client is imported in code for the browser, the build stops. Move the call to the server part
of the framework: a server route, a server component, a `load` function or the frontmatter. Importing
only a type (`import type { Page } from '@resotone/client'`) is fine everywhere.

## The route for a page

A page can be in a folder, so its route must take several parts: `[...slug]` in Nuxt, Next.js,
Astro and SvelteKit, not `[slug]`. Hand `page()` the address as one text or as its parts. The parts
must be decoded: Next.js hands them over encoded, so use `slug.map(decodeURIComponent)` there.

Compare `page.slug` with the address, and send the visitor on when they differ. That keeps the old
addresses of a page that has moved working. Use a permanent redirect, so a search engine learns the
new address, with `Cache-Control: no-cache`: the page can move back, and a browser would otherwise
never ask again. Keep the query of the address, and begin the new one with a single `/`, so the
visitor stays on your site.

## Draw the components

`page.components` is a list. `_type` says which component of yours draws it, and the rest are its
fields. On the preview page each one also says what it is, so a click selects it in Studio:

```ts
// components.ts
import { attrs } from '@resotone/client/bridge'
import type { Component } from '@resotone/client'

/** The attributes of a component's outer element. A published page gets none. */
export function marks(component: Component, preview: boolean): Record<string, string> {
  return preview ? attrs({ key: component._key, component: component._type }) : {}
}
```

The types `Link`, `Asset` and `RichText` describe the values of those fields. Draw a rich text with
a Portable Text package for your framework.

## Languages

```ts
// languages.ts
import { resotone } from './resotone.ts'

/** The global settings in the visitor's language, and whether some of them are not translated. */
export async function settings(locale: string) {
  const header = await resotone.single('Header', { locale })
  return { data: header?.data ?? {}, untranslated: header?.localeFallback ?? false }
}
```

## When Resotone does not answer

`null` means that there is no such page. Everything else is thrown, so that an installation that is
down never looks like a site without pages:

```ts
// errors.ts
import { ResotoneError } from '@resotone/client'
import { resotone } from './resotone.ts'

export async function statusOf(slug: string): Promise<number> {
  try {
    return (await resotone.page(slug, { signal: AbortSignal.timeout(2_000) })) ? 200 : 404
  } catch (error) {
    if (error instanceof ResotoneError) console.error(error.message, error.status)
    return 503
  }
}
```

| What you see | What to do |
|---|---|
| `answered 401`, `Check key` | The key is wrong, has expired or was revoked. Make a new one. |
| `answered 403`, `Check previewKey` | `previewKey` is a key with access **Published**, or it is from another project. |
| `gave an answer that is not JSON` | `url` is the address of something else, such as Studio. |
| `did not answer within 10000 ms` | Look at the installation, or set `timeout`. |

## The preview page

1. Make a route that only Studio uses, such as `/preview/[type]/[...slug]`.
2. Read the draft with `draft()` and the `token` from the address. A preview token is for one page and
   lasts 15 minutes. Without one that fits, the answer is `null`: show that the preview must be
   opened from Studio.
3. Send `previewHeaders()` with the answer, also when there is no draft. Only Studio may then show the
   page in a frame, and no cache keeps a draft.
4. In the browser, call `start({ ...bridge, onUpdate })` with what `bridge()` gave on the server, and
   draw the page again in `onUpdate`. Call what it returns when the page is left: in `onUnmounted`, in
   the clean-up of `useEffect`, or in `onDestroy`.
5. Set the address in **Project settings > Preview**.

`start` never throws. When the preview is not connected, the browser's console says why.

## Next.js

- Read pages in a server component. The preview has two parts: a server component that calls
  `draft()` and `bridge()`, and a client component (`'use client'`) that calls `start` in `useEffect`.
- A component cannot set headers. `previewHeaders()` is sent from `proxy.js`, for `/preview/:path*`.
  Before Next.js 16 that file is `middleware.js`, and its function `middleware`.
- `permanentRedirect` answers 308 and not 301. For a page that is read for each visit, Next.js sends
  `no-cache` itself. It does not keep the query, so add `searchParams` to the address.
- With `cacheComponents` in `next.config`, a page that is read for each visit needs
  `export const instant = false`, and a missing page then has the status 200.
- An error that `page()` throws becomes a 500.

## Astro

- Pages are built once unless you say otherwise. Put `export const prerender = false` in each page
  that reads from Resotone, and add an adapter for where the site runs, such as
  `npx astro add node`.
- Read the keys with `getSecret` from `astro:env/server`. It reads them when the site runs, so they
  are not in the build.
- Import `@resotone/client/bridge` in a `<script>` without attributes, which Astro builds for the
  browser. Hand it what `bridge()` gave in a `data-` attribute.
- An error that `page()` throws becomes a 500.

## SvelteKit

- Read pages in `+page.server.js`, and keep the file with the keys in `src/lib/server`, which
  SvelteKit refuses to send to a browser.
- Name the settings in `src/env.ts`, and import them from `$app/env/private`.
- Call `setHeaders` before `error` or `redirect`, which end the function.
- Call `start` in `onMount` and return what it gives, so it stops when the page is left.
- The adapter depends on where the site runs. See SvelteKit's own guide.
- An error that `page()` throws becomes a 500.

## What it does not do

It has no lists, searches or reads by id. Use `fetch` with the same key for those
([the delivery query language](api/delivery-query.md)). It keeps no cache: use the one of your
framework, and clear it from a [webhook](webhooks.md). It draws nothing and changes no images
([images](images.md)).
