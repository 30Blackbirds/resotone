// A file's details (US-R281-R291): texts saved on leaving the field, alt text
// per language, where it is used, its address; and in the bin (US-R289) Restore
// for those who may edit, and Delete permanently for an Admin only.
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, readLanguages, resetNuxt, stubNuxt } from '~/test/nuxt'
import { useAssetPictures } from '~/composables/useAssetPictures'
import type { MediaAsset, MediaUse } from '~/utils/media'
import { album, band, person, tag, text } from '../../../test/fake'
import { image, slug } from '../../../test/media'

stubNuxt()

const inBin = image(5, { id: 'a1', deletedAt: '2026-12-01T10:00:00Z' })
const inUse: MediaAsset = { ...inBin, deletedAt: null }

const api = {
  assetPreview: vi.fn(async (_id: string) => new Blob(['picture'])),
  assetUsage: vi.fn(async (_id: string): Promise<MediaUse[]> => []),
  languages: vi.fn(async () => readLanguages()),
  patchAsset: vi.fn(async (_id: string, patch: Partial<MediaAsset>) => ({ ...inUse, ...patch })),
  restoreAsset: vi.fn(async () => ({ ...inBin, deletedAt: null })),
  purgeAsset: vi.fn(async () => undefined),
  assetDownloadUrl: (id: string) => `/api/v1/assets/${id}/original`,
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useAssetPictures', useAssetPictures)
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da', publicUrl: 'https://cms.example.org' }), load: async () => {} }))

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
    await w.get('textarea').trigger('focusout')
    await flushPromises()
  }

  it('does not say Saved', async () => {
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    await saveAlt(w)
    await w.setProps({ asset: { ...inUse, alt: text(3) } })
    expect(w.find('.mdf__ok').text()).toBe('Saved')
    await w.setProps({ asset: next })
    expect(w.find('.mdf__ok').exists()).toBe(false)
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
    expect(w.find('.mdf__ok').exists()).toBe(false)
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

describe('the texts', () => {
  const field = (w: ReturnType<typeof make>, label: string) => {
    const found = w.findAll('label').find((l) => l.text().startsWith(label))!
    return w.get<HTMLInputElement | HTMLTextAreaElement>(`[id="${found.attributes('for')}"]`)
  }
  const leave = async (w: ReturnType<typeof make>, label: string, value: string) => {
    await field(w, label).setValue(value)
    await field(w, label).trigger('focusout')
    await flushPromises()
  }
  const open = async (over: Partial<MediaAsset> = {}, props = {}) => {
    const w = make({ canEdit: true, asset: { ...inUse, ...over }, ...props })
    await flushPromises()
    return w
  }

  it('are saved one by one on leaving the field, with no Save button (US-R281)', async () => {
    const w = await open({ tags: [tag(1)] })
    expect(button('Save')).toBeUndefined()
    await field(w, 'Name').trigger('focusout')
    expect(api.patchAsset).not.toHaveBeenCalled()
    await leave(w, 'Copyright', `© ${person(0).name}`)
    expect(api.patchAsset.mock.calls).toEqual([['a1', { copyright: `© ${person(0).name}` }]])
    expect(w.get('.mdf__ok').text()).toBe('Saved')
    expect(w.emitted('changed')).toHaveLength(1)
    w.unmount()
  })

  it('are saved with Enter in a field of one line', async () => {
    const w = await open()
    await field(w, 'Copyright').setValue(`© ${person(1).name}`)
    await field(w, 'Copyright').trigger('keydown', { key: 'Enter' })
    await field(w, 'Copyright').trigger('focusout') // on its way already
    await flushPromises()
    expect(api.patchAsset).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('stay on screen when a save fails, which is said, and can be tried again (US-R281)', async () => {
    const w = await open()
    api.patchAsset.mockRejectedValueOnce(Object.assign(new Error('down'), { statusCode: 503 }))
    await leave(w, 'Copyright', `© ${person(0).name}`)
    expect(w.get('[role="alert"]').text()).toContain('We could not reach Resotone')
    expect(field(w, 'Copyright').element.value).toBe(`© ${person(0).name}`)
    expect(w.find('.mdf__ok').exists()).toBe(false)
    button('Try again')!.click()
    await flushPromises()
    expect(api.patchAsset).toHaveBeenCalledTimes(2)
    expect(w.find('[role="alert"]').exists()).toBe(false)
    w.unmount()
  })

  it('typed in one field are not lost when another is saved', async () => {
    const w = await open()
    await field(w, 'Name').setValue(`${slug(band(2).name)}.jpg`)
    await leave(w, 'Copyright', `© ${person(0).name}`)
    await w.setProps({ asset: { ...inUse, copyright: `© ${person(0).name}` } })
    expect(field(w, 'Name').element.value).toBe(`${slug(band(2).name)}.jpg`)
    w.unmount()
  })

  it('are saved when the details are closed, or another file is opened, while one is typed in', async () => {
    const w = await open()
    await field(w, 'Copyright').setValue(text(1))
    await w.setProps({ asset: { ...inUse, id: 'a2' } })
    await flushPromises()
    expect(api.patchAsset).toHaveBeenLastCalledWith('a1', { copyright: text(1) })
    expect(field(w, 'Copyright').element.value).toBe('')
    await field(w, 'Copyright').setValue(text(2))
    w.unmount()
    await flushPromises()
    expect(api.patchAsset).toHaveBeenLastCalledWith('a2', { copyright: text(2) })
  })

  it('has an alt text for each language of the project, the main one first (US-R282)', async () => {
    api.languages.mockResolvedValueOnce(readLanguages(['en', 'da']))
    const w = await open({ altTexts: { de: text(2) } })
    expect(w.findAll('label').map((l) => l.text()).filter((l) => l.startsWith('Alt text'))).toEqual(['Alt text (Danish)', 'Alt text (English)', 'Alt text (German)'])
    expect(field(w, 'Alt text (Danish)').element.value).toBe(inUse.alt)
    // Without its own text, it shows the one a site gets.
    expect(field(w, 'Alt text (English)').attributes('placeholder')).toBe(inUse.alt)
    await leave(w, 'Alt text (English)', text(1))
    expect(api.patchAsset).toHaveBeenLastCalledWith('a1', { altTexts: { en: text(1) } })
    await leave(w, 'Alt text (Danish)', text(3))
    expect(api.patchAsset).toHaveBeenLastCalledWith('a1', { alt: text(3) })
    w.unmount()
  })

  it('has one alt text, with no language to name, when the project has one language', async () => {
    api.languages.mockRejectedValueOnce(new Error('down'))
    const w = await open()
    expect(w.findAll('label').map((l) => l.text()).filter((l) => l.startsWith('Alt text'))).toEqual(['Alt text'])
    w.unmount()
  })

  it('asks for no alt text once the image is marked as decoration (US-R275)', async () => {
    const w = await open({ alt: '' })
    expect(w.text()).toContain('This image has no alt text yet.')
    await w.get('input[type="checkbox"]').setValue(true)
    await flushPromises()
    expect(api.patchAsset).toHaveBeenCalledWith('a1', { decorative: true })
    await w.setProps({ asset: { ...inUse, alt: '', decorative: true } })
    expect(w.find('textarea').exists()).toBe(false)
    expect(w.text()).not.toContain('This image has no alt text yet.')
    w.unmount()
  })

  it('has no alt text and no focus point for a file that is no image (US-R283)', async () => {
    const w = await open({ kind: 'file', mime: 'application/pdf', width: null, pages: 3 })
    expect(w.find('textarea').exists()).toBe(false)
    expect(w.find('input[type="checkbox"]').exists()).toBe(false)
    expect(w.find('media-focus-point-stub').exists()).toBe(false)
    expect(w.get('.md__facts').text()).toContain('3 pages')
    w.unmount()
  })

  it('cannot be changed by a Viewer', async () => {
    const w = await open({}, { canEdit: false })
    for (const box of w.findAll('input:not([type="checkbox"]), textarea')) expect(box.attributes('readonly')).toBeDefined()
    expect(w.get('input[type="checkbox"]').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('saves a focus point set on the picture, and none (US-R283)', async () => {
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    const point = w.getComponent({ name: 'MediaFocusPoint' })
    point.vm.$emit('update:modelValue', { x: 0.2, y: 0.8 })
    await flushPromises()
    expect(api.patchAsset).toHaveBeenLastCalledWith('a1', { focus: { x: 0.2, y: 0.8 } })
    point.vm.$emit('update:modelValue', null)
    await flushPromises()
    expect(api.patchAsset).toHaveBeenLastCalledWith('a1', { focus: null })
    w.unmount()
  })

  it('says that smaller versions could not be made (US-R277)', async () => {
    const w = await open({ variantsFailed: true })
    expect(w.text()).toContain('Smaller versions of this image could not be made.')
    w.unmount()
  })
})

describe('where a file is used (US-R286)', () => {
  const use = (i: number): MediaUse => ({ documentId: `d${i}`, type: 'page', title: `${album(i % 6).title} ${i}`, slug: `p${i}`, status: 'published', fields: ['hero'], deleted: false })

  it('links to each page', async () => {
    api.assetUsage.mockResolvedValueOnce([use(0)])
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    expect(w.get('.md__uses li').html()).toContain('to="/page/d0"')
    expect(w.get('.md__uses li').text()).toContain('hero')
    w.unmount()
  })

  it('shortens a long list, and shows the rest when asked', async () => {
    api.assetUsage.mockResolvedValueOnce(Array.from({ length: 17 }, (_, i) => use(i)))
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    expect(w.findAll('.md__uses li')).toHaveLength(5)
    button('and 12 more')!.click()
    await flushPromises()
    expect(w.findAll('.md__uses li')).toHaveLength(17)
    expect(button('and 12 more')).toBeUndefined()
    w.unmount()
  })

  it('does not call a file unused when that could not be read', async () => {
    api.assetUsage.mockRejectedValueOnce(new Error('down'))
    const w = make({ canEdit: true, asset: inUse })
    await flushPromises()
    expect(w.get('.md__uses').text()).toContain('Could not read where the file is used.')
    expect(w.get('.md__uses').text()).not.toContain('Not used anywhere.')
    button('Try again')!.click()
    await flushPromises()
    expect(w.get('.md__uses').text()).toContain('Not used anywhere.')
    w.unmount()
  })
})

it('copies the whole address of the file, but none for one in the bin (US-R291)', async () => {
  const writeText = vi.fn(async (_text: string) => {})
  vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
  const w = make({ canEdit: false, asset: inUse })
  await flushPromises()
  button('Copy address')!.click()
  await flushPromises()
  expect(writeText).toHaveBeenCalledWith(`https://cms.example.org${inUse.url}`)
  await w.setProps({ asset: inBin })
  expect(button('Copy address')).toBeUndefined()
  w.unmount()
})
