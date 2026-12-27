// What can be done to an organisation, by role: rename it (US-R025), leave it
// (US-R031), delete it (US-R026), and whom to ask (US-R028).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { answer, button, clearRequests, dialogText, field, manageComponents, press, refuse, stubManage, submit, type, writes } from '~/test/manage'
import type { OrgRole } from '~/utils/workspace'
import { organisation, person } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const NAME = organisation(0).name
const detail = { id: 'o1', name: NAME, slug: 'org-one', role: 'owner', version: 4 }
const endAccess = vi.fn(async (act: () => Promise<unknown>) => {
  await act()
  return true
})
const loadMe = vi.fn()
vi.stubGlobal('useWorkspace', () => ({ me: ref({ person: { id: 'me' } }), endAccess, loadMe }))
const info = ref<{ binRetentionDays: number } | null>({ binRetentionDays: 30 })
vi.stubGlobal('useInstallation', () => ({ info }))
await stubManage()
const components = await manageComponents()

let w: VueWrapper
async function open(role: OrgRole) {
  w = mount(components.OrganisationManage, {
    props: { org: { id: 'o1', name: NAME, role, canCreateProject: role !== 'member', projects: [] } },
    global: { plugins: [plugins], components },
    attachTo: document.body,
  })
  await flushPromises()
}
beforeEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  vi.clearAllMocks()
  clearRequests()
  answer('GET /api/v1/organisations/o1', detail)
})

it.each([
  ['member', ['Leave organisation']],
  ['admin', ['Change', 'Leave organisation']],
  ['owner', ['Change', 'Leave organisation', 'Delete organisation']],
] as const)('offers a %s what they may do', async (role, names) => {
  await open(role)
  expect(w.findAll('button').map((b) => b.text())).toEqual(names)
})

describe('Delete organisation', () => {
  const DELETE = 'DELETE /api/v1/organisations/o1?confirm=org-one'

  it('says what is lost and for how long it can be restored, and works once the address is typed', async () => {
    answer(DELETE, null)
    await open('owner')
    await press('Delete organisation')
    expect(dialogText()).toContain(`Delete ${NAME}?`)
    expect(dialogText()).toContain('It disappears for everyone in it')
    expect(dialogText()).toContain('for 30 days')
    expect(button('Delete organisation')!.disabled).toBe(true)
    await type('Type org-one to confirm', 'org-on')
    await submit()
    expect(writes()).toEqual([])
    await type('Type org-one to confirm', 'org-one')
    await submit()
    expect(writes()).toEqual([[DELETE, undefined, '"4"']])
    expect(endAccess).toHaveBeenCalledOnce()
    expect(dialogText()).toBe('')
  })

  it.each([
    [409, undefined, 'It still has projects'],
    [412, undefined, 'Changed by someone else'],
    [404, undefined, 'no longer there'],
  ])('stays open and says why on %s', async (status, code, say) => {
    refuse(DELETE, status, code)
    await open('owner')
    await press('Delete organisation')
    await type('Type org-one to confirm', 'org-one')
    await submit()
    expect(dialogText()).toContain(say)
  })

  it('asks to reload when someone else changed it, and then deletes what is there now', async () => {
    refuse(DELETE, 412)
    await open('owner')
    await press('Delete organisation')
    await type('Type org-one to confirm', 'org-one')
    await submit()
    expect(button('Delete organisation')!.disabled).toBe(true)
    answer('GET /api/v1/organisations/o1', { ...detail, slug: 'org-two', version: 5 })
    answer('DELETE /api/v1/organisations/o1?confirm=org-two', null)
    await press('Reload')
    expect(dialogText()).not.toContain('Changed by someone else.')
    expect(button('Delete organisation')!.disabled).toBe(true)
    await type('Type org-two to confirm', 'org-two')
    await submit()
    expect(writes()[1]).toEqual(['DELETE /api/v1/organisations/o1?confirm=org-two', undefined, '"5"'])
    expect(dialogText()).toBe('')
  })

  it('stays open when the person stayed with unsaved changes', async () => {
    endAccess.mockResolvedValueOnce(false)
    await open('owner')
    await press('Delete organisation')
    await type('Type org-one to confirm', 'org-one')
    await submit()
    expect(writes()).toEqual([])
    expect(dialogText()).toContain(`Delete ${NAME}?`)
  })
})

