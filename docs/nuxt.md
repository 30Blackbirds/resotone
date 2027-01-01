# The Nuxt module

`@resotone/nuxt` shows the pages of Resotone in a Nuxt 4 site, with a preview page for Studio. Its
[README](../packages/nuxt/README.md) shows how to set it up and the page file most sites need. This
page is about the rest. For another framework, see [the client](client.md).

- [Install it](#install-it)
- [How it works](#how-it-works)
- [Several content types](#several-content-types)
- [Languages](#languages)
- [Keep pages in a cache](#keep-pages-in-a-cache)
- [The preview page](#the-preview-page)
- [When something is wrong](#when-something-is-wrong)
- [What it does not do](#what-it-does-not-do)

## Install it

The package is not on npm yet. Until then, build the file in a checkout of this repository and
install it from there. You need Node.js 22 or later and pnpm:

```bash
cd packages
pnpm install --frozen-lockfile
pnpm build
cd nuxt && pnpm pack                            # writes resotone-nuxt-0.0.0.tgz
cd /path/to/your/site && npm install /path/to/resotone-nuxt-0.0.0.tgz
```

## How it works

```mermaid
flowchart LR
  V[Visitor's browser] -- "a page" --> S[The site's server<br/>holds the keys]
  V -- "the next page:<br/>/_resotone/page/…" --> S
  S -- "the published key" --> R[Resotone]
  S -- "the preview key and the token" --> R
  E[Studio] -- "opens /preview/… with a token" --> P[The preview page]
  P --> S
  P -- "loads the bridge script" --> R
  E <-- "changes and clicks" --> P
```

The first page is made on the server. When the visitor goes on, the browser asks the site's server
for the next one, and never Resotone itself. The code that talks to Studio is a file of its own, and
only a preview page loads it.

## Several content types

Name every type the site shows. The list is the limit of what anybody can read through the site:
the published entries of these types, all fields included, also those no page of yours draws.

```ts
// nuxt.config.ts
export default defineNuxtConfig({
  modules: ['@resotone/nuxt'],
  resotone: { types: ['page', 'post'] },
  // See "Keep pages in a cache".
  routeRules: { '/**': { swr: 60 } },
})
```

Hand over the slug when the address has more than that in it. What is before the slug stays when a
page has moved: the visitor of `/blog/old` is sent to `/blog/new`.

```vue
<!-- app/pages/blog/[slug].vue -->
<script setup lang="ts">
const { params } = useRoute()
const post = await useResotonePage<{ title: string }>(params.slug ?? [], { type: 'post' })
</script>

<template>
  <article>
    <h1>{{ post.data.title }}</h1>
  </article>
</template>
```

The preview of a post is at `/preview/post/<slug>`, so it is `app/pages/[...slug].vue` that shows it.
Look at `page.type` there when the types are drawn differently.

## Languages

```vue
<!-- app/pages/da/[...slug].vue -->
<script setup lang="ts">
const { params } = useRoute()
const page = await useResotonePage<{ title: string }>(params.slug ?? [], { locale: 'da' })
</script>

<template>
  <main lang="da">
    <h1>{{ page.data.title }}</h1>
    <p v-if="page.localeFallback">Some of this page is not translated.</p>
  </main>
</template>
```

A call without a `locale` uses `RESOTONE_LOCALE`, and without that the default language of the
project. A preview uses the language that Studio asks for.

## Keep pages in a cache

`routeRules` can keep the pages, as with `swr` above: a change is then on the site after a minute. The
module keeps `/preview/**` and its own draft route out of every cache, whatever your rule for `/**`
says. Do not give a rule of your own to an address below `/preview/`.

The module needs a server that runs. It is not made for `nuxt generate`.

## The preview page

- `/preview/<type>/<slug>` belongs to the preview. Do not make a folder called `preview` in Resotone.
- Every answer there may be shown in a frame by Studio only, and is not stored. If your site sends a
  `Content-Security-Policy` of its own, both apply: let Studio be a `frame-ancestors` and the
  installation a `script-src` there.
- A preview token is for one page and lasts 15 minutes. Without one that fits, the page is a 404 that
  says to open the preview from Studio.
- The browser loads the bridge script from `RESOTONE_URL`, so that address must be reachable from the
  editors' browsers.

## When something is wrong

Visitors only see a 404 or a 503. The server's log says why, in lines that start with
`[@resotone/nuxt]` and hold no key and no token:

| What you see | What to do |
|---|---|
| `url is not set` | The server was started without `RESOTONE_URL`. Only `nuxt dev` reads `.env`. |
| `answered 401`, `Check key` | `RESOTONE_TOKEN` is wrong, has expired or was revoked. |
| `answered 403`, `Check previewKey` | `RESOTONE_PREVIEW_TOKEN` is a key with access **Published**. |
| `could not be reached` | Look at the installation and at `RESOTONE_URL`. |
| `is not in resotone.types` (`nuxt dev` only) | Add the type to `nuxt.config.ts`. |

## What it does not do

It has no lists, searches or global settings. Make a server route for those, with
[`@resotone/client`](client.md) or with `fetch`. It draws no components and changes no images
([images](images.md)).
