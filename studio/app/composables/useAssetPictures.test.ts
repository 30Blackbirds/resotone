// The pictures of files in the bin (US-R289): fetched as the person signed in,
// once per file, and let go when the file leaves the view.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { stubNuxt } from '~/test/nuxt'
import type { MediaAsset } from '~/utils/media'

stubNuxt()

const api = { assetPreview: vi.fn(async (_id: string, _signal?: AbortSignal): Promise<Blob | null> => new Blob(['picture'])) }
vi.stubGlobal('useResonans', () => api)
const { useAssetPictures } = await import('./useAssetPictures')

const live = { id: 'a1', kind: 'image', url: '/_assets/a1.jpg', previewUrl: '/_assets/a1.jpg?w=320&fm=webp', deletedAt: null } as MediaAsset
const binned = { ...live, deletedAt: '2026-12-01T10:00:00Z' }

/** A refusal as $fetch throws it. */
const refusal = (status: number, retryAfter?: string) =>
  Object.assign(new Error('refused'), { response: new Response(null, { status, headers: retryAfter ? { 'retry-after': retryAfter } : {} }) })

let made = 0
const create = vi.spyOn(URL, 'createObjectURL').mockImplementation(() => `blob:${++made}`)
const revoke = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})

function use(start: MediaAsset[]) {
  const assets = ref(start)
  let picture!: ReturnType<typeof useAssetPictures>
  const w = mount({ setup: () => ((picture = useAssetPictures(() => assets.value)), () => null) })
  return { assets, picture: (a: MediaAsset) => picture(a), w }
}

beforeEach(() => {
  made = 0
  for (const f of [api.assetPreview, create, revoke]) f.mockClear()
})

describe('useAssetPictures', () => {
  it('gives a live image its public address and a document none', async () => {
    const pdf = { ...live, id: 'a2', kind: 'file' } as MediaAsset
    const { picture } = use([live, pdf])
    await flushPromises()
    expect(picture(live)).toBe(live.previewUrl)
    expect(picture({ ...live, previewUrl: '' })).toBe(live.url)
    expect(picture(pdf)).toBeUndefined()
    expect(api.assetPreview).not.toHaveBeenCalled()
  })

  it('fetches an image in the bin once, and lets it go with the view', async () => {
    const { assets, picture, w } = use([binned])
    expect(picture(binned)).toBeUndefined()
    await flushPromises()
    expect(picture(binned)).toBe('blob:1')
    assets.value = [binned, { ...binned, id: 'a3' }]
    await flushPromises()
    expect(api.assetPreview.mock.calls.map(([id]) => id)).toEqual(['a1', 'a3'])
    assets.value = [{ ...binned, id: 'a3' }]
    await flushPromises()
    expect(revoke.mock.calls).toEqual([['blob:1']])
    w.unmount()
    expect(revoke.mock.calls).toEqual([['blob:1'], ['blob:2']])
  })

  it('stops asking for a picture whose file left the view', async () => {
    let arrive!: (b: Blob) => void
    api.assetPreview.mockReturnValueOnce(new Promise((resolve) => (arrive = resolve)))
    const { assets, picture } = use([binned])
    assets.value = []
    await flushPromises()
    expect(api.assetPreview.mock.calls[0]![1]!.aborted).toBe(true)
    arrive(new Blob(['picture']))
    await flushPromises()
    expect(picture(binned)).toBeUndefined()
    expect(create).not.toHaveBeenCalled()
  })

  it('uses the public address where the API sends the person there', async () => {
    api.assetPreview.mockResolvedValueOnce(null)
    const { picture } = use([binned])
    await flushPromises()
    expect(picture(binned)).toBe(live.previewUrl)
  })

  it('draws no picture after an error, and asks again when the list is loaded again', async () => {
    api.assetPreview.mockRejectedValueOnce(refusal(404))
    const { assets, picture } = use([binned])
    await flushPromises()
    expect(picture(binned)).toBeUndefined()
    expect(api.assetPreview).toHaveBeenCalledTimes(1)
    assets.value = [{ ...binned }]
    await flushPromises()
    expect(picture(binned)).toBe('blob:1')
  })

  it('asks again after a 503 when Retry-After says, a bounded number of times', async () => {
    vi.useFakeTimers()
    try {
      api.assetPreview.mockRejectedValueOnce(refusal(503, '7'))
      const { picture } = use([binned])
      await vi.advanceTimersByTimeAsync(6999)
      expect(api.assetPreview).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(1)
      expect(api.assetPreview).toHaveBeenCalledTimes(2)
      expect(picture(binned)).toBe('blob:1')

      api.assetPreview.mockClear()
      for (let i = 0; i < 10; i++) api.assetPreview.mockRejectedValueOnce(refusal(503))
      const never = use([{ ...binned, id: 'a4' }])
      await vi.advanceTimersByTimeAsync(600_000)
      expect(api.assetPreview).toHaveBeenCalledTimes(4)
      expect(never.picture({ ...binned, id: 'a4' })).toBeUndefined()
    } finally {
      api.assetPreview.mockReset().mockImplementation(async () => new Blob(['picture']))
      vi.useRealTimers()
    }
  })

  it('asks for a few pictures at a time, and gets them all', async () => {
    const answers: (() => void)[] = []
    api.assetPreview.mockImplementation(() => new Promise((resolve) => answers.push(() => resolve(new Blob(['picture'])))))
    const many = Array.from({ length: 10 }, (_, i) => ({ ...binned, id: `m${i}` }))
    const { picture } = use(many)
    await flushPromises()
    expect(answers).toHaveLength(4)
    for (let i = 0; i < 10; i++) {
      answers[i]!()
      await flushPromises()
      expect(answers).toHaveLength(Math.min(10, i + 5))
    }
    expect(many.every((a) => picture(a))).toBe(true)
    api.assetPreview.mockImplementation(async () => new Blob(['picture']))
  })
})
