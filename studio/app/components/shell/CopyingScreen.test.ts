// The page of a project that is being copied (US-R319).
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { WorkspaceProject } from '~/utils/workspace'
import { band } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), warning: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
vi.stubGlobal('useHead', vi.fn())
const copy: WorkspaceProject = { id: 'p9', name: band(0).name, orgId: 'o1', role: 'admin', copying: { from: 'p1', percent: 12 } }
const project = ref<WorkspaceProject | null>(copy)
const followCopy = vi.fn(async () => {})
const duplicates = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ project, followCopy }))
vi.stubGlobal('useOrganisations', () => ({ duplicates }))
const Screen = (await import('./CopyingScreen.vue')).default
const show = () => mount(Screen, { props: { project: copy }, global: { plugins: [plugins] } })
const later = async () => {
  await vi.advanceTimersByTimeAsync(2000)
  await flushPromises()
}

beforeEach(() => {
  vi.useFakeTimers()
  resetNuxt()
  vi.clearAllMocks()
  project.value = copy
})
afterEach(() => vi.useRealTimers())

it('says how far it is, and that it is ready with the files that were missing', async () => {
  const w = show()
  expect(w.text()).toContain('12 % done. You can leave this page.')
  expect(w.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('12')
  await later()
  expect(toast.success).not.toHaveBeenCalled()
  project.value = { ...copy, copying: undefined }
  duplicates.mockResolvedValue({ duplicate: { projectId: 'p9', missingFiles: 1 } })
  await later()
  expect(duplicates).toHaveBeenCalledWith('p1')
  expect(toast.success).toHaveBeenCalledWith(`${copy.name} is ready`)
  expect(toast.warning).toHaveBeenCalledWith('1 media file was missing in the storage and is not in the copy.')
  await later()
  expect(followCopy).toHaveBeenCalledTimes(2)
})

it('warns of nothing when the source cannot be read', async () => {
  show()
  project.value = { ...copy, copying: undefined }
  duplicates.mockRejectedValue(new Error('refused'))
  await later()
  expect(toast.success).toHaveBeenCalled()
  expect(toast.warning).not.toHaveBeenCalled()
})

it('says nothing when the copy failed, and stops asking', async () => {
  show()
  project.value = { ...copy, id: 'p1', copying: undefined }
  await later()
  await later()
  expect(followCopy).toHaveBeenCalledOnce()
  expect(toast.success).not.toHaveBeenCalled()
})
