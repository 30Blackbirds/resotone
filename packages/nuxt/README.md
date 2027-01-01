# @resotone/nuxt

Shows the pages of [Resotone](https://github.com/30blackbirds/resotone) in a Nuxt 4 site, and drafts
beside the editor in Studio. It has no dependencies of its own.

## Set it up

```ts
// nuxt.config.ts
export default defineNuxtConfig({
  modules: ['@resotone/nuxt'],
})
```

The server reads its settings when it starts, so one build works everywhere:

| Setting | What it is | Secret |
|---|---|---|
| `RESOTONE_URL` | The installation, such as `https://cms.example.com` | No |
| `RESOTONE_TOKEN` | An API key with access **Published** | Yes |
| `RESOTONE_PREVIEW_TOKEN` | An API key with access **Drafts and published** | Yes |
| `RESOTONE_STUDIO` | Where Studio is, such as `https://studio.example.com` | No |
| `RESOTONE_LOCALE` | The language. Without it you get the default language of the project | No |

`nuxt dev` reads them from `.env`. In production, set them where the server runs. The keys never
reach a browser.

## Show the pages

One file shows every page, and the draft of each:

```vue
<!-- app/pages/[...slug].vue -->
<script setup lang="ts">
const { path } = useRoute()
const page = await useResotonePage<{ title: string }>(path === '/' ? '/home' : path)
</script>

<template>
  <main>
    <h1 v-bind="resotoneAttrs({ path: 'data.title', text: true })">{{ page.data.title }}</h1>
    <section
      v-for="component in page.components"
      :key="component._key"
      v-bind="resotoneAttrs({ key: component._key, component: component._type })"
    >
      <!-- Your own component for each _type goes here. -->
      <pre>{{ component }}</pre>
    </section>
  </main>
</template>
```

`app/app.vue` must have `<NuxtPage />` in it. Both functions are imported by themselves.

**`useResotonePage(path, { type, locale })`** gives the page as a ref. `type` is `page` when left out.

- There is no such page: the answer is a 404.
- Resotone does not answer, or refuses the key: a 503. The reason is in the log of your server.
- The page has moved: the visitor is sent to its new address, with a 301.
- The address is `/preview/<type>/<slug>`: it is the draft, for those who have a token from Studio. The
  page then follows each change made there, until it is left.

**`resotoneAttrs({ key, component, path, text })`** tells Studio what an element shows, so a click on
it finds the field. A published page gets no attributes.

Set the address of the preview in **Project settings > Preview**:
`https://www.example.com/preview/{type}/{slug}?token={token}&locale={locale}`

## What a visitor can read

Your site gets two addresses under `/_resotone/`, which pages are read from when a visitor goes from
one to another. They give anybody the published entries of the type `page`, all fields included, and
a draft to those who have a token for it. If the site shows other types too, name them all in
`nuxt.config.ts`: `resotone: { types: ['page', 'post'] }`. Leave out a type that holds something a
visitor must not see, such as the answers of a quiz.

More: [the guide](https://github.com/30blackbirds/resotone/blob/main/docs/nuxt.md).

## Licence

MIT, so a site that uses it can have any licence. Resotone itself is AGPL-3.0.
