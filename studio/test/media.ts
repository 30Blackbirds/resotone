// A file in the media library, as the API gives it: an image named and
// described from the shared fake data.
import type { MediaAsset } from '../app/utils/media'
import { band, text } from './fake'

export const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-')

export function image(i: number, over: Partial<MediaAsset> = {}): MediaAsset {
  return {
    id: `a${i}`,
    kind: 'image',
    filename: `${slug(band(i).name)}.jpg`,
    mime: 'image/jpeg',
    sizeBytes: 1.5 * 1024 * 1024,
    width: 1600,
    height: 900,
    folderId: null,
    alt: text(i),
    altTexts: {},
    decorative: false,
    variantsFailed: false,
    copyright: '',
    focus: null,
    tags: [],
    createdAt: '',
    updatedAt: '',
    url: `/_assets/a${i}.jpg`,
    ...over,
  }
}

export const document = (i: number, over: Partial<MediaAsset> = {}) =>
  image(i, { kind: 'file', mime: 'application/pdf', filename: `${slug(band(i).name)}.pdf`, width: null, height: null, sizeBytes: 512, alt: '', ...over })
