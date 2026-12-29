// A project's Members page: inviting to the project through its organisation
// (US-R035), the invitations that wait (US-R036), and who can open it and why
// (US-R050).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { answer, clearRequests, refuse, request, stubManage, writes } from '~/test/manage'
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
const invitation = (id: string, email: string, projectId: string): OrgInvitation => ({
  id, orgId: 'o1', email, orgRole: 'member', status: 'pending',
  grants: [{ projectId, projectName: projectId === 'p1' ? P1 : P2, role: 'publisher' }],
  createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-15T00:00:00Z',
})
const api = {
  listInvitations: vi.fn(async () => [invitation('i1', EMAIL, 'p1'), invitation('i2', person(4).email, 'p2')]),
  createInvitation: vi.fn(),
  revokeInvitation: vi.fn(async () => ({})),
}
await stubManage(api)
vi.stubGlobal('useReread', (await import('~/composables/useReread')).useReread)
vi.stubGlobal('useInvitations', (await import('~/composables/useInvitations')).useInvitations)
const components = {
  InvitationsInviteDialog: (await import('~/components/invitations/InviteDialog.vue')).default,
  InvitationsActions: (await import('~/components/invitations/Actions.vue')).default,
  InvitationsPassOn: (await import('~/components/invitations/PassOn.vue')).default,
}
const Page = (await import('./members.vue')).default

const MEMBERS = '/api/v1/projects/p1/members'
const members = (...list: { via: string; role: string; status?: string }[]) =>
  answer(`GET ${MEMBERS}`, { members: list.map((m, i) => ({ personId: `m${i}`, displayName: person(i).name, email: person(i).email, status: 'active', ...m })) })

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
/** The role menu of a direct member: its button, and its roles once open. */
const role = () => w.get('.mr button')
const roles = () => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')]
async function choose(name: string) {
  await role().trigger('click')
  await flushPromises()
  roles().find((r) => r.textContent!.trim().startsWith(name))!.click()
  await flushPromises()
}
beforeEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  vi.clearAllMocks()
  clearRequests()
  members({ via: 'direct', role: 'editor' }, { via: 'organisation', role: 'admin' })
  enabled.value = true
})

it('lists the invitations to this project only', async () => {
  await open()
  expect(w.text()).toContain(EMAIL)
  expect(w.text()).toContain('Publisher · expires')
  expect(w.text()).not.toContain(person(4).email)
})

it('says when the mail of an invitation was given up (US-R380 AC-6)', async () => {
  api.listInvitations.mockResolvedValueOnce([{ ...invitation('i1', EMAIL, 'p1'), mailFailed: true }])
  await open()
  expect(w.text()).toContain('The email could not be delivered. Check the address.')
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
  expect(w.get('.gt-copy-box__value').text()).toBe(link)
})

it('sends an invitation again in the organisation (US-R036)', async () => {
  api.createInvitation.mockResolvedValue({ ...invitation('i3', EMAIL, 'p1'), mailed: true })
  await open()
  await press('Send again')
  expect(api.createInvitation).toHaveBeenCalledWith('o1', {
    email: EMAIL, orgRole: 'member', grants: [{ projectId: 'p1', role: 'publisher' }], expiresInDays: 14, replaces: 'i1',
  })
  expect(toast.success).toHaveBeenCalledWith('Invitation sent')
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
  expect(request).not.toHaveBeenCalled()
})

it('says who has access through the organisation, and offers no role for them', async () => {
  await open()
  const [direct, implicit] = w.findAll('.rz-row')
  expect(direct!.text()).not.toContain('through the organisation')
  expect(role().text()).toBe(`Role for ${person(0).name}: Editor`)
  expect(implicit!.text()).toContain('Admin, through the organisation')
  expect(implicit!.find('button').exists()).toBe(false)
})

it('says what each role can do where it is chosen, and which one they have (US-R050)', async () => {
  await open()
  await role().trigger('click')
  await flushPromises()
  expect(roles().map((r) => r.textContent!.replace(/\s+/g, ' ').trim())).toEqual([
    expect.stringMatching(/^Viewer ?Reads and comments/), expect.stringMatching(/^Reviewer ?Reads, comments, and approves/), expect.stringMatching(/^Editor ?Writes pages/),
    expect.stringMatching(/^Publisher ?Also publishes/), expect.stringMatching(/^Admin ?Also runs/),
  ])
  expect(roles().filter((r) => r.getAttribute('aria-current')).map((r) => r.textContent)).toEqual([expect.stringContaining('Editor')])
  roles()[2]!.click()
  await flushPromises()
  expect(writes()).toEqual([])
})

it('changes a role, and shows what the server then says', async () => {
  answer(`PUT ${MEMBERS}/m0`, {})
  await open()
  members({ via: 'direct', role: 'viewer', status: 'disabled' })
  await choose('Viewer')
  expect(writes()).toEqual([[`PUT ${MEMBERS}/m0`, { role: 'viewer' }, undefined]])
  expect(role().text()).toContain('Viewer')
  expect(w.get('.rz-row').text()).toContain('Disabled')
  expect(w.text()).toContain('Saved')
})

it('says why a role was refused, and when the members could not be read', async () => {
  refuse(`PUT ${MEMBERS}/m0`, 403)
  await open()
  refuse(`GET ${MEMBERS}`, 500)
  await choose('Viewer')
  expect(w.text()).toContain('You may not do this.')
  expect(w.text()).toContain('Could not load the members. Try again.')
})
