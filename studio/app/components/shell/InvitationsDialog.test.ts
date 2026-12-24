// The person's own pending invitations (US-R037, US-R009): opened from the
// menu bar, each accepted or declined on its own.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'
import { band, organisation } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const [ORG, ORG2] = [organisation(0).name, organisation(1).name]
const P1 = band(0).name
const first = { id: 'i1', orgId: 'o1', orgName: ORG, orgRole: 'member', grants: [{ projectId: 'p1', projectName: P1, role: 'editor' }] }
const second = { id: 'i2', orgId: 'o2', orgName: ORG2, orgRole: 'admin', grants: [] }
const me = ref<unknown>(null)
const loadMe = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ me, loadMe, projectOpen: ref(false) }))
const arrive = vi.fn()
vi.stubGlobal('useArrival', () => ({ arrive }))
const api = { acceptPending: vi.fn(), declinePending: vi.fn() }
vi.stubGlobal('useResonans', () => api)
const { errorCode, errorStatus } = await import('~/utils/shell')
vi.stubGlobal('errorCode', errorCode)
vi.stubGlobal('errorStatus', errorStatus)
const { useShell } = await stubShell()
const Dialog = (await import('./InvitationsDialog.vue')).default

let w: VueWrapper
beforeEach(async () => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  vi.clearAllMocks()
  me.value = { invitations: [first, second] }
  w = mount(Dialog, { global: { plugins: [plugins] }, attachTo: document.body })
  useShell().openDialog('invitations')
  await flushPromises()
})
const items = () => [...document.body.querySelectorAll('li')]
async function press(row: number, name: string) {
  ;[...items()[row]!.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)!.click()
  await flushPromises()
}

it('lists each with its organisation and what it gives', () => {
  expect(items().map((i) => i.querySelector('.inv__what')?.textContent?.trim())).toEqual([`${P1}, editor`, 'Admin'])
  expect(items()[0]!.textContent).toContain(ORG)
  expect(items()[1]!.textContent).toContain(ORG2)
})

it('accepts one and goes to what it gave', async () => {
  const acceptance = { orgId: 'o1', orgRole: 'member', granted: first.grants, skipped: [] }
  api.acceptPending.mockResolvedValue(acceptance)
  await press(0, 'Accept')
  expect(api.acceptPending).toHaveBeenCalledWith('i1')
  expect(useShell().dialog.value).toBeNull()
  expect(arrive).toHaveBeenCalledWith([acceptance])
})

it('declines one and keeps the other', async () => {
  loadMe.mockImplementation(() => (me.value = { invitations: [second] }))
  await press(0, 'Decline')
  expect(api.declinePending).toHaveBeenCalledWith('i1')
  expect(toast.success).toHaveBeenCalledWith('Invitation declined')
  expect(items()).toHaveLength(1)
  expect(useShell().dialog.value).toBe('invitations')
  loadMe.mockImplementation(() => (me.value = { invitations: [] }))
  await press(0, 'Decline')
  expect(useShell().dialog.value).toBeNull()
})

it('says when one was closed in the meantime, and reads the list again', async () => {
  api.acceptPending.mockRejectedValue({ status: 409 })
  await press(0, 'Accept')
  expect(toast.error).toHaveBeenCalledWith('This invitation is no longer open.')
  expect(loadMe).toHaveBeenCalled()
  expect(arrive).not.toHaveBeenCalled()
})

it('says when the person is in as many organisations as they can be', async () => {
  api.acceptPending.mockRejectedValue({ status: 409, data: { code: 'too_many_organisations' } })
  await press(0, 'Accept')
  expect(toast.error).toHaveBeenCalledWith('You are already in as many organisations as one person can be.')
})

it('names the organisation on each button', () => {
  const names = items().map((li) => [...li.querySelectorAll('button')].map((b) => b.getAttribute('aria-label')))
  expect(names).toEqual([ORG, ORG2].map((o) => [`Decline the invitation to ${o}`, `Accept the invitation to ${o}`]))
})

it('says when the answer did not get through', async () => {
  api.declinePending.mockRejectedValue({ status: 500 })
  await press(0, 'Decline')
  expect(toast.error).toHaveBeenCalledWith('Something went wrong. Try again.')
})
