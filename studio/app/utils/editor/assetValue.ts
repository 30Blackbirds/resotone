// The stored value of an asset field, and of each file in a gallery: the
// file's id, or {asset, alt} when older content keeps its own alt text beside
// the image. Alt text is written on the file now (US-R282); one of its own is
// kept, and delivered, until the person takes it away.
import type { AssetPatch } from '~/utils/media'

/** One text for every language, or one per language. */
export type OwnAlt = string | Record<string, string>

export function assetIdOf(value: unknown): string {
  if (typeof value === 'string') return value
  return (value as { asset?: string } | null | undefined)?.asset ?? ''
}

export function ownAltOf(value: unknown): OwnAlt | null {
  const alt = (value as { alt?: unknown } | null | undefined)?.alt
  if (typeof alt === 'string') return alt.trim() ? alt : null
  if (!alt || typeof alt !== 'object') return null
  const texts = Object.entries(alt).filter((e): e is [string, string] => typeof e[1] === 'string' && !!e[1].trim())
  return texts.length ? Object.fromEntries(texts) : null
}

/** The own alt text to show: the main language's, or the first there is. */
export const ownAltText = (alt: OwnAlt, main: string): string => (typeof alt === 'string' ? alt : (alt[main] ?? Object.values(alt)[0]!))

/** The change that writes an own alt text on the file instead. */
export function ownAltPatch(alt: OwnAlt, main: string): AssetPatch {
  if (typeof alt === 'string') return { alt }
  const { [main]: mainText, ...others } = alt
  return { ...(mainText ? { alt: mainText } : {}), ...(Object.keys(others).length ? { altTexts: others } : {}) }
}

export interface FileCount {
  n: number
  fewest: number
  most?: number
  missing: number
  over: number
}

/** How many files a gallery holds against its Fewest and Most, counted as the
 *  API does (internal/schema/rules.go fileCount). null when nothing limits it,
 *  or no number can meet both. */
export function countOf(values: unknown[], fewest = 0, most?: number): FileCount | null {
  if ((fewest <= 0 && most === undefined) || (most !== undefined && (most < 0 || fewest > most))) return null
  const n = values.filter(assetIdOf).length
  return { n, fewest: Math.max(0, fewest), most, missing: Math.max(0, fewest - n), over: Math.max(0, n - (most ?? n)) }
}