describe('Leave organisation', () => {
  const LEAVE = 'DELETE /api/v1/organisations/o1/members/me'

  it('asks first, saying what is lost and what stays', async () => {
    answer(LEAVE, {})
    await open('member')
    await press('Leave organisation')
    expect(writes()).toEqual([])
    for (const say of ['You lose access', 'open invitations to you are withdrawn', 'API keys and webhooks you set up keep working']) expect(dialogText()).toContain(say)
    await press('Leave')
    expect(writes()).toEqual([[LEAVE, undefined, undefined]])
    expect(endAccess).toHaveBeenCalledOnce()
  })

  it('tells the last owner what to do (US-R033)', async () => {
    refuse(LEAVE, 409, 'last_owner')
    await open('owner')
    await press('Leave organisation')
    await press('Leave')
    expect(toast.error).toHaveBeenCalledWith('An organisation always has an owner. Promote another owner first, or delete the organisation.')
  })
})

describe('Name and address', () => {
  const PATCH = 'PATCH /api/v1/organisations/o1'

  it('sends only what changed, for the version that was shown', async () => {
    answer(PATCH, detail)
    await open('owner')
    await press('Change')
    await type('Address in Studio', 'org-two')
    await submit()
    expect(writes()).toEqual([[PATCH, { slug: 'org-two' }, '"4"']])
    expect(loadMe).toHaveBeenCalled()
    expect(dialogText()).toBe('')
  })

  it('lets an admin change the name only', async () => {
    answer(PATCH, detail)
    await open('admin')
    await press('Change')
    expect(field('Address in Studio').readOnly).toBe(true)
    expect(dialogText()).toContain('Only an owner may change the address.')
    await type('Name', organisation(1).name)
    await submit()
    expect(writes()).toEqual([[PATCH, { name: organisation(1).name }, '"4"']])
  })

  it('says under the field that the address is taken', async () => {
    refuse(PATCH, 409, 'address_taken')
    await open('owner')
    await press('Change')
    await type('Address in Studio', 'org-two')
    await submit()
    expect(field('Address in Studio').getAttribute('aria-invalid')).toBe('true')
    expect(dialogText()).toContain('This address is taken. Choose another.')
  })

  it('asks to reload when someone else changed it, and then shows theirs', async () => {
    refuse(PATCH, 412)
    await open('owner')
    await press('Change')
    await type('Name', 'x')
    await submit()
    expect(dialogText()).toContain('Changed by someone else.')
    expect(button('Save')!.disabled).toBe(true)
    answer('GET /api/v1/organisations/o1', { ...detail, name: organisation(1).name, version: 5 })
    await press('Reload')
    expect(field('Name').value).toBe(organisation(1).name)
    expect(button('Save')!.disabled).toBe(false)
  })
})

describe('whom to ask (US-R028)', () => {
  const contacts = (work = false) => mount(components.OrganisationContacts, { props: { orgId: 'o1', work } })
  const NO_OWNER = 'This organisation has no owner. Ask the administrator of this installation to name one.'

  it('names the owners and admins, without an email', async () => {
    const list = [person(0), person(1)].map((p, i) => ({ personId: `${i}`, displayName: p.name, role: i ? 'admin' : 'owner' }))
    answer('GET /api/v1/organisations/o1/contacts', { contacts: list })
    const c = contacts()
    await flushPromises()
    expect(c.text()).toBe(`Owners and admins: ${person(0).name}, ${person(1).name}`)
  })

  // Somebody who is not in the organisation is refused the names, and must not
  // learn from this either that it exists or that nobody owns it.
  it.each([403, 404])('says nothing when they cannot be read (%i)', async (status) => {
    refuse('GET /api/v1/organisations/o1/contacts', status)
    const c = contacts(true)
    await flushPromises()
    expect(c.text()).toBe('')
  })

  it('names the administrator of the installation when there is no owner (US-R064 AC-5)', async () => {
    answer('GET /api/v1/organisations/o1/contacts', { contacts: [] })
    const c = contacts(true)
    expect(c.text()).toBe('')
    await flushPromises()
    expect(c.text()).toBe(NO_OWNER)
  })

  it('names the admins too when there are some', async () => {
    answer('GET /api/v1/organisations/o1/contacts', { contacts: [{ personId: '1', displayName: person(1).name, role: 'admin' }] })
    const c = contacts(true)
    await flushPromises()
    expect(c.text()).toBe(`Owners and admins: ${person(1).name}. ${NO_OWNER}`)
  })

  it('says it only where work in the organisation is needed, and only without an owner', async () => {
    answer('GET /api/v1/organisations/o1/contacts', { contacts: [] })
    const other = contacts()
    await flushPromises()
    expect(other.text()).toBe('')
    answer('GET /api/v1/organisations/o1/contacts', { contacts: [{ personId: '0', displayName: person(0).name, role: 'owner' }] })
    const owned = contacts(true)
    await flushPromises()
    expect(owned.text()).toBe(`Owners and admins: ${person(0).name}`)
  })
})
