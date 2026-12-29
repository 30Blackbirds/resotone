# Rich text

A rich text field holds [Portable Text](https://www.portabletext.org): an array of blocks. It is
the only form there is, in the fields of a page and of a component, in the delivery API, the
preview, webhooks that name a document, the editor API and MCP. A translated field holds one array
per language in the editor API; delivery gives the array of the language asked for.

Up to 4.x a rich text was a string of HTML. See [Upgrading a site to 5.0](upgrade-5.0.md).

## What a site gets

```json
[
  {
    "_type": "block", "_key": "a1", "style": "h2", "markDefs": [],
    "children": [{ "_type": "span", "_key": "s1", "text": "Kobber Natbus", "marks": [] }]
  },
  {
    "_type": "block", "_key": "a2", "style": "normal",
    "markDefs": [
      { "_type": "link", "_key": "l1", "kind": "page", "newTab": true,
        "page": { "id": "0198…", "type": "album", "slug": "midnat-havn" } },
      { "_type": "link", "_key": "l2", "kind": "url", "href": "https://example.com" }
    ],
    "children": [
      { "_type": "span", "_key": "s1", "text": "The band's ", "marks": [] },
      { "_type": "span", "_key": "s2", "text": "new album", "marks": ["strong", "l1"] },
      { "_type": "span", "_key": "s3", "text": " and its label", "marks": ["l2"] }
    ]
  },
  {
    "_type": "block", "_key": "a3", "style": "normal", "listItem": "bullet", "level": 1, "markDefs": [],
    "children": [{ "_type": "span", "_key": "s1", "text": "First song", "marks": [] }]
  },
  { "_type": "image", "_key": "a4",
    "asset": { "id": "0198…", "url": "https://…/cover.png", "alt": "The band on a pier", "width": 1200, "height": 800 } }
]
```

| Part | Values |
| ---- | ------ |
| `style` | `normal`, `h1` to `h6`, `blockquote`, `code` |
| `listItem`, `level` | `bullet` or `number`, from level 1; left out when the block is not in a list |
| `marks` | `strong`, `em`, `underline`, `strike-through`, `code`, or the `_key` of one of the block's `markDefs` |
| line break | `\n` in a span's `text` |
| link | as a [link field](links-and-references.md): `kind` is `url` or `email` with an `href`, `page` with a `page`, or `asset` with the file's address as `href`; `newTab` when set |
| image | `asset` as an asset field is delivered |

A page is given as it is now, so a page that got a new slug needs no change in the texts that link
to it. When the page is not published, is in the bin or is gone, the link is left out and its words
stay. The same goes for a file that is gone.

A site must accept what it does not know, a style or a `_type` another tool wrote through the API,
and leave it out or show its words.

## Showing it

[`@portabletext/react`](https://github.com/portabletext/react-portabletext),
[`@portabletext/vue`](https://github.com/portabletext/vue-portabletext),
[`@portabletext/svelte`](https://github.com/portabletext/svelte-portabletext) and
[`@portabletext/to-html`](https://github.com/portabletext/to-html) take the value as it is. They
build elements from it; no HTML from the API is put in the page. In Vue:

```vue
<script setup>
import { h } from 'vue'
import { PortableText } from '@portabletext/vue'

defineProps(['value'])
// Where a page of each content type is on this site.
const addressOf = (page) => `/${page.type}/${page.slug}`

const components = {
  marks: {
    link: ({ value }, { slots }) =>
      h('a', {
        href: value.page ? addressOf(value.page) : value.href,
        ...(value.newTab && { target: '_blank', rel: 'noopener' }),
      }, slots.default?.()),
  },
  types: { image: ({ value }) => h('img', { src: value.asset?.url, alt: value.asset?.alt ?? '' }) },
  block: { code: (_, { slots }) => h('pre', slots.default?.()) },
}
</script>

<template><PortableText :value="value" :components="components" /></template>
```

[`examples/visual-editing`](../../examples/visual-editing) does the same with no library at all.

## Writing it

`POST` and `PUT /api/v1/documents`, `PATCH`, the draft, globals and MCP take the same array. An
image is `{"_type": "image", "asset": "<file id>"}`. A link has the value of a link field,
`{"_type": "link", "_key": "l1", "kind": "page", "target": "<page id>", "newTab": true}`; with
`kind: "url"` the target is an address. `{"_type": "link", "_key": "l1", "href": "https://…"}`, as
other Portable Text tools write it, is taken too.

- Anything but an array of blocks, a string of HTML too, is a 422 with code `invalid_value` that
  says what was expected.
- An address starts with `http://`, `https://` or `mailto:`. Any other is refused, also inside an
  object Resotone does not know.
- A block, span or mark definition without a `_key` gets one, and keeps it. A `_key` is up to 64
  letters, digits, `-` and `_`, and is used once in its array.
- A value nests at most 32 levels, and a request is at most 1 MiB; a larger one is a 413.
- Formatting the field does not allow can be saved and stops publishing, as every broken field rule
  does. `GET /api/v1/documents/{id}/problems` names it.
- What Resotone does not know is stored and delivered as it is.
