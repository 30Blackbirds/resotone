// The preview address picker (US-R312). The choice is the person's own, kept
// in this browser per project, and never changes the project's settings.

import { encodeSlug } from '~/utils/editor/folders'

export interface PreviewAddress {
  name: string
  url: string
}

const key = (project: string) => `resotone.previewAddress.${project}`

/** The chosen address, or the first one; null with none. */
export function chosenAddress(addresses: PreviewAddress[], project: string, store: Storage | null = globalThis.localStorage ?? null): PreviewAddress | null {
  if (!addresses.length) return null
  const name = store?.getItem(key(project))
  return addresses.find((a) => a.name === name) ?? addresses[0]!
}

export function chooseAddress(name: string, project: string, store: Storage | null = globalThis.localStorage ?? null): void {
  store?.setItem(key(project), name)
}

/** Fills {path}, {type}, {slug} and {token}. The token goes only where the
 *  template asks for it; a key never does (US-R375). */
export function fillAddress(url: string, v: { path?: string; type?: string; slug?: string; token?: string }): string {
  return url
    .replaceAll('{path}', encodeURIComponent(v.path ?? '/'))
    .replaceAll('{type}', encodeURIComponent(v.type ?? ''))
    .replaceAll('{slug}', encodeSlug(v.slug ?? ''))
    .replaceAll('{token}', encodeURIComponent(v.token ?? ''))
}
