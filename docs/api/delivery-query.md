# Querying the delivery list

`GET /delivery/v1/{type}` lists the published documents of a type. Five optional query
parameters select, order and count them. Without any of them the response is what it always
was.

| Parameter | Value | Effect |
| --- | --- | --- |
| `filter` | an expression, below | keep the documents that satisfy it |
| `tag` | `press`, repeated or with commas | keep the documents that have every one of the tags; see "Tags" |
| `sort` | `field,-field:nullsfirst,…` | order the list; replaces the default order |
| `offset` | `0`–`100000` | skip this many documents of the filtered, sorted list |
| `total` | `true` | add `total`: how many documents the filter selects |
| `fields` | `title,excerpt,links.label` or `*` | return each item as the document envelope, cut to these fields |
| `expand` | `category,items.product` | add the referenced documents to the response (needs `fields` on a list) |
| `limit` | `1`–`200` | page size, as before (default 200) |
| `cursor` | the `nextCursor` of the previous page | as before; see "Paging" |
| `locale` | e.g. `da` | as before; also the language `filter` and `sort` read i18n fields in |

Everything is checked before a query runs: a field the schema does not declare, an operator
the field's kind does not take, a value of the wrong kind or a filter over the size limits
is a `400` with a message that names the problem. A filter is never ignored — an ignored
filter would answer with every document.

```bash
# Danish posts in a category, newest event first, 20 per page, with the total
curl -G "$RESOTONE/delivery/v1/post" \
  -H "Authorization: Bearer $RESOTONE_DELIVERY_KEY" \
  --data-urlencode 'filter=lang == "da" and category.slug == "release"' \
  --data-urlencode 'sort=-publishedAt' \
  --data-urlencode 'limit=20' --data-urlencode 'total=true'
```

## `filter`

A filter is a boolean expression. Values: `"strings"` (or `'strings'`; a backslash makes the
next character literal), numbers, `true`, `false`, and `null` (only with `==`/`!=`).

| Condition | Meaning |
| --- | --- |
| `field == value` | equal |
| `field != value` | **not** equal: also true where the field is missing |
| `field < value`, `<=`, `>`, `>=` | ordering, for text, numbers, dates and datetimes |
| `field in [a, b]` / `field not in [a, b]` | equal to any (at most 50 values) / to none |
| `field prefix "x"` / `field contains "x"` | text starts with / holds `x`; case-sensitive, no wildcards |
| `field defined` / `field not defined` | has a value / has none |
| `field == null` / `field != null` | the same as `not defined` / `defined` |
| `not X`, `X and Y`, `X or Y`, `( … )` | `not` binds tightest, then `and`, then `or` |

`not in`, `not prefix`, `not contains` and `not defined` negate their condition, so each is
true where the field is missing. Keywords (`and or not in prefix contains defined true false
null`) are case-insensitive and cannot be the first part of a field name.

### Fields

A path is the field names joined with `.`.

* **Top-level fields** of the type, by their schema name: `kind`, `order`, `day`.
* **Document properties**: `id`, `slug` (the whole address, with the folders of a page in one), `title`, `publishedAt`, `updatedAt`, `createdAt`.
* **Through a reference**: `category.slug`, `category.label`. The condition is on the document
  the reference names, and only if that document is published, not deleted, of the declared
  type and in the same tenant. A reference to a draft, to a deleted document or to another
  tenant's document matches nothing.
* **Through an array of objects**: `links.label`. The condition holds if **any** item satisfies
  it. A path may combine them (`links.target.slug`), up to three arrays or references.
* **A list of strings** (`tags`) is a leaf: `tags == "go"` holds if any element is `go`.
* A **reference** or **asset** field itself compares as the stored id: `category == "<uuid>"`.
* **Rich text and blocks** can only be tested with `defined`. A list or blocks field is
  `defined` when it has at least one element.

What a condition compares, by field kind:

