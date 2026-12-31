// The organisation's Members page (US-R027): who is in it and what they may
// do, who is invited, and inviting someone (US-R035, US-R036), and disabling
// and removing someone (US-R031, US-R032).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { clearRequests, dialogText, manageComponents, refuse, request, stubManage, writes, answer } from '~/test/manage'
import { activity } from '~/test/activity'
import { accounts, plugins, resetNuxt, route, router, stubNuxt } from '~/test/nuxt'
import type { OrgInvitation, OrgMember, OrgMemberList } from '~/composables/useResonans'
import type { WorkspaceOrg } from '~/utils/workspace'
import { band, organisation, person } from '../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const ORG = organisation(0).name
const P1 = band(0).name
const P2 = band(1).name
const [OWNER, ADMIN, MEMBER, INVITED] = [person(0), person(1), person(2), person(3)]

const org = ref<WorkspaceOrg>()
const openProject = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ org, openProject, me: ref({ person: { id: OWNER.email } }), endAccess: vi.fn(), loadMe: vi.fn() }))
vi.stubGlobal('useInstallation', () => ({ info: ref(null) }))
const enabled = ref(true)
vi.stubGlobal('useAuth', () => ({ enabled }))
const member = (p: { name: string; email: string }, role: string, projects: OrgMember['projects'] = []): OrgMember => ({
  personId: p.email,
  displayName: p.name,
  email: p.email,
  role,
  status: 'active',
  source: 'invitation',
  projects,
})
const invitation = (status: OrgInvitation['status'], more: Partial<OrgInvitation> = {}): OrgInvitation => ({
  id: 'i1',
  orgId: 'o1',
  email: INVITED.email,
  orgRole: 'member',
  status,
  grants: [{ projectId: 'p1', projectName: P1, role: 'editor' }],
  createdAt: '2026-12-01T00:00:00Z',
  expiresAt: '2026-12-15T00:00:00Z',
  ...more,
})
const api = {
  listInvitations: vi.fn(async (): Promise<OrgInvitation[]> => []),
  createInvitation: vi.fn(),
  revokeInvitation: vi.fn(async () => ({})),
}
const MEMBERS = 'GET /api/v1/organisations/o1/members'
const members = (list: OrgMemberList) => answer(MEMBERS, list)
await stubManage(api)
vi.stubGlobal('useReread', (await import('~/composables/useReread')).useReread)
vi.stubGlobal('useInvitations', (await import('~/composables/useInvitations')).useInvitations)
const components = {
  ...(await manageComponents()),
  InvitationsInviteDialog: (await import('~/components/invitations/InviteDialog.vue')).default,
  InvitationsActions: (await import('~/components/invitations/Actions.vue')).default,
  InvitationsPassOn: (await import('~/components/invitations/PassOn.vue')).default,
  OrganisationWhatHappened: (await import('~/components/organisation/WhatHappened.vue')).default,
}
const Page = (await import('./organization.vue')).default

let page: VueWrapper
async function open(role: WorkspaceOrg['role'] = 'owner', more: Partial<WorkspaceOrg> = {}) {
  org.value = {
    id: 'o1',
    name: ORG,
    role,
    canCreateProject: role !== 'member',
    projects: [
      { id: 'p1', name: P1, orgId: 'o1', role: 'admin' },
      { id: 'p2', name: P2, orgId: 'o1', role: 'admin' },
    ],
    ...more,
  }
  page = mount(Page, { global: { plugins: [plugins], components }, attachTo: document.body })
  await flushPromises()
}
/** What each row says; the initials before a name are decoration. */
const rows = () =>
  page.findAll('tbody tr').map((r) =>
    r.findAll('td').slice(0, 4).map((c) => c.text().replace(c.find('.gt-avatar').exists() ? c.get('.gt-avatar').text() : '', '').trim()),
  )
const button = (name: string) => [...document.body.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)
async function press(name: string) {
  const b = button(name)
  if (!b) throw new Error(`no button ${name}`)
  b.click()
  await flushPromises()
}

