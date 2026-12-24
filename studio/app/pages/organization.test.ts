// The organisation's Members page (US-R027): who is in it and what they may
// do, who is invited, and inviting someone (US-R035, US-R036).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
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
vi.stubGlobal('useWorkspace', () => ({ org }))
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
  orgMembers: vi.fn(async (): Promise<OrgMemberList> => ({ memberCount: 3 })),
  listInvitations: vi.fn(async (): Promise<OrgInvitation[]> => []),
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
const Page = (await import('./organization.vue')).default

let page: VueWrapper
async function open(role: WorkspaceOrg['role'] = 'owner') {
  org.value = {
    id: 'o1',
    name: ORG,
    role,
    canCreateProject: role !== 'member',
    projects: [
      { id: 'p1', name: P1, orgId: 'o1', role: 'admin' },
      { id: 'p2', name: P2, orgId: 'o1', role: 'admin' },
    ],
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
  api.orgMembers.mockResolvedValue({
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
    api.orgMembers.mockResolvedValue({ memberCount: 1, members: [member(MEMBER, 'member')] })
    await open()
    expect(rows()[0]![3]).toBe('None')
  })

  it('says where a member\'s project role is set, and nothing about the sign-in provider', async () => {
    await open()
    expect(page.text()).toContain('A member\'s role per project is set in the project\'s settings')
    expect(page.text()).not.toContain('OpenID')
  })

  it('shows a plain member only how many there are, and asks for no invitations', async () => {
    api.orgMembers.mockResolvedValue({ memberCount: 3 })
    await open('member')
    expect(page.text()).toContain('3 members')
    expect(page.find('table').exists()).toBe(false)
    expect(button('Invite member')).toBeUndefined()
    expect(api.listInvitations).not.toHaveBeenCalled()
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
    expect(page.find('code').exists()).toBe(false)
  })

  it('shows the link to pass on when no mail was sent (US-R014)', async () => {
    const link = 'https://cms.example.com/invite#token'
    api.createInvitation.mockResolvedValue({ ...invitation('pending'), mailed: false, link })
    await open()
    await invite()
    expect(page.get('code').text()).toBe(link)
    expect(page.text()).toContain(`No email was sent. Send this link to ${INVITED.email}:`)
    expect(toast.success).not.toHaveBeenCalled()
  })
})
