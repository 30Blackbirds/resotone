// What the delivery API answers with (docs/api/openapi.yaml). types.test.ts
// fails when the two are not the same.

/** A page, an entry or the global settings, in one language. */
export interface Page<Data = Record<string, unknown>> {
  id: string
  type: string
  /** The address it has now. It differs from the one asked for when the page has moved. */
  slug: string
  locale: string
  version: number
  /** Always `published`, except in a draft. */
  status: 'published' | 'changed' | 'draft'
  publishedAt?: string
  updatedAt?: string
  tags?: string[]
  /** The fields by name. A link, a reference or a file that is gone is left out. */
  data: Data
  components?: Component[]
  /** True when a text is in the default language, as it has none in this one. */
  localeFallback?: boolean
}

/** A component of a page. `_type` is its name, and the rest are its fields. */
export interface Component {
  _type: string
  /** Tells two components of one type apart. */
  _key?: string
  [field: string]: unknown
}

/** A link field. Read `page` for a page, and `href` for the others. */
export interface Link {
  kind: 'page' | 'url' | 'email' | 'asset'
  target: string
  newTab?: boolean
  href?: string
  page?: { id: string; type: string; slug: string }
}

/** A file. What is only known of some files, such as the size of an image, can be left out. */
export interface Asset {
  id: string
  url: string
  kind: 'image' | 'document' | 'video' | 'audio'
  mime: string
  /** The name of the file. */
  title: string
  /** The alt text in the language asked for, "" when it has none. */
  alt: string
  /** Images only: true for one that needs no alt text. */
  decorative?: boolean
  copyright: string
  /** What a crop keeps in sight, from 0 (left, top) to 1. */
  focus?: { x: number; y: number }
  width?: number
  height?: number
  sizeBytes?: number
  /** Ready `srcset` values, when Resotone serves the image itself. */
  srcset?: { avif?: string; webp: string }
}

/** A rich text: Portable Text, which the `@portabletext` packages draw. */
export type RichText = {
  _type: string
  _key?: string
  style?: string
  listItem?: string
  level?: number
  markDefs?: { _type: string; _key: string; [field: string]: unknown }[]
  children?: { _type: string; _key?: string; text?: string; marks?: string[] }[]
  asset?: Asset
  [field: string]: unknown
}[]
