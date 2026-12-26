// A file's details in the bin (US-R289): Restore for those who may edit, and
// Delete permanently, behind a confirmation that says it cannot be undone,
// for an Admin only.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { useAssetPictures } from '~/composables/useAssetPictures'
import type { MediaAsset } from '~/utils/media'
import { album, band, text } from '../../../test/fake'

stubNuxt()

const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-')
const inBin: MediaAsset = {
  id: 'a1',
  kind: 'image',
  filename: `${slug(band(5).name)}.jpg`,
  mime: 'image/jpeg',
  sizeBytes: 2048,
  width: 800,
  height: 600,
  folderId: null,
  alt: text(5),
  copyright: '',
  focus: null,
  tags: [],
  createdAt: '',
  updatedAt: '',
  deletedAt: '2026-12-01T10:00:00Z',
  url: '/_assets/a1.jpg',
}

const inUse: MediaAsset = { ...inBin, deletedAt: null }

const api = {
  assetPreview: vi.fn(async (_id: string) => new Blob(['picture'])),
  assetUsage: vi.fn(async () => []),
  patchAsset: vi.fn(async (_id: string, patch: Partial<MediaAsset>) => ({ ...inUse, ...patch })),
  restoreAsset: vi.fn(async () => ({ ...inBin, deletedAt: null })),
  purgeAsset: vi.fn(async () => undefined),
  assetDownloadUrl: (id: string) => `/api/v1/assets/${id}/original`,
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useAssetPictures', useAssetPictures)

const MediaDetails = (await import('./MediaDetails.vue')).default

function make(props: { canEdit: boolean; canPurge?: boolean; asset?: MediaAsset }) {
  return mount(MediaDetails, {
    props: { asset: inBin, folders: [], ...props },
    global: { plugins: [plugins], stubs: { MediaFocusPoint: true } },
    attachTo: document.body,
  })
}

const buttons = () => [...document.body.querySelectorAll('button')]
const button = (name: string) => buttons().find((b) => b.textContent?.trim() === name)

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  for (const f of Object.values(api)) if (typeof f !== 'string' && 'mockClear' in f) f.mockClear()
})

