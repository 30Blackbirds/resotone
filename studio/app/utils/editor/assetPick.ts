// Choosing the file of an asset field through the media library (US-R290).
// A field with no file opens straight on the upload; a cancel changes nothing.
import type { MediaPickOptions } from '~/composables/useMediaOverlay'
import { kindOf, type KindFilter, type MediaAsset } from '~/utils/media'

export type OpenLibrary = (o: MediaPickOptions) => Promise<MediaAsset[] | null>

/** The chosen asset, or null when the person cancelled or chose nothing. */
export async function pickAsset(open: OpenLibrary, current: string, kind: KindFilter = ''): Promise<MediaAsset | null> {
  const picked = await open({ kind, multiple: false, startUpload: !current })
  return picked?.[0] ?? null
}

/** Whether alt text must be written before the file is used: it is an image
 *  without any, and the field or the project requires it. The project is only
 *  asked when that decides; an answer that does not come does not stop the
 *  choice, since the API checks again when the draft is saved. */
export async function needsAlt(a: MediaAsset, fieldRule: boolean, projectRule: () => Promise<boolean>): Promise<boolean> {
  if (kindOf(a.mime) !== 'image' || a.alt.trim()) return false
  return fieldRule || (await projectRule().catch(() => false))
}
