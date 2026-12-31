// The media library on grundtone's media parts (US-R270-R290): the grid's
// tiles and selection, files dropped on the library with a row per upload and
// a retry unless the file can never be accepted, and files dragged onto a folder.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { GTBulkActionBar, GTConfirmDialog, GTSelect, MEDIA_DRAG_MIME } from '@grundtone/vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { useAssetPictures } from '~/composables/useAssetPictures'
import type { ListQuery, MediaAsset, MediaFolder } from '~/utils/media'
import { album, band, text } from '../../../test/fake'
import { document as document_, image as asset, slug } from '../../../test/media'

stubNuxt()

/** Grundtone's own rule for a selector, as it is written in its stylesheet. */
const css = readFileSync(join(__dirname, '../../../node_modules/@grundtone/vue/dist/index.css'), 'utf8').split('}')
const grundtone = (selector: string) => css.find((rule) => rule.startsWith(selector))

const pdf = document_(2)
const folders: MediaFolder[] = [{ id: 'f1', name: album(1).title, count: 0 }]
const rules = { maxBytes: 1024 * 1024, allowedTypes: [], requireAlt: false }

const api = {
  getAsset: vi.fn(async (id: string) => asset(Number(id.slice(1)), { folderId: 'f1' })),
  assetPreview: vi.fn(async (_id: string) => new Blob(['picture'])),
  listFolders: vi.fn(async () => folders),
  listAssets: vi.fn(async (_q?: ListQuery) => ({ assets: [asset(0, { focus: { x: 0.72, y: 0.35 } }), asset(1), pdf], total: 3, nextCursor: null, rules })),
  uploadAsset: vi.fn(async (file: File, _folder: string | null, progress: (f: number) => void, _keep?: boolean) => {
    progress(0.5)
    return asset(5, { id: "a9", filename: file.name })
  }),
  deleteAsset: vi.fn(async (id: string) => asset(Number(id.slice(1)), { deletedAt: '2026-12-01T10:00:00Z' })),
  patchAsset: vi.fn(async (id: string, patch: { folderId: string | null }) => asset(Number(id.slice(1)), { folderId: patch.folderId })),
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useAssetPictures', useAssetPictures)

const MediaLibrary = (await import('./MediaLibrary.vue')).default
const MediaFolderList = (await import('./MediaFolderList.vue')).default

/** What Choose waits for: the details' saves. */
let settling: Promise<unknown> = Promise.resolve()
function make(props: Record<string, unknown> = {}) {
  return mount(MediaLibrary, {
    props,
    global: { plugins: [plugins], components: { MediaFolderList, MediaDetails: { name: 'MediaDetails', props: ['asset'], emits: ['changed', 'removed', 'close'], setup: () => ({ settled: () => settling }), template: '<aside class="details">{{ asset.filename }}</aside>' } } },
    attachTo: document.body,
  })
}

beforeEach(() => {
  settling = Promise.resolve()
  resetNuxt()
  document.body.innerHTML = ''
  for (const f of Object.values(api)) f.mockClear()
})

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

const press = async (w: ReturnType<typeof make>, name: string) => {
  // Dialogs are outside the library, at the end of the page.
  expect(w.exists()).toBe(true)
  ;[...document.body.querySelectorAll('button')].find((b) => b.textContent!.trim() === name)!.click()
  await flushPromises()
}
const tile = (w: ReturnType<typeof make>, i: number) => w.findAll('.gt-media-tile')[i]!
const selected = (w: ReturnType<typeof make>) => w.findAll('.gt-media-tile').map((x) => x.attributes('aria-selected') === 'true')
const file = (i: number, type = 'image/png') => new File(['x'], `${slug(band(i).name)}.png`, { type })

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

  it('opens the file it was given, in its folder; says when it is gone (US-R343 AC-2)', async () => {
    const w = make({ file: 'a1' })
    await flushPromises()
    expect(w.get('.details').text()).toBe(asset(1).filename)
    expect(api.listAssets).toHaveBeenLastCalledWith(expect.objectContaining({ folder: 'f1' }))
    w.unmount()
    api.getAsset.mockRejectedValueOnce(Object.assign(new Error('gone'), { statusCode: 404 }))
    const other = make({ file: 'a1' })
    await flushPromises()
    expect(other.find('.details').exists()).toBe(false)
    expect(other.find('[role="alert"]').exists()).toBe(true)
    other.unmount()
  })

  it('says how many files there are, and what each is', async () => {
    const w = make()
    await flushPromises()
    expect(w.get('.ml__total').text()).toBe('3 files')
    expect(w.emitted('count')?.at(-1)).toEqual([3])
    w.unmount()
  })

  it('says that no file matches, or that there are none yet (US-R271)', async () => {
    const none = { assets: [], total: 0, nextCursor: null, rules }
    api.listAssets.mockResolvedValueOnce(none).mockResolvedValueOnce(none)
    const w = make()
    await flushPromises()
    expect(w.get('.ml__empty').text()).toBe('No files yet. Upload the first one.')
    await w.findAll('button').find((b) => b.text() === 'Images')!.trigger('click')
    await flushPromises()
    expect(w.get('.ml__empty').text()).toBe('No files match.')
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

  it('sends only the file chosen last when the box is used again', async () => {
    const w = make({ startUpload: true })
    await flushPromises()
    const input = w.get<HTMLInputElement>('.gt-file-upload__input')
    for (const i of [3, 4]) {
      Object.defineProperty(input.element, 'files', { value: [file(i)], configurable: true })
      await input.trigger('change')
      await flushPromises()
    }
    expect(api.uploadAsset.mock.calls.map(([f]) => (f as unknown as File).name)).toEqual([file(3).name, file(4).name])
    expect(w.findAll('.gt-file-upload__upload')).toHaveLength(2)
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
    // Saving the text stays there, so the rest can be filled in too.
    details().vm.$emit('changed', { ...images[0]!, alt: text(0) })
    await flushPromises()
    expect(details().text()).toBe(images[0]!.filename)
    expect(w.get('.ml__next').text()).toContain('2 more to describe')
    await w.findAll('button').find((b) => b.text() === 'Next image')!.trigger('click')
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
    [{ code: 'type_not_allowed', error: 'this type of file is not allowed', allowed: ['image/png'] }, 'png is not an allowed file type'],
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

describe('choosing for a field (US-R290)', () => {
  const choose = (props: Record<string, unknown> = {}) => make({ mode: 'choose', ...props })

  it('lists only the kinds the field takes, offers no others, and says which (US-R228)', async () => {
    const w = choose({ kinds: ['image', 'video'] })
    await flushPromises()
    expect(api.listAssets.mock.lastCall![0]).toMatchObject({ kinds: ['image', 'video'] })
    expect(w.get('.ml__takes').text()).toBe('This field takes images and videos only.')
    const filters = w.findAll('.ml__filters button').map((b) => b.text())
    expect(filters).toEqual(['All', 'Images', 'Videos', 'Unused'])
    await press(w, 'Videos')
    expect(api.listAssets.mock.lastCall![0]).toMatchObject({ kinds: ['video'] })
    await drop(w, [file(3, 'application/pdf')])
    expect(api.uploadAsset).not.toHaveBeenCalled()
    expect(w.get('.gt-file-upload__upload').text()).toContain('This field takes images and videos only.')
    w.unmount()
  })

  it('says nothing about kinds when the field takes any', async () => {
    const w = choose()
    await flushPromises()
    expect(w.find('.ml__takes').exists()).toBe(false)
    expect(api.listAssets.mock.lastCall![0]).toMatchObject({ kinds: [] })
    w.unmount()
  })

  it('picks several with plain clicks, in the order they were clicked, and takes one away again', async () => {
    const w = choose({ multiple: true })
    await flushPromises()
    for (const i of [1, 0, 2, 0]) await tile(w, i).trigger('click')
    expect(selected(w)).toEqual([false, true, true])
    await tile(w, 0).trigger('click')
    await press(w, 'Choose')
    expect((w.emitted('choose')![0]![0] as MediaAsset[]).map((a) => a.id)).toEqual(['a1', 'a2', 'a0'])
    w.unmount()
  })

  it('keeps what was picked in another folder', async () => {
    const w = choose({ multiple: true })
    await flushPromises()
    await tile(w, 0).trigger('click')
    api.listAssets.mockResolvedValueOnce({ assets: [asset(3)], total: 1, nextCursor: null, rules })
    await press(w, 'Images')
    await tile(w, 0).trigger('click')
    await press(w, 'Choose')
    expect((w.emitted('choose')![0]![0] as MediaAsset[]).map((a) => a.id)).toEqual(['a0', 'a3'])
    w.unmount()
  })

  it('picks one file when the field takes one; a double click chooses it', async () => {
    const w = choose()
    await flushPromises()
    await tile(w, 0).trigger('click')
    await tile(w, 1).trigger('click')
    expect(selected(w)).toEqual([false, true, false])
    await tile(w, 1).trigger('dblclick')
    expect((w.emitted('choose')![0]![0] as MediaAsset[]).map((a) => a.id)).toEqual(['a1'])
    w.unmount()
  })

  it.each([[true, ['a3', 'a4']], [false, ['a4']]])('picks what is uploaded straight away (several: %s)', async (multiple, ids) => {
    const w = choose({ multiple })
    await flushPromises()
    api.uploadAsset.mockResolvedValueOnce(asset(3)).mockResolvedValueOnce(asset(4))
    await drop(w, [file(3), file(4)])
    await press(w, 'Choose')
    expect((w.emitted('choose')![0]![0] as MediaAsset[]).map((a) => a.id)).toEqual(ids)
    w.unmount()
  })

  it('hands over the file as it is once the alt text just typed is saved', async () => {
    const w = choose()
    await flushPromises()
    api.uploadAsset.mockResolvedValueOnce(asset(3, { alt: '' }))
    await drop(w, [file(3)])
    let save!: () => void
    settling = new Promise((done) => (save = () => done(undefined)))
    await press(w, 'Choose')
    expect(w.emitted('choose')).toBeUndefined()
    w.getComponent({ name: 'MediaDetails' }).vm.$emit('changed', asset(3, { alt: text(1) }))
    save()
    await flushPromises()
    expect(w.emitted('choose')![0]![0]).toEqual([expect.objectContaining({ id: 'a3', alt: text(1) })])
    w.unmount()
  })
})

describe('several files together (US-R279, US-R289)', () => {
  const bar = (w: ReturnType<typeof make>) => w.find('.gt-bulk-action-bar')

  it('are selected with Cmd or Ctrl, or with plain clicks after Select several', async () => {
    const w = make()
    await flushPromises()
    await tile(w, 0).trigger('click')
    expect(bar(w).exists()).toBe(false)
    await tile(w, 1).trigger('click', { metaKey: true, ctrlKey: true })
    expect(bar(w).text()).toContain('2 selected')
    expect(w.find('.details').exists()).toBe(false)
    await press(w, 'Clear selection')
    expect(selected(w)).toEqual([false, false, false])
    await press(w, 'Select several')
    await tile(w, 0).trigger('click')
    await tile(w, 2).trigger('click')
    expect(selected(w)).toEqual([true, false, true])
    expect(w.find('.details').exists()).toBe(false)
    w.unmount()
  })

  it('leaves Enter to open one file, and Space to add it', async () => {
    const w = make()
    await flushPromises()
    await tile(w, 0).trigger('click')
    await tile(w, 1).trigger('focusin')
    await tile(w, 1).trigger('keydown', { key: 'Enter' })
    expect(w.get('.details').text()).toBe(asset(1).filename)
    await tile(w, 0).trigger('focusin')
    await tile(w, 0).trigger('keydown', { key: ' ' })
    expect(bar(w).text()).toContain('2 selected')
    w.unmount()
  })

  it('have their buttons in a bar that stays with the files, with a named list of folders', async () => {
    const w = make()
    await flushPromises()
    await press(w, 'Select several')
    for (const i of [0, 1]) await tile(w, i).trigger('click')
    expect(bar(w).classes()).toContain('gt-bulk-action-bar--sticky')
    expect(bar(w).get('select').attributes('aria-label')).toBe('Move to folder')
    // The test DOM has no layout, so this reads the rule: only a bar directly in
    // a window goes below its edge, and this one is beside the folders.
    expect(grundtone('.gt-bulk-action-bar--sticky{')).toContain('inset-block-end:calc(-1 * var(--_bar-edge,0px))')
    expect(grundtone('.gt-modal__body>.gt-bulk-action-bar--sticky{')).toContain('--_bar-edge:var(--space-lg)')
    expect(grundtone('.gt-modal__body{')).not.toContain('--_bar-edge')
    w.unmount()
  })

  it('are moved to a folder', async () => {
    const w = make()
    await flushPromises()
    await press(w, 'Select several')
    await tile(w, 0).trigger('click')
    await tile(w, 1).trigger('click')
    w.getComponent(GTBulkActionBar).getComponent(GTSelect).vm.$emit('update:modelValue', 'f1')
    await flushPromises()
    expect(api.patchAsset.mock.calls).toEqual([['a0', { folderId: 'f1' }], ['a1', { folderId: 'f1' }]])
    expect(bar(w).text()).toContain('2 of 2 files moved')
    w.unmount()
  })

  it('are deleted after a question; one in use stays and is named', async () => {
    const w = make()
    await flushPromises()
    await press(w, 'Select several')
    for (const i of [0, 1, 2]) await tile(w, i).trigger('click')
    api.deleteAsset.mockResolvedValueOnce(asset(0)).mockRejectedValueOnce({ statusCode: 409, data: { code: 'asset_in_use', uses: [] } })
    bar(w).findAll('button').find((b) => b.text() === 'Delete')!.element.click()
    await flushPromises()
    expect(api.deleteAsset).not.toHaveBeenCalled()
    const dialog = [...document.body.querySelectorAll('[role="dialog"], [role="alertdialog"]')].find((d) => d.textContent!.includes('Delete 3 files?'))!
    ;[...dialog.querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Delete')!.click()
    await flushPromises()
    expect(api.deleteAsset.mock.calls.map(([id]) => id)).toEqual(['a0', 'a1', 'a2'])
    expect(w.get('[role="alert"]').text()).toBe(`Not deleted, because they are in use: ${asset(1).filename}`)
    expect(bar(w).text()).toContain('2 of 3 files moved to the bin')
    expect(w.findAll('.gt-media-tile__name').map((x) => x.text())).toEqual([asset(1).filename])
    w.unmount()
  })

  it('keeps those that failed for another reason selected, to try again', async () => {
    const w = make()
    await flushPromises()
    await press(w, 'Select several')
    for (const i of [0, 1]) await tile(w, i).trigger('click')
    api.deleteAsset.mockRejectedValueOnce(Object.assign(new Error('down'), { statusCode: 503 }))
    w.findAllComponents(GTConfirmDialog)[1]!.vm.$emit('confirm')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('We could not reach Resotone')
    expect(bar(w).text()).toContain('1 selected')
    w.unmount()
  })

  it('forgets the selection when other files are shown, and is not there for a Viewer or in the bin', async () => {
    const w = make()
    await flushPromises()
    await tile(w, 0).trigger('click')
    await tile(w, 1).trigger('click', { metaKey: true, ctrlKey: true })
    await press(w, 'Documents')
    expect(bar(w).exists()).toBe(false)
    w.unmount()
    const viewer = make({ canEdit: false })
    await flushPromises()
    expect(viewer.findAll('button').some((b) => b.text() === 'Select several')).toBe(false)
    expect(viewer.get('.ml__grid').attributes('aria-multiselectable')).toBeUndefined()
    viewer.unmount()
  })
})

describe('a file the library has already (US-R273)', () => {
  const upload = async (props = {}) => {
    const w = make(props)
    await flushPromises()
    api.uploadAsset.mockRejectedValueOnce({ statusCode: 409, data: { code: 'duplicate', asset: asset(4) } })
    await drop(w, [file(3)])
    return w
  }
  const question = () => [...document.body.querySelectorAll('[role="dialog"]')].find((d) => d.textContent!.includes('has the same content as'))

  it('is shown, and can be used instead', async () => {
    const w = await upload()
    expect(api.uploadAsset.mock.lastCall![3]).toBe(false)
    expect(question()!.textContent).toContain(asset(4).filename)
    await press(w, 'Use the existing file')
    expect(question()).toBeUndefined()
    expect(w.get('.details').text()).toBe(asset(4).filename)
    expect(api.uploadAsset).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('is picked for the field when used', async () => {
    const w = await upload({ mode: 'choose' })
    await press(w, 'Use the existing file')
    await press(w, 'Choose')
    expect((w.emitted('choose')![0]![0] as MediaAsset[]).map((a) => a.id)).toEqual(['a4'])
    w.unmount()
  })

  it('can be uploaded anyway', async () => {
    const w = await upload()
    await press(w, 'Upload anyway')
    expect(api.uploadAsset).toHaveBeenCalledTimes(2)
    expect(api.uploadAsset.mock.lastCall![3]).toBe(true)
    expect(w.get('.gt-file-upload__upload').text()).toContain('Uploaded')
    w.unmount()
  })

  it('is not uploaded when the question is closed, and its row says why', async () => {
    const w = await upload()
    question()!.querySelector<HTMLButtonElement>('.gt-modal__close')!.click()
    await flushPromises()
    expect(question()).toBeUndefined()
    expect(api.uploadAsset).toHaveBeenCalledTimes(1)
    expect(w.get('.gt-file-upload__upload').text()).toContain('Already in Media.')
    w.unmount()
  })
})

describe('pasting an image (US-R276)', () => {
  function paste(on: Element, files: File[]) {
    const e = new Event('paste', { bubbles: true, cancelable: true })
    Object.defineProperty(e, 'clipboardData', { value: { files } })
    on.dispatchEvent(e)
    return e
  }

  it('uploads it to the open folder', async () => {
    const w = make({ folder: 'f1' })
    await flushPromises()
    expect(paste(document.body, [file(3)]).defaultPrevented).toBe(true)
    await flushPromises()
    expect(api.uploadAsset.mock.calls.map(([f, folder]) => [f.name, folder])).toEqual([[file(3).name, 'f1']])
    w.unmount()
    paste(document.body, [file(3)])
    await flushPromises()
    expect(api.uploadAsset).toHaveBeenCalledTimes(1)
  })

  it('leaves a paste in a text field, one without an image, and a Viewer\'s alone', async () => {
    const w = make()
    await flushPromises()
    expect(paste(w.get('input[type="search"], .gt-search-field input').element, [file(3)]).defaultPrevented).toBe(false)
    expect(paste(document.body, []).defaultPrevented).toBe(false)
    expect(paste(document.body, [file(3, 'application/pdf')]).defaultPrevented).toBe(false)
    w.unmount()
    const viewer = make({ canEdit: false })
    await flushPromises()
    paste(document.body, [file(3)])
    await flushPromises()
    expect(api.uploadAsset).not.toHaveBeenCalled()
    viewer.unmount()
  })
})
