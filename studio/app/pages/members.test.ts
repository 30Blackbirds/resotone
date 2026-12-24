// A project's Members page: inviting to the project through its organisation
// (US-R035), and the invitations that wait (US-R036).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { OrgInvitation } from '~/composables/useResonans'
import { band, organisation, person } from '../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const EMAIL = person(3).email
const [P1, P2] = [band(0).name, band(1).name]
const project = { id: 'p1', name: P1, orgId: 'o1', role: 'admin' as const }
const org = { id: 'o1', name: organisation(0).name, role: 'member' as const, canCreateProject: false, projects: [project] }
vi.stubGlobal('useWorkspace', () => ({ org: ref(org), project: ref(project) }))
const enabled = ref(true)
vi.stubGlobal('useAuth', () => ({ enabled }))
vi.stubGlobal('useAsyncData', async (_: string, get: () => Promise<unknown>) => ({ data: ref(await get()), error: ref(null), refresh: vi.fn() }))
const invitation = (id: string, email: string, projectId: string): OrgInvitation => ({
  id, orgId: 'o1', email, orgRole: 'member', status: 'pending',
  grants: [{ projectId, projectName: projectId === 'p1' ? P1 : P2, role: 'publisher' }],
  createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-15T00:00:00Z',
})
const api = {
  listUsers: vi.fn(async () => []),
  setUserRole: vi.fn(),
  listInvitations: vi.fn(async () => [invitation('i1', EMAIL, 'p1'), invitation('i2', person(4).email, 'p2')]),
  createInvitation: vi.fn(),
  revokeInvitation: vi.fn(async () => ({})),
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useInvitations', (await import('~/composables/useInvitations')).useInvitations)
const components = {
  CopyBox: (await import('~/components/CopyBox.vue')).default,
  InvitationsInviteDialog: (await import('~/components/invitations/InviteDialog.vue')).default,
  InvitationsWithdraw: (await import('~/components/invitations/Withdraw.vue')).default,
  InvitationsPassOn: (await import('~/components/invitations/PassOn.vue')).default,
}
const Page = (await import('./members.vue')).default

let w: VueWrapper
async function open() {
  w = mount(defineComponent({ render: () => h(Suspense, null, { default: () => h(Page) }) }), {
    global: { plugins: [plugins], components, stubs: { SettingsTabs: true } },
    attachTo: document.body,
  })
  await flushPromises()
}
async function press(name: string) {
  ;[...document.body.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)!.click()
  await flushPromises()
}
beforeEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  vi.clearAllMocks()
  enabled.value = true
})

it('lists the invitations to this project only', async () => {
  await open()
  expect(w.text()).toContain(EMAIL)
  expect(w.text()).toContain('Can publish')
  expect(w.text()).not.toContain(person(4).email)
})

it('invites to the project as a member of its organisation, and shows the link when no mail was sent', async () => {
  const link = 'https://cms.example.com/invite#token'
  api.createInvitation.mockResolvedValue({ ...invitation('i3', EMAIL, 'p1'), mailed: false, link })
  await open()
  await press('Invite to project')
  const email = document.body.querySelector<HTMLInputElement>('input[type="email"]')!
  email.value = EMAIL
  email.dispatchEvent(new Event('input'))
  await flushPromises()
  await press('Send invitation')
  expect(api.createInvitation).toHaveBeenCalledWith('o1', expect.objectContaining({ orgRole: 'member', grants: [{ projectId: 'p1', role: 'editor' }] }))
  expect(w.get('code').text()).toBe(link)
})

it('withdraws an invitation in the organisation', async () => {
  await open()
  await press('Withdraw')
  await press('Withdraw invitation')
  expect(api.revokeInvitation).toHaveBeenCalledWith('o1', 'i1')
})

it('has nobody to invite in development mode', async () => {
  enabled.value = false
  await open()
  expect(w.text()).not.toContain('Invite to project')
  expect(api.listInvitations).not.toHaveBeenCalled()
})
