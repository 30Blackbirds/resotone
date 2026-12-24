// Where a person lands once an invitation let them in: the project it gave
// (US-R008), also when the first sign-in accepted it for them (US-R002,
// US-R020), and what they are told when a project is gone (US-R037).
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { navigateTo, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { Me } from '~/composables/useResonans'
import { workspaceFromMe } from '~/utils/workspace'
import { band, organisation } from '../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), warning: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const ORG = organisation(0).name
const P1 = band(0).name
const GONE = band(1).name
const answer = (more: Partial<Me> = {}) =>
  ({ orgs: [{ id: 'o1', name: ORG, role: 'member', projects: [{ id: 'p1', name: P1, role: 'editor' }] }], invitations: [], ...more }) as unknown as Me
const me = ref<Me | null>(null)
const meError = ref(false)
let next: Me | null = null
const ws = {
  me,
  meError,
  orgs: { get value() { return workspaceFromMe(me.value) } },
  loadMe: vi.fn(async () => {
    if (next) me.value = next
    else meError.value = true
  }),
  openProject: vi.fn(),
  openOrg: vi.fn(),
}
vi.stubGlobal('useWorkspace', () => ws)
const { useArrival } = await import('./useArrival')

beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  me.value = null
  meError.value = false
  next = answer()
})
const editor = { projectId: 'p1', projectName: P1, role: 'editor' }

it('opens the project the invitation gave, and welcomes the person', async () => {
  await useArrival().arrive([{ orgId: 'o1', granted: [editor], skipped: [] }])
  expect(ws.openProject).toHaveBeenCalledWith(expect.objectContaining({ id: 'p1', orgId: 'o1' }))
  expect(toast.success).toHaveBeenCalledWith(`Welcome to ${ORG}.`)
  expect(toast.warning).not.toHaveBeenCalled()
})

it('shows the organisation when the invitation gave no project', async () => {
  await useArrival().arrive([{ orgId: 'o1', granted: [], skipped: [] }])
  expect(ws.openOrg).toHaveBeenCalledWith('o1')
  expect(ws.openProject).not.toHaveBeenCalled()
})

it('says which project is gone, and still lets the person in', async () => {
  await useArrival().arrive([{ orgId: 'o1', granted: [], skipped: [{ projectId: 'p9', projectName: GONE, role: 'editor' }] }])
  expect(toast.warning).toHaveBeenCalledWith(`You did not get access to ${GONE}: it is no longer there.`)
  expect(ws.openOrg).toHaveBeenCalledWith('o1')
})

it('treats a granted project it cannot find as gone, unless the list was cut', async () => {
  const gone = { projectId: 'p9', role: 'editor' }
  await useArrival().arrive([{ orgId: 'o1', granted: [gone] }])
  expect(toast.warning).toHaveBeenCalledWith('You did not get access to a project: it is no longer there.')
  toast.warning.mockClear()
  next = answer({ truncated: true })
  await useArrival().arrive([{ orgId: 'o1', granted: [gone] }])
  expect(toast.warning).not.toHaveBeenCalled()
})

it('claims nothing when it cannot read what the person has', async () => {
  next = null
  await useArrival().arrive([{ orgId: 'o1', granted: [editor] }])
  expect(toast.success).not.toHaveBeenCalled()
  expect(toast.warning).not.toHaveBeenCalled()
  expect(navigateTo).toHaveBeenCalledWith('/')
})

it('lands a first sign-in where the invitation it accepted leads', async () => {
  next = answer({ accepted: [{ orgId: 'o1', orgRole: 'member', granted: [editor], skipped: [] }] })
  await useArrival().enter()
  expect(ws.openProject).toHaveBeenCalledOnce()
})

it('leaves everyone else where they are', async () => {
  await useArrival().enter()
  expect(ws.openProject).not.toHaveBeenCalled()
  expect(ws.openOrg).not.toHaveBeenCalled()
  expect(navigateTo).not.toHaveBeenCalled()
})