beforeEach(() => {
  page?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  vi.clearAllMocks()
  enabled.value = true
  clearRequests()
  answer('GET /api/v1/organisations/o1/contacts', { contacts: [{ personId: 'x', displayName: OWNER.name, role: 'owner' }] })
  members({
    memberCount: 3,
    members: [
      member(OWNER, 'owner'),
      member(ADMIN, 'admin'),
      member(MEMBER, 'member', [{ projectId: 'p1', name: P1, role: 'editor' }]),
    ],
  })
  api.listInvitations.mockResolvedValue([])
})

describe('the members', () => {
  it('names each role, and says All for those who reach every project', async () => {
    await open()
    expect(page.findAll('th').map((h) => h.text()).slice(0, 4)).toEqual(['Name', 'Email', 'Role in organisation', 'Projects'])
    expect(rows()).toEqual([
      [OWNER.name, OWNER.email, 'Owner', 'All'],
      [ADMIN.name, ADMIN.email, 'Admin', 'All'],
      [MEMBER.name, MEMBER.email, 'Member', `${P1}, editor`],
    ])
  })

  it('says None for a member with no project', async () => {
    members({ memberCount: 1, members: [member(MEMBER, 'member')] })
    await open()
    expect(rows()[0]![3]).toBe('None')
  })

  it('says where a member\'s project role is set, and nothing about the sign-in provider', async () => {
    await open()
    expect(page.text()).toContain('A member\'s role per project is set in the project\'s settings')
    expect(page.text()).not.toContain('OpenID')
  })

  it('shows a plain member only how many there are, and asks for no invitations', async () => {
    members({ memberCount: 3 })
    await open('member')
    expect(page.text()).toContain('3 members')
    expect(page.text()).toContain(`Owners and admins: ${OWNER.name}`)
    expect(page.find('table').exists()).toBe(false)
    expect(button('Invite member')).toBeUndefined()
    expect(api.listInvitations).not.toHaveBeenCalled()
  })

  it('tells a project admin whom to ask while the organisation has no owner (US-R064 AC-5)', async () => {
    answer('GET /api/v1/organisations/o1/contacts', { contacts: [] })
    members({ memberCount: 3 })
    await open('member')
    expect(page.text()).toContain('This organisation has no owner. Ask the administrator of this installation to name one.')
  })

  it('has nobody to invite in development mode', async () => {
    enabled.value = false
    await open()
    expect(button('Invite member')).toBeUndefined()
    expect(api.listInvitations).not.toHaveBeenCalled()
  })
})

