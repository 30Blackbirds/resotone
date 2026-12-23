// An image without alt text cannot be used where alt text is required, by the
// field or by the project, before it is written (US-R229).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { band, text } from '../../../test/fake'

const track = vi.hoisted(() => vi.fn())
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()

let image = { id: 'a1', filename: `${band(0).name}.jpg`, mime: 'image/jpeg', alt: '' }
let projectRule = false
const api = {
  getAsset: vi.fn(async () => image),
  listAssets: vi.fn(async () => ({ rules: { requireAlt: projectRule } })),
  patchAsset: vi.fn(async (_id: string, patch: object) => ({ ...image, ...patch })),
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useMediaOverlay', () => ({ open: async () => [image] }))
const AssetPicker = (await import('./AssetPicker.vue')).default

async function choose(requireAlt: boolean) {
  const w = mount(AssetPicker, { props: { modelValue: '', requireAlt }, global: { plugins: [plugins] }, attachTo: document.body })
  await w.get('button').trigger('click')
  await flushPromises()
  return w
}
const dialog = () => document.body.querySelector('[role="dialog"]')
const press = async (name: string) => {
  ;[...dialog()!.querySelectorAll('button')].find((b) => b.textContent!.trim() === name)!.click()
  await flushPromises()
}

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  image = { ...image, alt: '', mime: 'image/jpeg' }
  projectRule = false
  track.mockClear()
  api.patchAsset.mockClear()
})

describe('choosing an image', () => {
  it.each([
    ['the field', true, false],
    ['the project', false, true],
  ])('asks for alt text when %s requires it, saves it on the file, then uses the image', async (_who, field, project) => {
    projectRule = project
    const w = await choose(field)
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

  it('cancelled, leaves the field as it was', async () => {
    const w = await choose(true)
    await press('Cancel')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    w.unmount()
  })

  it('asks nothing when the image has alt text, the file is no image, or nobody requires it', async () => {
    for (const [over, rule] of [[{ alt: text(2) }, true], [{ mime: 'application/pdf' }, true], [{}, false]] as const) {
      image = Object.assign({}, image, { alt: '', mime: 'image/jpeg' }, over)
      const w = await choose(rule)
      expect(w.emitted('update:modelValue')).toEqual([['a1']])
      w.unmount()
    }
  })
})
