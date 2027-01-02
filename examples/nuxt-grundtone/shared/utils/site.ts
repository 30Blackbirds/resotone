import type { Asset } from '@resotone/nuxt'

/** A menu item, as Resotone delivers it. */
export interface MenuItem {
  label: string
  kind: 'page' | 'url'
  page?: { type: string; slug: string }
  url?: string
  newTab?: boolean
}

/** What is the same on every page. An editor changes it under Global settings in Studio. */
export interface Site {
  siteName?: string
  description?: string
  footerText?: string
  shareImage?: Asset
  header: MenuItem[]
  footer: MenuItem[]
}
