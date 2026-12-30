// An asset field that takes several files (US-R228, US-R290): several chosen in
// one visit to Media, put in order, and taken out one by one.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { GTOverflowMenu, GTSortableList } from '@grundtone/vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { useAssetPictures } from '~/composables/useAssetPictures'
import type { MediaAsset } from '~/utils/media'
import { text } from '../../../test/fake'
import { image } from '../../../test/media'

vi.mock('~/utils/telemetry', () => ({ track: vi.fn() }))
stubNuxt()

let picked: MediaAsset[] | null = null
const open = vi.fn(async (_o: object) => picked)
const api = {
  getAsset: vi.fn(async (id: string) => image(Number(id.slice(1)))),
  listAssets: vi.fn(async () => ({ rules: { requireAlt: false } })),
  patchAsset: vi.fn(async (id: string, patch: object) => image(Number(id.slice(1)), patch)),
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useMediaOverlay', () => ({ open }))
vi.stubGlobal('useAssetPictures', useAssetPictures)
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
const AssetGallery = (await import('./AssetGallery.vue')).default

async function show(modelValue: unknown, props: Record<string, unknown> = {}) {
  const w = mount(AssetGallery, { props: { modelValue, name: 'Pictures', ...props }, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
  return w
}
const press = async (name: string) => {
  ;[...document.body.querySelectorAll('button')].find((b) => b.textContent!.trim() === name)!.click()
  await flushPromises()
}

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  picked = null
  open.mockClear()
})

describe('a gallery', () => {
  it('adds the files chosen in one visit after those it has', async () => {
    picked = [image(2), image(1)]
    const w = await show(['a0'], { kinds: ['image'] })
    await press('Add files')
    expect(open).toHaveBeenCalledWith({ kinds: ['image'], multiple: true, startUpload: false })
    expect(w.emitted('update:modelValue')).toEqual([[['a0', 'a2', 'a1']]])
    w.unmount()
  })

  it('leaves out an image whose alt text the person does not give', async () => {
    picked = [image(1, { alt: '' }), image(2)]
    const w = await show([], { requireAlt: true })
    await press('Add files')
    await press('Cancel')
    expect(w.emitted('update:modelValue')).toEqual([[['a2']]])
    w.unmount()
  })

  it('shows each file, and changes their order, keeping what is stored with each', async () => {
    const own = { asset: 'a1', alt: text(4) }
    const w = await show(['a0', own, 'a2'])
    expect(w.findAll('.ac__name').map((x) => x.text())).toEqual([0, 1, 2].map((i) => image(i).filename))
    expect(w.getComponent(GTSortableList).attributes('aria-label') ?? w.html()).toContain('Pictures')
    w.findAllComponents(GTOverflowMenu)[1]!.vm.$emit('select', { label: '', value: 'up' })
    await flushPromises()
    expect(w.emitted('update:modelValue')).toEqual([[[own, 'a0', 'a2']]])
    w.unmount()
  })

  it.each([
    [['a0'], { fewest: 3 }, 'Files: 1 (at least 3), 2 missing'],
    [['a0', 'a1'], { most: 2 }, 'Files: 2 (at most 2)'],
    [['a0', 'a1', { asset: 'a2' }], { fewest: 1, most: 2 }, 'Files: 3 (1 to 2), 1 too many'],
    [[], { fewest: 2, most: 2 }, 'Files: 0 (exactly 2), 2 missing'],
    [['a0'], {}, null],
    [['a0'], { fewest: 0 }, null],
    [['a0'], { fewest: 3, most: 1 }, null],
  ])('says how many files there are when the number is limited (US-R228): %#', async (value, limits, says) => {
    const w = await show(value, limits)
    const line = w.find('.ag__count')
    expect(line.exists() ? line.text() : null).toBe(says)
    const add = w.findAll('button').find((b) => b.text() === 'Add files')!
    expect(add.attributes('aria-describedby')).toBe(says ? line.attributes('id') : undefined)
    expect(add.attributes('disabled')).toBeUndefined()
    w.unmount()
  })

  it('takes one out, also when the same file is there twice', async () => {
    const w = await show(['a0', 'a1', 'a0'])
    w.findAllComponents(GTOverflowMenu)[2]!.vm.$emit('select', { label: '', value: 'remove' })
    expect(w.emitted('update:modelValue')).toEqual([[['a0', 'a1']]])
    w.unmount()
  })

  it('uses the alt text of the file for one that kept its own', async () => {
    const w = await show(['a0', { asset: 'a1', alt: text(4) }])
    await press('Use the alt text of the file')
    expect(w.emitted('update:modelValue')).toEqual([[['a0', 'a1']]])
    w.unmount()
  })
})