describe('the invited', () => {
  it('stand after the members as Invited, with what they will get', async () => {
    api.listInvitations.mockResolvedValue([invitation('pending')])
    await open()
    expect(page.findAll('tbody tr')[3]!.get('.gt-avatar').text()).toBe('?')
    expect(rows()[3]).toEqual(['Invited', INVITED.email, 'Member', `${P1}, editor`])
  })

  it('are said to have got no mail when it was given up, also while the page is open (US-R380 AC-6)', async () => {
    const createdAt = new Date().toISOString()
    api.listInvitations.mockResolvedValue([invitation('pending', { createdAt })])
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    try {
      await open()
      expect(page.text()).not.toContain('could not be delivered')
      api.listInvitations.mockResolvedValue([invitation('pending', { createdAt, mailFailed: true })])
      vi.advanceTimersByTime(15_000)
      await flushPromises()
      expect(rows()[3]![1]).toContain('The email could not be delivered. Check the address.')
      vi.advanceTimersByTime(60_000)
      expect(api.listInvitations).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('are withdrawn after a question', async () => {
    api.listInvitations.mockResolvedValue([invitation('pending')])
    await open()
    await press('Withdraw')
    expect(api.revokeInvitation).not.toHaveBeenCalled()
    expect(document.body.textContent).toContain(`The link ${INVITED.email} got stops working.`)
    api.listInvitations.mockResolvedValue([invitation('revoked')])
    await press('Withdraw invitation')
    expect(api.revokeInvitation).toHaveBeenCalledWith('o1', 'i1')
    expect(rows()).toHaveLength(3)
    expect(toast.success).toHaveBeenCalledWith('Invitation withdrawn')
  })

  it('are sent the invitation again with one click, and a second click sends no other (US-R036)', async () => {
    api.listInvitations.mockResolvedValue([invitation('pending')])
    await open()
    let answered!: (i: unknown) => void
    api.createInvitation.mockReturnValue(new Promise((r) => (answered = r)))
    const again = button('Send again')!
    again.click()
    again.click()
    await flushPromises()
    expect(again.disabled).toBe(true)
    expect(api.createInvitation.mock.calls).toEqual([
      ['o1', { email: INVITED.email, orgRole: 'member', grants: [{ projectId: 'p1', role: 'editor' }], expiresInDays: 14, replaces: 'i1' }],
    ])
    const link = 'https://cms.example.com/invite#token'
    api.listInvitations.mockResolvedValue([invitation('pending', { id: 'i2' }), invitation('revoked')])
    answered({ ...invitation('pending', { id: 'i2' }), mailed: false, link })
    await flushPromises()
    expect(rows()).toHaveLength(4)
    expect(page.get('.gt-copy-box__value').text()).toBe(link)
    expect(button('Send again')!.disabled).toBe(false)
    expect(button('Withdraw')).toBeDefined()
  })

  it('are given a new link to pass on where no email can be sent, and one that ran out is renewed (US-R381 AC-5)', async () => {
    accounts.value = { email: false }
    const link = 'https://cms.example.com/invite#token'
    api.listInvitations.mockResolvedValue([invitation('pending'), invitation('expired', { id: 'i0', email: person(4).email })])
    await open()
    expect(button('Send again')).toBeUndefined()
    expect(button('Renew')).toBeDefined()
    api.createInvitation.mockResolvedValue({ ...invitation('pending', { id: 'i2' }), mailed: false, link })
    await press('Make a new link')
    expect(api.createInvitation).toHaveBeenCalledWith('o1', expect.objectContaining({ email: INVITED.email, replaces: 'i1' }))
    expect(page.text()).toContain(`No email was sent. Send this link to ${INVITED.email}:`)
    expect(page.get('.gt-copy-box__value').text()).toBe(link)
    expect(toast.success).not.toHaveBeenCalled()
  })

  it.each([
    ['expired', 'Invitation expired'],
    ['declined', 'Invitation declined'],
  ] as const)('say when an invitation is %s, and can be invited again', async (status, text) => {
    api.listInvitations.mockResolvedValue([invitation(status)])
    await open()
    expect(rows()[3]![0]).toBe(text)
    api.createInvitation.mockResolvedValue({ ...invitation('pending', { id: 'i2' }), mailed: true })
    api.listInvitations.mockResolvedValue([invitation('pending', { id: 'i2' }), invitation(status)])
    await press('Renew')
    expect(api.createInvitation).toHaveBeenCalledWith('o1', {
      email: INVITED.email,
      orgRole: 'member',
      grants: [{ projectId: 'p1', role: 'editor' }],
      expiresInDays: 14,
    })
    expect(rows()[3]![0]).toBe('Invited')
  })

  it('renews without a project that is gone, and says which', async () => {
    const grants = [{ projectId: 'p1', projectName: P1, role: 'editor' }, { projectId: 'p9', projectName: P2, role: 'viewer', gone: true }]
    api.listInvitations.mockResolvedValue([invitation('expired', { grants })])
    await open()
    expect(rows()[3]![3]).toBe(`${P1}, editor`)
    api.createInvitation.mockResolvedValue({ ...invitation('pending', { id: 'i2' }), mailed: true })
    await press('Renew')
    expect(api.createInvitation).toHaveBeenCalledWith('o1', expect.objectContaining({ grants: [{ projectId: 'p1', role: 'editor' }] }))
    expect(toast.warning).toHaveBeenCalledWith(`The new invitation gives no access to ${P2}: it is no longer there.`)
  })

  it('reads the list again when renewing was refused, so the next try knows what changed', async () => {
    api.listInvitations.mockResolvedValue([invitation('expired')])
    await open()
    api.createInvitation.mockRejectedValue({ status: 400, data: {} })
    await press('Renew')
    expect(toast.error).toHaveBeenCalledWith('The invitation could not be sent. Try again.')
    expect(api.listInvitations).toHaveBeenCalledTimes(2)
  })

  it('says so when they could not be loaded, with the members still there', async () => {
    api.listInvitations.mockRejectedValue(new Error('down'))
    await open()
    expect(rows()).toHaveLength(3)
    expect(page.text()).toContain('Could not load the invitations. Try again.')
  })
})

describe('Invite member', () => {
  async function invite() {
    await press('Invite member')
    const email = document.body.querySelector<HTMLInputElement>('input[type="email"]')!
    email.value = INVITED.email
    email.dispatchEvent(new Event('input'))
    await flushPromises()
    api.listInvitations.mockResolvedValue([invitation('pending')])
    await press('Send invitation')
  }

  it('sends it and shows the person as invited', async () => {
    api.createInvitation.mockResolvedValue({ ...invitation('pending'), mailed: true })
    await open()
    await invite()
    expect(toast.success).toHaveBeenCalledWith('Invitation sent')
    expect(rows()[3]![0]).toBe('Invited')
    expect(page.find('.gt-copy-box__value').exists()).toBe(false)
  })

  it('shows the link to pass on when no mail was sent (US-R014)', async () => {
    const link = 'https://cms.example.com/invite#token'
    api.createInvitation.mockResolvedValue({ ...invitation('pending'), mailed: false, link })
    await open()
    await invite()
    expect(page.get('.gt-copy-box__value').text()).toBe(link)
    expect(page.text()).toContain(`No email was sent. Send this link to ${INVITED.email}:`)
    expect(toast.success).not.toHaveBeenCalled()
  })
})

describe('disabling and removing', () => {
  /** The actions offered in each member's row. */
  const actions = () => page.findAll('tbody tr').map((r) => r.findAll('button').map((b) => b.text()))

  it.each([
    ['owner', [[], ['Disable', 'Remove'], ['Disable', 'Remove']]],
    ['admin', [[], ['Disable', 'Remove'], ['Disable', 'Remove']]],
  ] as const)('offers an %s what they may do, and nothing about themselves', async (role, want) => {
    await open(role)
    expect(actions()).toEqual(want)
  })

  it('offers an admin nothing about an owner', async () => {
    members({ memberCount: 2, members: [member(MEMBER, 'owner'), member(ADMIN, 'admin')] })
    await open('admin')
    expect(actions()).toEqual([[], ['Disable', 'Remove']])
  })

  it('asks before it removes, saying what is lost and what is kept', async () => {
    const REMOVE = `DELETE /api/v1/organisations/o1/members/${encodeURIComponent(MEMBER.email)}`
    answer(REMOVE, {})
    await open()
    page.findAll('tbody tr')[2]!.findAll('button')[1]!.element.click()
    await flushPromises()
    expect(writes()).toEqual([])
    for (const say of [`${MEMBER.name} loses access`, 'Open invitations to them are withdrawn', 'What they made stays', 'API keys they created keep working']) expect(dialogText()).toContain(say)
    members({ memberCount: 2, members: [member(OWNER, 'owner'), member(ADMIN, 'admin')] })
    await press('Remove member')
    expect(writes().map(([k]) => k)).toEqual([REMOVE])
    expect(rows()).toHaveLength(2)
    expect(api.listInvitations).toHaveBeenCalledTimes(2)
    expect(toast.success).toHaveBeenCalledWith(`${MEMBER.name} is removed. API keys they created keep working.`)
  })

  it('disables and enables, and the row says so', async () => {
    const path = `POST /api/v1/organisations/o1/members/${encodeURIComponent(MEMBER.email)}`
    answer(`${path}/disable`, {})
    answer(`${path}/enable`, {})
    await open()
    members({ memberCount: 1, members: [{ ...member(MEMBER, 'member'), status: 'disabled' }] })
    page.findAll('tbody tr')[2]!.findAll('button')[0]!.element.click()
    await flushPromises()
    expect(rows()[0]![0]).toContain('Disabled')
    await press('Enable')
    expect(writes().map(([k]) => k)).toEqual([`${path}/disable`, `${path}/enable`])
  })

  it('says why a change was refused', async () => {
    refuse(`POST /api/v1/organisations/o1/members/${encodeURIComponent(ADMIN.email)}/disable`, 409, 'last_owner')
    await open()
    page.findAll('tbody tr')[1]!.findAll('button')[0]!.element.click()
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith(expect.stringContaining('Promote another owner first'))
  })

  it('tells a disabled member so, asks for nothing, and offers nothing', async () => {
    await open('admin', { disabled: true })
    expect(page.text()).toContain(`Your account is disabled in ${ORG}.`)
    expect(page.findAll('button')).toEqual([])
    expect(request).not.toHaveBeenCalled()
  })
})

describe('What happened (US-R348)', () => {
  const FEED = 'GET /api/v1/organisations/o1/activity'
  const project = (id: string, exists: boolean) => activity('project.renamed', { id, kind: 'projects', target: { type: 'project', id, title: id, exists } })
  const tabs = () => page.findAll('[role="tab"]').map((x) => x.text())
  const show = async (role: WorkspaceOrg['role'] = 'owner', more: Partial<WorkspaceOrg> = {}) => {
    route.query = { tab: 'activity' }
    await open(role, more)
  }
  const asked = () => request.mock.calls.filter(([path]) => path.endsWith('/activity')).map(([, o]) => (o as { query: object }).query)
  beforeEach(() => answer(FEED, { entries: [project('p1', true), project('p9', true), project('p2', false)], nextCursor: null, timeZone: 'UTC', daysKept: 90 }))

  it.each(['owner', 'admin'] as const)('is a tab beside Members for an %s, and is in the address', async (role) => {
    await open(role)
    expect(tabs()).toEqual(['Members', 'What happened'])
    expect(asked()).toEqual([])
    await page.findAll('[role="tab"]')[1]!.trigger('click')
    await flushPromises()
    expect(router.push).toHaveBeenCalledWith({ query: { tab: 'activity' } })
    expect(page.get('h1').text()).toBe('What happened')
    expect(button('Invite member')).toBeUndefined()
    await page.findAll('[role="tab"]')[0]!.trigger('click')
    await flushPromises()
    expect(route.query.tab).toBeUndefined()
    expect(page.get('h1').text()).toBe('Members')
  })

  it('is no tab for a member, also at its address, nor when the organisation is disabled', async () => {
    members({ memberCount: 3 })
    await show('member')
    expect([tabs(), page.get('h1').text(), asked()]).toEqual([[], 'Members', []])
    page.unmount()
    await show('owner', { disabled: true })
    expect([tabs(), page.get('h1').text(), asked()]).toEqual([[], 'Members', []])
  })

  it('asks for days on the reader\'s own clock, and by member and kind', async () => {
    await show()
    const timeZone = new Intl.DateTimeFormat().resolvedOptions().timeZone
    expect(asked()).toEqual([expect.objectContaining({ timeZone })])
    const [who, kind] = page.findAll('select')
    expect(who!.findAll('option').map((o) => o.text())).toEqual(['All members', OWNER.name, ADMIN.name, MEMBER.name])
    expect(kind!.findAll('option').map((o) => o.text())).toEqual(['All kinds', 'Projects', 'People and invitations', 'Organisation'])
    await kind!.setValue('people')
    await flushPromises()
    expect(asked().at(-1)).toMatchObject({ timeZone, kind: 'people' })
    expect(page.text()).toContain('Kept for 90 days on this installation. What happens inside a project is in its own Activity')
  })

  it('narrows nothing in the next organisation', async () => {
    await show()
    const kind = () => page.get<HTMLSelectElement>('select[aria-label="Kind"]')
    await kind().setValue('people')
    answer('GET /api/v1/organisations/o2/activity', { entries: [], nextCursor: null, timeZone: 'UTC', daysKept: 90 })
    org.value = { ...org.value!, id: 'o2' }
    await flushPromises()
    expect(asked().at(-1)).toMatchObject({ kind: undefined })
    expect(kind().element.value).toBe('')
  })

  it('has no Export (US-R346)', async () => {
    await show()
    expect(page.find('.af__foot').exists()).toBe(true)
    expect(button('Export')).toBeUndefined()
  })

  it('leads to a project that is there and that the reader can open', async () => {
    await show()
    const links = page.findAll('button.af__said')
    expect(links).toHaveLength(1)
    await links[0]!.trigger('click')
    expect(openProject).toHaveBeenCalledWith(expect.objectContaining({ id: 'p1' }))
  })
})
