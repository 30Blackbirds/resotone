// Project settings, Members and roles: who can open the project and why
// (US-R050), giving and taking a role (US-R315, US-R317), inviting through its
// organisation (US-R035) and the invitations that wait (US-R036).
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import type { OrgInvitation } from '~/composables/useResonans'
import { answer, button, clearRequests, dialogText, press, refuse, request, stubManage, writes } from '~/test/manage'
import { accounts, stubNuxt } from '~/test/nuxt'
import { loadMe, openPage, org, project, resetSettings, signedIn, stubSettings } from '~/test/settings'
import { band, person } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
await stubSettings()
const EMAIL = person(3).email
const [P1, P2] = [project.name, band(1).name]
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
  NuxtLink: { name: 'NuxtLink', props: ['to'], template: '<a><slot /></a>' },
  InvitationsPassOn: (await import('~/components/invitations/PassOn.vue')).default,
}
const Page = (await import('./MembersPage.vue')).default

const MEMBERS = '/api/v1/projects/p1/members'
type Member = { role: string; displayName?: string; orgRole?: string; status?: string; email?: string; personId?: string }
/** The members the server has, each the fake person of that number. */
const members = (...list: Member[]) =>
  answer(`GET ${MEMBERS}?everyone=1`, {
    members: list.map((m, i) => ({ personId: `m${i}`, displayName: person(i).name, email: person(i).email, status: 'active', orgRole: 'member', via: 'direct', ...m })),
  })

