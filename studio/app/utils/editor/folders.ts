// Folders of pages (US-R110, US-R123): an address is the folder's address and
// one more part, and the page tree is folders in folders.
import type { PageFolder, TreeItem } from './types'

/** The folder's part of an address, '' at the top level, and the last part. */
export function splitSlug(slug: string): { folder: string; last: string } {
  const i = slug.lastIndexOf('/')
  return { folder: slug.slice(0, Math.max(i, 0)), last: slug.slice(i + 1) }
}
export const lastPart = (slug: string) => splitSlug(slug).last
export const joinSlug = (folder: string, last: string) => (folder ? `${folder}/${last}` : last)

/** An address in a URL: each part encoded, its slashes kept. */
export const encodeSlug = (slug: string) => slug.split('/').map(encodeURIComponent).join('/')

/** How deep folders go. */
export const MAX_DEPTH = 3
export const depthOf = (f: PageFolder) => f.path.split('/').length

/** The folder and the ones it is in, the outermost first. */
export function trailOf(folders: PageFolder[], id: string | null | undefined): PageFolder[] {
  const trail: PageFolder[] = []
  for (let f = folders.find((x) => x.id === id); f && !trail.includes(f); f = folders.find((x) => x.id === f!.parentId)) trail.unshift(f)
  return trail
}

/** What the folder is called with the ones it is in. */
export const fullName = (folders: PageFolder[], f: PageFolder) => trailOf(folders, f.id).map((x) => x.name).join(' / ')

/** The published pages in the folder and in every folder below it. */
export const publishedBelow = (folders: PageFolder[], f: PageFolder) =>
  folders.filter((x) => trailOf(folders, x.id).includes(f)).reduce((n, x) => n + x.published, 0)

/** What the top level, or a folder, holds: folders first, then pages, by name. */
export interface Level {
  folders: { folder: PageFolder; level: Level }[]
  pages: TreeItem[]
}

/** The tree. `holding` leaves out the folders with no page in them, for a list
 *  that was searched. A page whose folder is not known is at the top. */
export function levelsOf(folders: PageFolder[], pages: TreeItem[], { holding = false, language = 'en' } = {}): Level {
  const byName = new Intl.Collator(language, { numeric: true, sensitivity: 'base' }).compare
  const known = new Set(folders.map((f) => f.id))
  const level = (id: string | null): Level => ({
    folders: folders
      .filter((f) => f.parentId === id)
      .sort((a, b) => byName(a.name, b.name))
      .map((folder) => ({ folder, level: level(folder.id) }))
      .filter((f) => !holding || f.level.pages.length || f.level.folders.length),
    pages: pages.filter((p) => (p.folderId && known.has(p.folderId) ? p.folderId : null) === id).sort((a, b) => byName(a.title, b.title)),
  })
  return level(null)
}
