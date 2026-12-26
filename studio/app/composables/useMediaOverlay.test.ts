import { describe, expect, it, vi } from 'vitest'
import type { MediaAsset } from '~/utils/media'

// Nuxt's auto-imports; plain objects are enough for the state's logic.
vi.stubGlobal('reactive', <T>(v: T) => v)
vi.stubGlobal('readonly', <T>(v: T) => v)
const { useMediaOverlay } = await import('./useMediaOverlay')

const file = (id: string, kind: 'image' | 'file' = 'image') =>
  ({ id, kind, mime: kind === 'image' ? 'image/png' : 'application/pdf' }) as MediaAsset

describe('useMediaOverlay', () => {
  it('settles with the chosen file, one unless more were asked for', async () => {
    const o = useMediaOverlay()
    const p = o.open({ kinds: ['image'] })
    expect(o.state.open).toBe(true)
    expect(o.state.options.kinds).toEqual(['image'])
    o.choose([file('pdf', 'file'), file('a'), file('b')])
    expect(await p).toEqual([file('a')])
    expect(o.state.open).toBe(false)
  })

  it('gives several when asked', async () => {
    const o = useMediaOverlay()
    const p = o.open({ multiple: true })
    o.choose([file('a'), file('b', 'file')])
    expect((await p)?.map((a) => a.id)).toEqual(['a', 'b'])
  })

  it('settles with null on cancel, and a second open cancels the first', async () => {
    const o = useMediaOverlay()
    const first = o.open()
    const second = o.open({ startUpload: true })
    expect(await first).toBeNull()
    expect(o.state.options.startUpload).toBe(true)
    o.cancel()
    expect(await second).toBeNull()
    o.cancel() // nothing open: no error
  })
})
