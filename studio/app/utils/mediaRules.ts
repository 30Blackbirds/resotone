// The project's rules for files as a person types and reads them (US-R314):
// "50 MB" and "jpg, png", where the API has bytes and MIME types.
import type { MediaAsset, MediaRules } from './media'

const EXTENSIONS: Readonly<Record<string, string>> = { 'image/jpeg': 'jpg', 'audio/mpeg': 'mp3' }
/** The short name of a type: "jpg" for image/jpeg. */
export const typeName = (mime: string) => EXTENSIONS[mime] ?? mime.split('/').pop()!
/** The type a person means by "jpg", ".JPEG" or "image/jpeg", of those there are. */
export function typeNamed(text: string, of: readonly string[]): string | undefined {
  const name = text.trim().toLowerCase().replace(/^\./, '')
  return of.find((mime) => mime === name || typeName(mime) === name || mime.endsWith(`/${name}`))
}

const UNITS: Readonly<Record<string, number>> = { kb: 1024, mb: 1024 ** 2, gb: 1024 ** 3 }
/** The bytes of "50 MB", "1,5 MB" or "50", which is megabytes; null when it is
 *  no size. */
export function parseSize(text: string): number | null {
  const [, number, unit = 'mb'] = /^\s*(\d+(?:[.,]\d+)?)\s*(kb|mb|gb)?\s*$/i.exec(text) ?? []
  const bytes = number ? Math.round(Number(number.replace(',', '.')) * UNITS[unit.toLowerCase()]!) : 0
  return bytes || null
}

/** Which of the rules a file breaks: rules are for new files, so those that
 *  were there before them stay and are marked. */
export function brokenRules(a: Pick<MediaAsset, 'sizeBytes' | 'mime'>, rules: MediaRules): ('size' | 'type')[] {
  const broken: ('size' | 'type')[] = []
  if (rules.maxBytes > 0 && a.sizeBytes > rules.maxBytes) broken.push('size')
  if (rules.allowedTypes.length && !rules.allowedTypes.includes(a.mime)) broken.push('type')
  return broken
}