describe('a file in the bin', () => {
  it('shows its picture, which has no public address', async () => {
    const w = make({ canEdit: true })
    await flushPromises()
    expect(w.get('media-focus-point-stub').attributes('src')).toMatch(/^blob:/)
    await w.setProps({ asset: inUse })
    expect(w.get('media-focus-point-stub').attributes('src')).toBe(inUse.url)
    w.unmount()
  })

  it('offers an Admin Delete permanently, and asks first, saying it cannot be undone', async () => {
    const w = make({ canEdit: true, canPurge: true })
    await flushPromises()
    expect(button('Restore')).toBeTruthy()
    button('Delete permanently')!.click()
    await flushPromises()
    const dialog = document.body.querySelector('[role="dialog"], [role="alertdialog"]')
    expect(dialog?.textContent).toContain(`Delete ${inBin.filename} permanently?`)
    expect(dialog?.textContent).toContain('This cannot be undone.')
    expect(api.purgeAsset).not.toHaveBeenCalled()
    ;[...dialog!.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Delete permanently')!.click()
    await flushPromises()
    expect(api.purgeAsset).toHaveBeenCalledWith('a1')
    expect(w.emitted('removed')?.[0]?.[0]).toEqual(inBin)
    w.unmount()
  })

  it('keeps the file when the confirmation is cancelled', async () => {
    const w = make({ canEdit: true, canPurge: true })
    await flushPromises()
    button('Delete permanently')!.click()
    await flushPromises()
    const dialog = document.body.querySelector('[role="dialog"], [role="alertdialog"]')!
    ;[...dialog.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Cancel')!.click()
    await flushPromises()
    expect(api.purgeAsset).not.toHaveBeenCalled()
    expect(w.emitted('removed')).toBeUndefined()
    w.unmount()
  })

  it('shows a refusal and keeps the file', async () => {
    api.purgeAsset.mockRejectedValueOnce(Object.assign(new Error('Forbidden'), { statusCode: 403, data: { error: 'admin role required' } }))
    const w = make({ canEdit: true, canPurge: true })
    await flushPromises()
    button('Delete permanently')!.click()
    await flushPromises()
    const dialog = document.body.querySelector('[role="dialog"], [role="alertdialog"]')!
    ;[...dialog.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Delete permanently')!.click()
    await flushPromises()
    expect(w.emitted('removed')).toBeUndefined()
    expect(w.find('[role="alert"]').exists()).toBe(true)
    w.unmount()
  })

  it('offers others Restore only', async () => {
    const w = make({ canEdit: true })
    await flushPromises()
    expect(button('Restore')).toBeTruthy()
    expect(button('Delete permanently')).toBeUndefined()
    w.unmount()
  })

  it('offers a Viewer neither', async () => {
    const w = make({ canEdit: false })
    await flushPromises()
    expect(button('Restore')).toBeUndefined()
    expect(button('Delete permanently')).toBeUndefined()
    w.unmount()
  })
})

describe('the file opened after this one', () => {
  const next: MediaAsset = { ...inUse, id: 'a2', filename: `${slug(band(4).name)}.jpg`, alt: '' }
  const saveAlt = async (w: ReturnType<typeof make>) => {
    await w.get('textarea').setValue(text(3))
    await w.get('form').trigger('submit')
    await flushPromises()
  }

  it('does not say Saved', async () => {
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    await saveAlt(w)
    await w.setProps({ asset: { ...inUse, alt: text(3) } })
    expect(w.find('.md__ok').text()).toBe('Saved')
    await w.setProps({ asset: next })
    expect(w.find('.md__ok').exists()).toBe(false)
    w.unmount()
  })

  it('does not say Saved when the save ends after it opened', async () => {
    let end!: (a: MediaAsset) => void
    api.patchAsset.mockReturnValueOnce(new Promise((resolve) => (end = resolve)))
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    await saveAlt(w)
    await w.setProps({ asset: next })
    end({ ...inUse, alt: text(3) })
    await flushPromises()
    expect(w.find('.md__ok').exists()).toBe(false)
    w.unmount()
  })

  it('does not show why the other was refused', async () => {
    api.patchAsset.mockRejectedValueOnce(Object.assign(new Error('down'), { statusCode: 503 }))
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    await saveAlt(w)
    expect(w.find('[role="alert"]').exists()).toBe(true)
    await w.setProps({ asset: next })
    expect(w.find('[role="alert"]').exists()).toBe(false)
    w.unmount()
  })

  it('does not show why the other was refused when the answer comes after it opened', async () => {
    let refuse!: (e: Error) => void
    api.patchAsset.mockReturnValueOnce(new Promise((_, reject) => (refuse = reject)))
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    await saveAlt(w)
    await w.setProps({ asset: next })
    refuse(Object.assign(new Error('down'), { statusCode: 503 }))
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(false)
    // The file it is about still says so.
    await w.setProps({ asset: inUse })
    expect(w.get('[role="alert"]').text()).toContain('We could not reach Resotone')
    w.unmount()
  })

  it('does not take over where the other is used', async () => {
    const used = [{ documentId: 'd1', type: 'page', title: album(0).title, slug: 'home', fields: ['body'], deleted: false }]
    let answer!: (u: typeof used) => void
    api.assetUsage.mockReturnValueOnce(new Promise((resolve) => (answer = resolve as never)))
    const w = make({ canEdit: true, asset: inUse })
    await w.setProps({ asset: next })
    await flushPromises()
    answer(used)
    await flushPromises()
    expect(w.get('.md__uses').text()).toContain('Not used anywhere.')
    w.unmount()
  })

  it('stays when the other is deleted permanently after it opened', async () => {
    let end!: () => void
    api.purgeAsset.mockReturnValueOnce(new Promise((resolve) => (end = () => resolve(undefined))))
    const w = make({ canEdit: true, canPurge: true })
    await flushPromises()
    button('Delete permanently')!.click()
    await flushPromises()
    const dialog = document.body.querySelector('[role="dialog"]')!
    ;[...dialog.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Delete permanently')!.click()
    await w.setProps({ asset: next })
    end()
    await flushPromises()
    expect(w.emitted('removed')).toEqual([[inBin]])
    w.unmount()
  })
})
