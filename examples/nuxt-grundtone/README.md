# A starter site with Nuxt, Resotone and Grundtone

A small website to copy and go on from. The content comes from [Resotone](../../README.md), the look
from [Grundtone](https://docs.grundtone.dev), and [Nuxt](https://nuxt.com) puts them together.

It has a page made of blocks, a header with a menu, a footer, two languages (`/` and `/da/`), a light
and a dark theme, pages for 404 and 503, titles and images for search engines and shared links, and a
live preview in Studio, where you click on a block to edit it.

Neither product needs the other. Resotone gives content to [any site](../../docs/client.md), and
Grundtone draws any content. You run both yourself.

**Licence.** This folder is [MIT](LICENSE), so your site can have any licence. Resotone itself is
AGPL-3.0. The sample names and facts are made up, by [rockfaker](https://www.npmjs.com/package/rockfaker).

## Start

You need Node.js 22.9 or later, and Docker for a Resotone on your own computer.

1. **Start Resotone.** The first time takes some minutes, and ends with a link where you choose your
   password. You have one already? Skip this, and set `RESOTONE_URL` and `RESOTONE_STUDIO` in step 3.

   ```bash
   npm run resotone
   ```

2. **Install**, as the box below says.

3. **Fill your project.** This adds what the site needs, the sample pages and the keys in `.env`. It
   asks for your email and password in Resotone.

   ```bash
   npm run setup
   ```

4. **Start the site**, at <http://localhost:3100>. Studio is at <http://localhost:8080>.

   ```bash
   npm run dev
   ```

<!-- NOT ON NPM YET: remove this box when a version of @resotone/nuxt that package.json asks for is on npm, and write "npm install" in step 2. -->
> **`@resotone/nuxt` is not on npm yet.** Until it is, make the package from the repository. In this
> folder, while it is still in the repository:
>
> ```bash
> (cd ../../packages && corepack pnpm install --frozen-lockfile)
> node ../../scripts/npm-packages.mjs pack 5.23.0 .
> npm install ./resotone-nuxt-5.23.0.tgz
> ```
>
> `package.json` then names that file. Keep it beside `package.json` when you copy the folder, and take
> `*.tgz` out of `.gitignore` there, so git keeps it too. There is no lockfile here for the same reason: it could not be true. Commit the one your install makes.
<!-- END: NOT ON NPM YET -->

To make it yours, copy the folder out of the repository. `npm run resotone -- path/to/resotone` then
says where the repository is.

`npm run setup` is safe to run again: it only adds what is missing, and changes nothing that is there.
It needs a person who may change the content model (an admin of the project), as no API key may. You sign
in with a provider of your own? Set `RESOTONE_SETUP_TOKEN` to your access token. More than one project?
It asks which, or takes `RESOTONE_PROJECT`. A Resotone on another computer must have an `https` address.

## Where to change what

| What | Where |
|---|---|
| Pages, texts and images | Studio |
| The name of the site, the footer text, the image for shared links | Studio, Global settings, `SiteSettings` |
| The menus | Studio, Global settings, `Header` and `Footer`. The Danish ones are `Header-da` and `Footer-da` |
| Title and description of a page for search engines | Studio, the SEO fields of the page |
| Your colour | The top of `app/assets/site.css` |
| Everything else about the look | `app/assets/site.css`, with [Grundtone's tokens](https://docs.grundtone.dev) |
| How a block looks | `app/components/blocks/`. More in [Grundtone with a CMS](https://docs.grundtone.dev/guide/cms.html) |
| The site's own words, such as those on the 404 page | `app/utils/words.ts` |
| The languages | `shared/utils/languages.ts` and `app/utils/words.ts`, a menu for each in `server/api/site.get.ts`, and the same languages in Studio |
| What the setup adds | `setup/content.mjs` and `setup/sample.json` |

The front page is the page with the slug `home`.

## Add a block of your own

A new project in Resotone has a component `quote`, which this site does not draw yet. In development
the page says so; a visitor does not see the block. To draw it:

First make the file. `resotoneAttrs` is what lets an editor click on it in Studio, and `text: true` lets
them type in it. On a published page it adds nothing.

```vue
<!-- app/components/blocks/BlockQuote.vue -->
<script setup lang="ts">
import type { Component } from '@resotone/nuxt'
import type { BlockProps } from '~/utils/blocks'

defineProps<BlockProps<Component & { quote: string; author?: string }>>()
</script>

<template>
  <figure class="wrap site-block">
    <blockquote v-bind="resotoneAttrs({ path: `${path}.quote`, text: true })">{{ block.quote }}</blockquote>
    <figcaption v-if="block.author" v-bind="resotoneAttrs({ path: `${path}.author`, text: true })">{{ block.author }}</figcaption>
  </figure>
</template>
```

Then name it in `app/components/BlockList.vue`: `quote: BlockQuote`, with its import above.

For a component Resotone does not have, make it first under **Components** in Studio, and allow it in the
field `body` of `page`.

## Put it in production

The site is a Node.js server. It asks Resotone for each page, so a published change is there at the next
visit.

```bash
npm ci
npm run build
npm start
```

`npm start` reads `.env`. In production, set the same five variables (see `.env.example`) where your
server runs, and keep the keys out of git. Set `NUXT_PUBLIC_SITE_URL` to the public address of the site,
and add that address under preview addresses in the settings of the project in Studio.

With Docker:

```dockerfile
FROM node:24-alpine AS build
WORKDIR /site
COPY . .
RUN npm ci && npm run build

FROM node:24-alpine
COPY --from=build /site/.output /site
USER node
EXPOSE 3000
CMD ["node", "/site/server/index.mjs"]
```

The `.dockerignore` here keeps your keys out of the image. Give them when it starts:
`docker run --env-file .env -p 3000:3000 my-site`. Inside a container `localhost` is the container, so
`RESOTONE_URL` must be an address that both it and the editors' browsers reach.

`npm install` warns of packages with known faults. On 2027-01-02 all of them came with Nuxt's own build
tools. Do not run `npm audit fix --force`: it goes back to an older Nuxt.

With many visitors, keep the pages for a moment: [Keep pages in a cache](../../docs/nuxt.md#keep-pages-in-a-cache).

## Workarounds

Places that are as they are because of something outside this folder start with "Around" in a comment:
`grep -rn "Around " app`. When it is mended there, they can go.
