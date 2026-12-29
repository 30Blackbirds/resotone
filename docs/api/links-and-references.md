# Links and references

A page points to other content in two ways. A **link** (field type `link`, or a link in a
[rich text](rich-text.md)) leads a visitor somewhere: to a page, a web address, an email address or
a file. A **reference** (field type `reference`) names another document whose content is used, such
as the band of an album. Both are stored by id, so they follow a page that gets a new address and a
file that is replaced, and the delivery API fills in where that is now.

## What a site gets

A link field is what is stored, `kind`, `target` and `newTab`, with where it leads beside it:

```json
{ "kind": "page",  "target": "0198…", "newTab": true,
  "page": { "id": "0198…", "type": "album", "slug": "midnat-havn" } }
{ "kind": "url",   "target": "https://example.com", "href": "https://example.com" }
{ "kind": "email", "target": "mail@example.com",    "href": "mailto:mail@example.com" }
{ "kind": "asset", "target": "0198…",               "href": "https://…/press-kit.pdf" }
```

| `kind` | Read |
| ------ | ---- |
| `page` | `page`: `id`, `type` and `slug`. The site decides what address that is |
| `url`, `email`, `asset` | `href` |

`newTab` is there when it was set. A link in a rich text has the same parts, so one function serves
both:

```js
const hrefOf = (link) => (link.page ? `/${link.page.type}/${link.page.slug}` : link.href)
```

A reference field is `ref`: what the document is and where. A field that takes several is a list of
them, in the editor's order:

```json
"band":    { "ref": { "id": "0198…", "type": "band", "slug": "kobber-natbus" } },
"related": [{ "ref": { "id": "0199…", "type": "album", "slug": "midnat-havn" } }]
```

`type` is the document's own, also when the field takes several types. To get the document itself, use
[`expand`](delivery-query.md#expand).

## What is left out

Only a published document of the same project is ever named.

- A **link** whose page is not published, is in the bin or is gone, or whose file is gone, is left
  out: the field is missing. So is a link with nothing filled in. In a rich text the words stay.
- A **reference** to such a document is left out. In a list only that entry is, and the list can
  be empty.

This holds at every depth, in components, lists and arrays, for single documents, lists and
summaries. A preview follows it too: a link to a page that is only a draft is not in the preview
until that page is published. So treat every link and reference as optional, also a required one.
Required says that the editor filled it in, not that the page is still there.

A `url` link whose address does not start with `http://`, `https://` or `mailto:`, as an unfinished one
in a preview can have, has no `href`.

The answer, and its `ETag`, change when a page that is pointed to is published, gets another
address or is unpublished, although the document itself does not. A [webhook](../webhooks.md#events) names only the
page that changed, not the ones that point to it.

## In Studio

An editor chooses the page, file or document from a search, never by its id. When a document is
opened, Studio says which of its links and references point to something that is deleted, which
stops it from being published, and which point to something that is not published, which only leaves
them out of the answer.

A client of its own can do the same with [`GET /api/v1/documents/tree`](openapi.yaml): `q`, `type` and
`limit` search, and `id`, up to 100 times, finds what a document points to. An id that is not in the
answer is in the bin, gone, or in another project.

## Changed from 5.11

| | Up to 5.11 | Now |
| --- | --- | --- |
| Link field to a page or a file | the id in `target` | the same, and `page` or `href` |
| Link field whose page or file is not there | delivered with its id | left out |
| Reference | `type`, `id`; `type` was `""` when the field takes several types | `type`, `id`, `slug`; always the document's type |
| Reference to a document that is not published | delivered with its id | left out |
| `expand` and `fields` through a field that takes several types or several documents | a 400, or nothing expanded | works |

**Check a site that reads `album.band.ref.id` or `button.link.target` without asking whether the
field is there.** Such code met an id that led to a 404 before; it now meets a missing field. Code
that already handles an empty field needs no change.
