// The media library on grundtone's media parts (US-R270-R290): the grid's
// tiles and selection, files dropped on the library with a row per upload and
// a retry unless the file can never be accepted, and files dragged onto a folder.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { MEDIA_DRAG_MIME } from '@grundtone/vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { useAssetPictures } from '~/composables/useAssetPictures'
import type { MediaAsset, MediaFolder } from '~/utils/media'
import { album, band, text } from '../../../test/fake'

stubNuxt()

const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-')
function asset(i: number, over: Partial<MediaAsset> = {}): MediaAsset {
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
    copyright: '',
    focus: null,
    tags: [],
    createdAt: '',
    updatedAt: '',
    url: `/_assets/a${i}.jpg`,
    ...over,
  }
}
const pdf = asset(2, { kind: 'file', mime: 'application/pdf', filename: `${slug(album(0).title)}.pdf`, width: null, height: null, sizeBytes: 512 })
const folders: MediaFolder[] = [{ id: 'f1', name: album(1).title, count: 0 }]
const rules = { maxBytes: 1024 * 1024, allowedTypes: [], requireAlt: false }

const api = {
  assetPreview: vi.fn(async (_id: string) => new Blob(['picture'])),
  listFolders: vi.fn(async () => folders),
  listAssets: vi.fn(async () => ({ assets: [asset(0, { focus: { x: 0.72, y: 0.35 } }), asset(1), pdf], total: 3, nextCursor: null, rules })),
  uploadAsset: vi.fn(async (file: File, _folder: string | null, progress: (f: number) => void) => {
    progress(0.5)
    return asset(5, { id: "a9", filename: file.name })
  }),
  patchAsset: vi.fn(async (id: string, patch: { folderId: string | null }) => asset(Number(id.slice(1)), { folderId: patch.folderId })),
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useAssetPictures', useAssetPictures)

const MediaLibrary = (await import('./MediaLibrary.vue')).default
const MediaFolderList = (await import('./MediaFolderList.vue')).default

function make(props: Record<string, unknown> = {}) {
  return mount(MediaLibrary, {
    props,
    global: { plugins: [plugins], components: { MediaFolderList, MediaDetails: { name: 'MediaDetails', props: ['asset'], emits: ['changed', 'removed', 'close'], template: '<aside class="details">{{ asset.filename }}</aside>' } } },
    attachTo: document.body,
  })
}

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  for (const f of Object.values(api)) f.mockClear()
})

describe('the grid', () => {
  it('draws a tile per file: the name, the size line, an image cropped round its focus point', async () => {
    const w = make()
    await flushPromises()
    const tiles = w.findAll('.gt-media-tile')
    expect(tiles.map((t) => t.find('.gt-media-tile__name').text())).toEqual([asset(0).filename, asset(1).filename, pdf.filename])
    expect(tiles[0]!.find('.gt-media-tile__meta').text()).toBe('1.5 MB · 1600×900')
    expect(tiles[0]!.get<HTMLImageElement>('img').element.style.objectPosition).toBe('72% 35%')
    expect(tiles[2]!.find('.ml__ext').text()).toBe('PDF')
    w.unmount()
  })

  it('draws the pictures of files in the bin from the API', async () => {
    const page = { assets: [asset(0, { deletedAt: '2026-12-01T10:00:00Z' })], total: 1, nextCursor: null, rules }
    api.listAssets.mockResolvedValueOnce(page)
    const w = make()
    await flushPromises()
    expect(w.get('.gt-media-tile img').attributes('src')).toMatch(/^blob:/)
    w.unmount()
  })

  it('opens the details of the file selected in browse mode', async () => {
    const w = make()
    await flushPromises()
    await w.findAll('.gt-media-tile')[1]!.trigger('click')
    expect(w.find('.details').text()).toBe(asset(1).filename)
    w.unmount()
  })

  it('picks files in choose mode, and only of the kind asked for', async () => {
    const w = make({ mode: 'choose', kind: 'image', multiple: true })
    await flushPromises()
    const tiles = w.findAll('.gt-media-tile')
    expect(tiles[2]!.attributes('aria-disabled')).toBe('true')
    await tiles[0]!.trigger('click')
    await tiles[1]!.trigger('click', { metaKey: true, ctrlKey: true })
    await w.findAll('button').find((b) => b.text() === 'Choose')!.trigger('click')
    expect(w.emitted('choose')?.[0]?.[0]).toEqual([expect.objectContaining({ id: 'a0' }), expect.objectContaining({ id: 'a1' })])
    w.unmount()
  })

  it('keeps the file on screen when another one is removed late', async () => {
    const w = make()
    await flushPromises()
    await w.findAll('.gt-media-tile__name')[1]!.trigger('click')
    await flushPromises()
    expect(w.get('.details').text()).toBe(asset(1).filename)
    w.getComponent({ name: 'MediaDetails' }).vm.$emit('removed', asset(0))
    await flushPromises()
    expect(w.get('.details').text()).toBe(asset(1).filename)
    expect(w.findAll('.gt-media-tile')).toHaveLength(2)
    w.getComponent({ name: 'MediaDetails' }).vm.$emit('removed', asset(1))
    await flushPromises()
    expect(w.find('.details').exists()).toBe(false)
    w.unmount()
  })
})

