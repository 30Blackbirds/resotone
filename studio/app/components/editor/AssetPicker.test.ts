// The file of an asset field (US-R119, US-R290): its picture, name and alt
// text, choosing among the kinds the field takes, and alt text asked for where
// the field or the project requires it (US-R229).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { useAssetPictures } from '~/composables/useAssetPictures'
import type { MediaAsset } from '~/utils/media'
import { text } from '../../../test/fake'
import { document as pdf, image } from '../../../test/media'

const track = vi.hoisted(() => vi.fn())
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()

let stored: MediaAsset
let picked: MediaAsset[] | null
let projectRule = false
const open = vi.fn(async (_o: object) => picked)
const api = {
  getAsset: vi.fn(async (_id: string) => stored),
  listAssets: vi.fn(async () => ({ rules: { requireAlt: projectRule } })),
  patchAsset: vi.fn(async (_id: string, patch: object) => ({ ...(picked?.[0] ?? stored), ...patch })),
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useMediaOverlay', () => ({ open }))
vi.stubGlobal('useAssetPictures', useAssetPictures)
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
const AssetPicker = (await import('./AssetPicker.vue')).default

async function show(modelValue: unknown, props: Record<string, unknown> = {}) {
  const w = mount(AssetPicker, { props: { modelValue, ...props }, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
  return w
}
const dialog = () => document.body.querySelector('[role="dialog"]')
const press = async (name: string) => {
  ;[...document.body.querySelectorAll('button')].find((b) => b.textContent!.trim() === name)!.click()
  await flushPromises()
}
const buttons = () => [...document.body.querySelectorAll('button')].map((b) => b.textContent!.trim())

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  stored = image(0)
  picked = [image(1)]
  projectRule = false
  track.mockClear()
  open.mockClear()
  for (const f of Object.values(api)) f.mockClear()
})

describe('the file in the field', () => {
  it('is shown with its picture, name and alt text', async () => {
    const w = await show('a0')
    expect(w.get('.ac__name').text()).toBe(image(0).filename)
    expect(w.get('img').attributes('src')).toBe(image(0).url)
    expect(w.get('.ac__alt').text()).toBe(image(0).alt)
    w.unmount()
  })

  it.each([
    ['has none', { alt: '' }, 'No alt text'],
    ['needs none', { alt: '', decorative: true }, 'No alt text needed'],
  ])('says so when it %s', async (_what, over, say) => {
    stored = image(0, over)
    const w = await show('a0')
    expect(w.get('.ac__alt').text()).toBe(say)
    w.unmount()
  })

  it('has no alt text line when it is no image', async () => {
    stored = pdf(0)
    const w = await show('a0')
    expect(w.find('.ac__alt').exists()).toBe(false)
    expect(w.find('img').exists()).toBe(false)
    w.unmount()
  })

  it('keeps its id on screen when it cannot be read', async () => {
    api.getAsset.mockRejectedValueOnce(new Error('gone'))
    const w = await show('a0')
    expect(w.get('.ac__name').text()).toBe('a0')
    w.unmount()
  })

  it('is taken out with Remove', async () => {
    const w = await show('a0')
    await press('Remove')
    expect(w.emitted('update:modelValue')).toEqual([['']])
    w.unmount()
  })
})

describe('an alt text kept beside the image from before (US-R282)', () => {
  it('is shown, and stays until the person uses that of the file instead', async () => {
    const w = await show({ asset: 'a0', alt: text(4) })
    expect(w.get('.ac__alt').text()).toBe(`Alt text for this place only: ${text(4)}`)
    expect(w.emitted('update:modelValue')).toBeUndefined()
    await press('Use the alt text of the file')
    expect(api.patchAsset).not.toHaveBeenCalled()
    expect(w.emitted('update:modelValue')).toEqual([['a0']])
    w.unmount()
  })

  it('is saved on a file that has none, language by language, and then taken away', async () => {
    stored = image(0, { alt: '' })
    picked = null
    const w = await show({ asset: 'a0', alt: { en: text(1), da: text(4) } })
    expect(w.get('.ac__alt').text()).toContain(text(4))
    expect(buttons()).not.toContain('Use the alt text of the file')
    await press('Save this alt text on the file')
    expect(api.patchAsset).toHaveBeenCalledWith('a0', { alt: text(4), altTexts: { en: text(1) } })
    expect(w.emitted('update:modelValue')).toEqual([['a0']])
    w.unmount()
  })

  it('stays when it could not be saved on the file', async () => {
    stored = image(0, { alt: '' })
    const w = await show({ asset: 'a0', alt: text(4) })
    api.patchAsset.mockRejectedValueOnce(new Error('down'))
    await press('Save this alt text on the file')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    expect(w.get('[role="alert"]').text()).toBe('Could not save the alt text, try again')
    w.unmount()
  })

  it('goes with the image when another is chosen', async () => {
    const w = await show({ asset: 'a0', alt: text(4) })
    await press('Replace file')
    expect(w.emitted('update:modelValue')).toEqual([['a1']])
    w.unmount()
  })
})

describe('choosing', () => {
  it('opens Media with the kinds the field takes, on the upload when the field is empty', async () => {
    const w = await show('', { kinds: ['image'] })
    await press('Choose a file')
    expect(open).toHaveBeenLastCalledWith({ kinds: ['image'], startUpload: true })
    await w.setProps({ modelValue: 'a1' })
    expect(w.get('.ac__name').text()).toBe(image(1).filename)
    expect(api.getAsset).not.toHaveBeenCalled()
    expect(track).toHaveBeenCalledWith('editor.asset_picked', { files: 1 })
    await press('Replace file')
    expect(open).toHaveBeenLastCalledWith({ kinds: ['image'], startUpload: false })
    w.unmount()
  })

  it.each([[null], [[]]])('changes nothing on a cancel or an empty choice', async (none) => {
    picked = none
    const w = await show('a0', { requireAlt: true })
    await press('Replace file')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    w.unmount()
  })

  it.each([
    ['the field', true, false],
    ['the project', false, true],
  ])('asks for alt text when %s requires it, saves it on the file, then uses the image', async (_who, requireAlt, project) => {
    projectRule = project
    picked = [image(1, { alt: '' })]
    const w = await show('', { requireAlt })
    await press('Choose a file')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    expect(track).toHaveBeenCalledWith('media.alt_required')
    await press('Use the image')
    expect(dialog()!.textContent).toContain('Enter the alt text.')
    expect(api.patchAsset).not.toHaveBeenCalled()
    const input = dialog()!.querySelector('input')!
    input.value = text(1)
    input.dispatchEvent(new Event('input'))
    await press('Use the image')
    expect(api.patchAsset).toHaveBeenCalledWith('a1', { alt: text(1) })
    expect(w.emitted('update:modelValue')).toEqual([['a1']])
    w.unmount()
  })

  it('takes a decorative image instead of an alt text (US-R275)', async () => {
    picked = [image(1, { alt: '' })]
    const w = await show('', { requireAlt: true })
    await press('Choose a file')
    dialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click()
    await press('Use the image')
    expect(api.patchAsset).toHaveBeenCalledWith('a1', { decorative: true })
    expect(w.emitted('update:modelValue')).toEqual([['a1']])
    w.unmount()
  })

  it('cancelled, leaves the field as it was', async () => {
    picked = [image(1, { alt: '' })]
    const w = await show('', { requireAlt: true })
    await press('Choose a file')
    await press('Cancel')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    w.unmount()
  })

  it.each([
    ['the image has alt text', {}, true],
    ['the image is decorative', { alt: '', decorative: true }, true],
    ['the file is no image', { kind: 'file', mime: 'application/pdf', alt: '' }, true],
    ['nobody requires it', { alt: '' }, false],
  ] as const)('asks nothing when %s', async (_why, over, requireAlt) => {
    picked = [image(1, over)]
    const w = await show('', { requireAlt })
    await press('Choose a file')
    expect(w.emitted('update:modelValue')).toEqual([['a1']])
    w.unmount()
  })
})
