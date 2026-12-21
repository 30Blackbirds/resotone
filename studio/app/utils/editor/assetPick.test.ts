import { describe, expect, it, vi } from 'vitest'
import { pickAsset } from './assetPick'
import type { MediaAsset } from '~/utils/media'

const a = { id: 'a1', filename: 'hall.jpg', mime: 'image/jpeg' } as MediaAsset

describe('pickAsset', () => {
  it('asks for one file, and opens the upload when the field is empty', async () => {
    const open = vi.fn().mockResolvedValue([a])
    expect(await pickAsset(open, '')).toBe(a)
    expect(open).toHaveBeenCalledWith({ kind: '', multiple: false, startUpload: true })
    await pickAsset(open, 'a0', 'image')
    expect(open).toHaveBeenLastCalledWith({ kind: 'image', multiple: false, startUpload: false })
  })

  it('changes nothing on a cancel or an empty choice', async () => {
    expect(await pickAsset(vi.fn().mockResolvedValue(null), 'a0')).toBeNull()
    expect(await pickAsset(vi.fn().mockResolvedValue([]), 'a0')).toBeNull()
  })
})