describe('upload', () => {
  const drop = async (w: ReturnType<typeof make>, files: File[], on = '.gt-drop-zone') => {
    const dataTransfer = { files, types: ['Files'], items: files.map((f) => ({ kind: 'file', type: f.type, getAsFile: () => f })), dropEffect: 'none' }
    const zone = w.get(on)
    for (const type of ['dragenter', 'dragover', 'drop']) {
      const e = new Event(type, { bubbles: true, cancelable: true })
      Object.defineProperty(e, 'dataTransfer', { value: dataTransfer })
      zone.element.dispatchEvent(e)
    }
    await flushPromises()
  }

  it('uploads files dropped on the library, a row each, and refuses one over the limit before sending it', async () => {
    const w = make()
    await flushPromises()
    const small = new File(['x'], `${slug(band(3).name)}.png`, { type: 'image/png' })
    const big = new File([new Uint8Array(2 * 1024 * 1024)], `${slug(band(4).name)}.png`, { type: 'image/png' })
    await drop(w, [small, big])
    expect(api.uploadAsset).toHaveBeenCalledTimes(1)
    expect(api.uploadAsset.mock.calls[0]![0]).toBe(small)
    const rows = w.findAll('.gt-file-upload__upload').map((r) => r.text())
    expect(rows.find((r) => r.includes(small.name))).toContain('Uploaded')
    // The project's limit does not change by trying again, so the row has no retry.
    expect(rows.find((r) => r.includes(big.name))).toContain('Larger than 1.0 MB, the limit for this project.')
    expect(w.findAll('button').some((b) => b.text().startsWith('Try again'))).toBe(false)
    w.unmount()
  })

  it('uploads a file once wherever it is dropped: on the upload box, beside it, or on the grid', async () => {
    const w = make({ startUpload: true })
    await flushPromises()
    const file = new File(['x'], `${slug(band(3).name)}.png`, { type: 'image/png' })
    for (const [i, on] of ['.gt-file-upload__dropzone', '.ml__upload', '.ml__grid'].entries()) {
      await drop(w, [file], on)
      expect(api.uploadAsset, on).toHaveBeenCalledTimes(i + 1)
      expect(w.find('.gt-drop-zone--dragging').exists()).toBe(false)
    }
    w.unmount()
  })

  it('opens the file picker on Upload, and puts the rows away on Clear list', async () => {
    const w = make()
    await flushPromises()
    const picker = vi.spyOn(w.get<HTMLInputElement>('input[type="file"][hidden]').element, 'click')
    await w.findAll('button').find((b) => b.text() === 'Upload')!.trigger('click')
    expect(picker).toHaveBeenCalledTimes(1)
    await drop(w, [new File(['x'], `${slug(band(3).name)}.png`, { type: 'image/png' })])
    await w.findAll('button').find((b) => b.text() === 'Clear list')!.trigger('click')
    expect(w.find('.gt-file-upload').exists()).toBe(false)
    w.unmount()
  })

  it('asks for the alt text of each uploaded image without it, one at a time (US-R275)', async () => {
    const w = make()
    await flushPromises()
    const images = [0, 1, 2].map((i) => asset(i, { id: `n${i}`, alt: '' }))
    for (const a of images) api.uploadAsset.mockResolvedValueOnce(a)
    await drop(w, images.map((a) => new File(['x'], a.filename, { type: a.mime })))
    const details = () => w.getComponent({ name: 'MediaDetails' })
    expect(details().text()).toBe(images[0]!.filename)
    details().vm.$emit('changed', { ...images[0]!, alt: text(0) })
    await flushPromises()
    expect(details().text()).toBe(images[1]!.filename)
    details().vm.$emit('close')
    await flushPromises()
    expect(details().text()).toBe(images[2]!.filename)
    details().vm.$emit('close')
    await flushPromises()
    expect(w.find('.details').exists()).toBe(false)
    w.unmount()
  })

  it('checks a file dropped before the project\'s rules are known once they are (US-R274)', async () => {
    let known!: () => void
    const page = await api.listAssets()
    api.listAssets.mockReturnValueOnce(new Promise((done) => (known = () => done(page))))
    const w = make()
    await drop(w, [new File([new Uint8Array(2 * 1024 * 1024)], `${slug(band(4).name)}.png`, { type: 'image/png' })])
    known()
    await flushPromises()
    expect(api.uploadAsset).not.toHaveBeenCalled()
    expect(w.get('.gt-file-upload__upload').text()).toContain('Larger than 1.0 MB, the limit for this project.')
    w.unmount()
  })

  it.each([
    [{ code: 'too_large', error: 'the file is larger than 1 MB', maxBytes: 1024 * 1024 }, 'Larger than 1.0 MB, the limit for this project.'],
    [{ code: 'type_not_allowed', error: 'this type of file is not allowed', allowed: ['image/png'] }, 'This type of file is not allowed in this project.'],
  ])('says it in its own words when the rules could not be read and the server refuses', async (data, say) => {
    api.listAssets.mockRejectedValueOnce(new Error('down'))
    const w = make()
    await flushPromises()
    api.uploadAsset.mockRejectedValueOnce({ data })
    await drop(w, [new File(['x'], `${slug(band(4).name)}.png`, { type: 'image/png' })])
    expect(w.get('.gt-file-upload__upload').text()).toContain(say)
    w.unmount()
  })

  it('sends a refused file again on Try again', async () => {
    const w = make()
    await flushPromises()
    api.uploadAsset.mockRejectedValueOnce(Object.assign(new Error('down'), { statusCode: 503 }))
    await drop(w, [new File(['x'], `${slug(band(5).name)}.png`, { type: 'image/png' })])
    await w.findAll('button').find((b) => b.text().startsWith('Try again'))!.trigger('click')
    await flushPromises()
    expect(api.uploadAsset).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('takes no drop for a Viewer', async () => {
    const w = make({ canEdit: false })
    await flushPromises()
    await drop(w, [new File(['x'], 'x.png', { type: 'image/png' })])
    expect(api.uploadAsset).not.toHaveBeenCalled()
    w.unmount()
  })
})

describe('folders', () => {
  it('goes back to All media when the folder it was given is gone', async () => {
    const w = make({ folder: 'gone' })
    await flushPromises()
    expect(w.emitted('update:folder')?.at(-1)).toEqual([null])
    w.unmount()
  })

  it('moves the files dragged onto a folder', async () => {
    const w = make()
    await flushPromises()
    const row = w.findAll('.gt-folder-list a, .gt-folder-list button').find((r) => r.text().includes(folders[0]!.name))!
    const data = new Map([[MEDIA_DRAG_MIME, JSON.stringify({ ids: ['a0', 'a1'] })]])
    const dataTransfer = { types: [MEDIA_DRAG_MIME], getData: (k: string) => data.get(k) ?? '', dropEffect: 'none' }
    for (const type of ['dragover', 'drop']) {
      const e = new Event(type, { bubbles: true, cancelable: true })
      Object.defineProperty(e, 'dataTransfer', { value: dataTransfer })
      row.element.dispatchEvent(e)
    }
    await flushPromises()
    expect(api.patchAsset.mock.calls.map((c) => c.slice(0, 2))).toEqual([
      ['a0', { folderId: 'f1' }],
      ['a1', { folderId: 'f1' }],
    ])
    w.unmount()
  })
})
