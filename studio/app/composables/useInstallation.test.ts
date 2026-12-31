// The two versions in the Help menu (US-R163): the server's, and Studio's own.
import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
const installation = vi.fn()
vi.stubGlobal('useResonans', () => ({ installation }))
const healthz = vi.fn()
vi.stubGlobal('$fetch', healthz)
const { useInstallation } = await import('./useInstallation')

beforeEach(() => {
  resetNuxt()
  installation.mockReset().mockResolvedValue({ version: '1.2.3' })
  healthz.mockReset().mockResolvedValue({ version: '1.2.2' })
})

it("reads the server's version from the API and Studio's from the server Studio comes from", async () => {
  const { info, studio, load } = useInstallation()
  await load()
  await flushPromises()
  expect(healthz).toHaveBeenCalledWith('/healthz')
  expect([info.value?.version, studio.value]).toEqual(['1.2.3', '1.2.2'])
  await load()
  expect(installation).toHaveBeenCalledTimes(1)
  expect(healthz).toHaveBeenCalledTimes(1)
})

it.each([[{}], [null]])('has no version of Studio when it is not told (%j)', async (answer) => {
  if (answer) healthz.mockResolvedValue(answer)
  else healthz.mockRejectedValue(new Error('down'))
  const { studio, failed, load } = useInstallation()
  await load()
  await flushPromises()
  expect(studio.value).toBe('')
  expect(failed.value).toBe(false)
})

it('says when the installation could not be read, and asks again', async () => {
  installation.mockRejectedValueOnce(new Error('down'))
  const { info, failed, load } = useInstallation()
  await load()
  expect([info.value, failed.value]).toEqual([null, true])
  await load()
  expect(failed.value).toBe(false)
})