let w: VueWrapper
const open = async () => (w = await openPage(Page, components))
const row = (i: number) => w.findAll('tbody tr')[i]!
const choose = async (i: number, role: string) => {
  await row(i).get('select').setValue(role)
  await flushPromises()
}
beforeEach(() => {
  resetSettings()
  vi.clearAllMocks()
  clearRequests()
  members({ role: 'editor' }, { role: 'admin', orgRole: 'admin' }, { role: 'admin', orgRole: 'owner' }, { role: 'none', email: '' })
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

it('US-R381 AC-5: makes a new link to pass on where no email can be sent', async () => {
  accounts.value = { email: false }
  const link = 'https://cms.example.com/invite#token'
  api.createInvitation.mockResolvedValue({ ...invitation('i3', EMAIL, 'p1'), mailed: false, link })
  await open()
  expect(button('Send again')).toBeUndefined()
  await press('Make a new link')
  expect(api.createInvitation).toHaveBeenCalledWith('o1', expect.objectContaining({ email: EMAIL, replaces: 'i1' }))
  expect(w.text()).toContain(`No email was sent. Send this link to ${EMAIL}:`)
  expect(w.get('.gt-copy-box__value').text()).toBe(link)
  expect(toast.success).not.toHaveBeenCalled()
})

it('withdraws an invitation in the organisation', async () => {
  await open()
  await press('Withdraw')
  await press('Withdraw invitation')
  expect(api.revokeInvitation).toHaveBeenCalledWith('o1', 'i1')
})

it('has nobody to invite in development mode', async () => {
  signedIn.value = false
  await open()
  expect(w.text()).not.toContain('Invite to project')
  expect(api.listInvitations).not.toHaveBeenCalled()
  expect(request).not.toHaveBeenCalled()
})

it('sends an open invitation again from the dialog, when the address has one', async () => {
  api.createInvitation.mockRejectedValueOnce({ status: 409, data: { code: 'already_invited' } })
  await open()
  await press('Invite to project')
  const email = document.body.querySelector<HTMLInputElement>('input[type="email"]')!
  email.value = EMAIL
  email.dispatchEvent(new Event('input'))
  await flushPromises()
  await press('Send invitation')
  api.createInvitation.mockResolvedValue({ ...invitation('i3', EMAIL, 'p1'), mailed: true })
  await press('Send it again')
  expect(api.createInvitation).toHaveBeenCalledTimes(2)
  expect(api.createInvitation).toHaveBeenLastCalledWith('o1', expect.objectContaining({ email: EMAIL, replaces: 'i1' }))
})

it('US-R315: says who has the role from the organisation, where it cannot be changed', async () => {
  await open()
  expect(w.findAll('thead th').map((x) => x.text()).slice(0, 2)).toEqual(['Name', 'Role'])
  expect(row(1).text()).toContain('Admin, through the organisation')
  expect(row(2).text()).toContain(`Admin, owner of ${org.name}`)
  for (const i of [1, 2]) expect(row(i).find('select, button').exists()).toBe(false)
})

it('US-R069: shows an owner whose address is left out by name, and says so when there is no name', async () => {
  members({ role: 'admin', orgRole: 'owner', email: '' }, { role: 'admin', orgRole: 'owner', displayName: '', email: '' })
  await open()
  expect(row(0).get('.mp__who').text()).toBe(`${person(0).name.slice(0, 1)}${person(0).name}`)
  expect(row(1).get('.mp__who').text()).toBe('?No name')
  expect(w.find('.mp__detail').exists()).toBe(false)
})

it('US-R315: changes roles with one Save, and shows what the server then has', async () => {
  answer(`PUT ${MEMBERS}/m0`, {})
  answer(`PUT ${MEMBERS}/m3`, {})
  await open()
  expect(row(3).get<HTMLSelectElement>('select').element.selectedOptions[0]!.text).toBe('No access')
  await choose(0, 'publisher')
  await choose(3, 'viewer')
  expect(writes()).toEqual([])
  members({ role: 'publisher', status: 'disabled' })
  await press('Save')
  expect(writes()).toEqual([[`PUT ${MEMBERS}/m0`, { role: 'publisher' }, undefined], [`PUT ${MEMBERS}/m3`, { role: 'viewer' }, undefined]])
  expect(row(0).get('select').element.value).toBe('publisher')
  expect(row(0).text()).toContain('Disabled')
  expect(w.get('.sp__save [role="status"]').text()).toBe('Saved')
  expect(loadMe).not.toHaveBeenCalled()
})

it('US-R315: reads again what the person may do when their own role is changed', async () => {
  members({ role: 'admin', personId: 'me' })
  answer(`PUT ${MEMBERS}/me`, {})
  await open()
  expect(row(0).find('button').exists()).toBe(false)
  await choose(0, 'editor')
  await press('Save')
  expect(loadMe).toHaveBeenCalledOnce()
})

it('offers the roles there are, and keeps one that is not given here', async () => {
  members({ role: 'developer' })
  await open()
  expect(row(0).findAll('option').map((o) => o.text()).filter(Boolean)).toEqual(['Viewer', 'Reviewer', 'Editor', 'Publisher', 'Admin', 'Developer'])
  expect(w.get('.mp__roles').text()).toContain('Publisher')
})

it('says why a role was refused and keeps the choice, and when the members could not be read', async () => {
  refuse(`PUT ${MEMBERS}/m0`, 403)
  await open()
  await choose(0, 'viewer')
  await press('Save')
  expect(w.get('[role="alert"]').text()).toContain('You may not do this.')
  expect(row(0).get('select').element.value).toBe('viewer')
  refuse(`GET ${MEMBERS}?everyone=1`, 500)
  resetSettings()
  expect((await open()).text()).toContain('Could not load the members. Try again.')
})

it('US-R316: takes a person off the project after a question that says what stays', async () => {
  answer(`DELETE ${MEMBERS}/m0`, {})
  await open()
  await press(`Remove from project: ${person(0).name}`)
  expect(dialogText()).toContain('They can no longer open the project. Their drafts and comments stay in it, and they keep their other projects.')
  expect(writes()).toEqual([])
  members({ role: 'none', email: '' })
  await press('Remove from project')
  expect(writes()).toEqual([[`DELETE ${MEMBERS}/m0`, undefined, undefined]])
  expect(toast.success).toHaveBeenCalledWith('Member removed')
  expect(row(0).get('select').element.value).toBe('none')
  expect(button(`Remove from project: ${person(0).name}`)).toBeUndefined()
})

it('explains the roles to give, and one Studio does not offer only when somebody has it', async () => {
  const explained = () => w.findAll('.mp__roles dt').map((x) => x.text())
  await open()
  expect(explained()).toEqual(['Viewer', 'Reviewer', 'Editor', 'Publisher', 'Admin'])
  members({ role: 'developer' })
  await open()
  expect(explained()).toEqual(['Viewer', 'Reviewer', 'Editor', 'Publisher', 'Developer', 'Admin'])
})

it('US-R340: tells who may change members that Activity shows who did what, and leads there', async () => {
  await open()
  const link = w.findAllComponents({ name: 'NuxtLink' }).find((l) => l.text() === 'Activity')
  expect(w.text()).toContain('Activity shows who changed members and roles')
  expect(link!.props('to')).toEqual({ query: { overlay: 'activity', tab: 'people' } })
})
