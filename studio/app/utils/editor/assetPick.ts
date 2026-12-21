// Choosing the file of an asset field through the media library (US-R290).
// A field with no file opens straight on the upload; a cancel changes nothing.
import type { MediaPickOptions } from '~/composables/useMediaOverlay'
import type { KindFilter, MediaAsset } from '~/utils/media'

export type OpenLibrary = (o: MediaPickOptions) => Promise<MediaAsset[] | null>

/** The chosen asset, or null when the person cancelled or chose nothing. */
export async function pickAsset(open: OpenLibrary, current: string, kind: KindFilter = ''): Promise<MediaAsset | null> {
  const picked = await open({ kind, multiple: false, startUpload: !current })
  return picked?.[0] ?? null
}