| Field kind | Compared as | Operators |
| --- | --- | --- |
| `string`, `text`, `url`, `enum` | text, exact bytes | `== in < <= > >= prefix contains defined` |
| `number` | number | `== in < <= > >= defined` |
| `boolean` | boolean | `== in defined` |
| `date` | text `YYYY-MM-DD` | `== in < <= > >= prefix defined` (`prefix "2026-03"` works) |
| `datetime` | an instant: `"2026-03-10T08:00:00Z"`, any offset; a bare date means midnight UTC | `== in < <= > >= defined` |
| `reference`, `asset` | the id | `== in defined` |

An `enum` value that is not one of its options is a `400`, so a typo cannot silently match
nothing. Ordering text uses the database's collation, so keep sorted text to one script if
the exact order matters.

### Negation and missing values

`!=` is exactly the negation of `==`: where the field is missing, `==` is false, so `!=` is
true. Over an array it means "no item is equal": `links.label != "Home"` selects the
documents with no such item, including those with no links. A filter that needs "has a value
and it is not X" says so: `kind defined and kind != "news"`.

### Internationalised fields

An i18n field is read in the request's `locale`, and if it has no value there, in the server's
default locale (the same fallback a document's body gets). `headline == "First"` with
`locale=en` matches a document whose English headline is `First`.

### Limits

A filter is at most 2048 bytes, 25 conditions and 6 levels of parentheses, a list holds at most
50 values and a path crosses at most 3 arrays or references.

## Tags

`tag=press` keeps the documents with the tag `press`. With several tags, `tag=press&tag=tour` or
`tag=press,tour`, a document must have all of them. It can be combined with everything else here.

* A tag is given by its technical name, not by the name people see in Studio.
* A tag no document has gives an empty list. Something that cannot be a tag name is a `400`.
* Tags are not part of a draft: one that is put on a published document is served at once. When
  a tag is renamed or deleted in Studio the old name finds nothing from then on, and
  [no webhook is sent](../webhooks.md#events).

## `sort`

`sort=-order,title` sorts by `order` descending, then `title` ascending. Fields are top-level
fields of the type or document properties (`slug`, `title`, `publishedAt`, …); a list, a
reference, an asset, rich text or a blocks field cannot be sorted. At most 4 fields.

**Missing values sort last, whichever direction.** A document with no `order` follows every
document that has one in both `order` and `-order`. Add `:nullsfirst` to put them first
(`-order:nullsfirst`; `:nullslast` is the default, spelled out). Documents with equal keys are
ordered by id, so a page boundary never moves between requests.

Without `sort`, the order is as before: most recently published first, a document with no
publish date last.

## Paging

* `limit` is the page size, at most 200, as before.
* **Default order** (no `sort`, no `offset`): the response has `nextCursor` while more
  documents follow; pass it back as `cursor`. A filter may be combined with a cursor; send the
  same filter on every page.
* **With `sort` or `offset`**: the response has `nextOffset` while more follow; pass it back as
  `offset` with the same `filter` and `sort`. A request that mixes `cursor` with `sort` or
  `offset` is a `400`, because a cursor is a position in the default order.
* `truncated` is `true` whenever another page follows, as before.
* `total=true` adds `total`, the size of the whole filtered list. It costs a second query, so
  ask for it once, not on every page. A page past the end is an empty `items` list.

`offset` skips rows the database still reads, so it is capped at 100000. Narrow the list with
a filter before paging deep.

## `fields`

Without `fields`, a list item is a summary (`id`, `slug`, `type`, `title`, `updatedAt`, and a
few optional properties), and a site that needs more fetches each document. With `fields`, an
item is **the document's envelope** — `id`, `type`, `slug`, `locale`, `status`, `updatedAt`,
`version`, `publishedAt`, `data`, `components` — exactly as `GET /delivery/v1/{type}/{slug}` returns it, with `data` and
`components` limited to the fields named. One request then carries what the page needs.

```text
fields=title,excerpt,coverImage      three fields in data
fields=title,body                    body is the type's blocks field, so components is included
fields=links.label,links.url         inside each item of an array of objects
fields=*                             every field: the whole document
```

* A name is a top-level field of the type, or `title`. `id`, `type`, `slug`, `locale`,
  `version`, `status`, `updatedAt` and `publishedAt` are always present and are not selected.
* A dotted path selects inside the items of an array of objects; the items keep their `_key`
  and `_type`. Naming the whole field and a path into it keeps the whole field.
* A name the schema does not declare is a `400`. At most 50 names, 1024 bytes.
* A field that is not selected is not resolved either, so a narrow selection is cheaper than
  a full one. `localeFallback` then speaks only for the fields returned.
* The single-document routes (`/delivery/v1/{type}/{slug}`, `/delivery/v1/by-id/{type}/{id}`)
  take the same `fields`. Without it they answer as before, with the same ETag.

## `expand`

A [reference field](links-and-references.md) is delivered as
`{"ref": {"type": "category", "id": "…", "slug": "news"}}`. `expand` names the
references to resolve; each then also carries the referenced document, as the envelope its own
route returns:

```json
"category": {
  "ref": { "type": "category", "id": "0b7c…", "slug": "news" },
  "document": { "id": "0b7c…", "type": "category", "slug": "news", "locale": "da",
                "status": "published", "updatedAt": "…",
                "version": 3, "publishedAt": "…", "data": { "title": "News", "label": "News" } }
}
```

`ref` stays as it was, so code that reads it keeps working. In a field that takes several documents
each one gets its `document`.

```text
expand=category                          a reference field of the document
expand=links.target                      a reference inside the items of an array of objects
expand=category.parent                   a reference of the expanded document (category is expanded too)
expand=productBoxes.product.offers.shop  array -> reference -> array -> reference
expand=category,links.target             several paths
```

* A path names fields: arrays of objects are passed through, every reference on the path is
  expanded, and the path ends at a reference. A name the schema does not declare, a field that
  is not a reference, or a path that ends at a list is a `400`.
* A reference that takes several content types is followed to each of them. A name on the path is
  right when one of the types has it; a document of a type without it is given without it. The same
  goes for `fields`.
* **Depth:** a path follows at most **4** references. A fifth is a `400`.
* **Cycles:** a document is not expanded inside itself. Where a chain of references returns to a
  document already being expanded, that reference keeps only its `ref`.
* **Size:** one request expands at most **500** distinct documents, counted over every item of a
  list. A request that needs more is a `400`, never a partly expanded response; lower `limit`,
  add a `filter`, or expand less. A document referred to from many places is read once.
* **What is expanded:** only a published, not-deleted document of a type the field declares,
  in the caller's tenant. A reference to a draft, to a deleted document or to another tenant's
  document is left out, with or without `expand`. One to a document of another type keeps only its
  `ref`.
* **With `fields`:** a path into an expanded reference selects among that document's fields:
  `expand=category&fields=title,category.label`. A reference that `fields` leaves out is not
  expanded. Selecting inside a reference that is not in `expand` is a `400`.
* **On a list** `expand` needs `fields`, because a summary item holds no references.
* **On `course`**, an `expand` that contains `modules` keeps its older meaning: `modules` is
  replaced by the module and lesson tree. Other types, and other fields, use the rules above.
* A reference inside a blocks field (`components`) is not expanded.

## Examples

```text
# upcoming shows, soonest first (a date or a datetime field)
filter=date >= "2026-12-01"          sort=date

# releases of a kind, in a hand-set order, unordered ones last
filter=kind in ["album", "ep"]       sort=order,-releaseDate

# posts in either language that carry a tag, through a reference and an array
filter=tags == "go" and (category.slug == "news" or links.target.slug == "news")

# documents missing a field
filter=cover not defined

# the second page of 20
sort=-publishedAt  limit=20  offset=20  total=true

# a post with its category and, per product box, the product, its offers and each offer's shop
expand=category,productBoxes.product.offers.shop

# a blog index in one request: the fields the cards show, newest first
filter=lang == "da"  sort=-publishedAt  fields=title,excerpt,coverImage,category
```

## What this does not do

* It reads published documents only, and the document's current content: an edit to a
  published document is visible at once.
* It does not search inside rich text or blocks, and `contains` is a substring test, not a
  full-text search.
* `expand` reads the referenced documents one by one (each at most once per request). It is
  meant for a build, not for a hot path.
