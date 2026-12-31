// The danger zone of a project (US-R320): moving (US-R047) and deleting
// (US-R045) it, for the owners of its organisation.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'
import { answer, button, clearRequests, dialogText, field, manageComponents, press, refuse, request, stubManage, submit, type, writes } from '~/test/manage'
import type { WorkspaceOrg } from '~/utils/workspace'
import { band, organisation, person } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const [HERE, THERE] = [organisation(0).name, organisation(1).name]
const project = { id: 'p1', name: band(0).name, orgId: 'o1', role: 'admin' as const }
const orgs = ref<WorkspaceOrg[]>([])
const org = (id: string, name: string, role: WorkspaceOrg['role'], more: Partial<WorkspaceOrg> = {}): WorkspaceOrg => ({ id, name, role, canCreateProject: true, projects: [], ...more })
const endAccess = vi.fn(async (act: () => Promise<unknown>) => {
  await act()
  return true
})
const moved = vi.fn()
const canCreateProject = ref(false)
vi.stubGlobal('useWorkspace', () => ({ orgs, org: computed(() => orgs.value[0]), project: ref(project), role: ref('admin'), canCreateProject, endAccess, moved }))
vi.stubGlobal('useInstallation', () => ({ info: ref({ binRetentionDays: 0 }) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
await stubShell()
// The rows Export and Duplicate have their own tests (settings/).
vi.mock('~/components/settings/ExportRow.vue', () => ({ default: { render: () => null } }))
vi.mock('~/components/settings/DuplicateRow.vue', () => ({ default: { render: () => 'duplicate' } }))
await stubManage()
const components = await manageComponents()
const Danger = (await import('~/components/settings/DangerPage.vue')).default

let w: VueWrapper
async function open() {
  w = mount(Danger, { global: { plugins: [plugins], components }, attachTo: document.body })
  await flushPromises()
}
beforeEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  vi.clearAllMocks()
  clearRequests()
  canCreateProject.value = false
  orgs.value = [org('o1', HERE, 'owner'), org('o2', THERE, 'owner')]
  version(7)
})
/** The project as it is now. */
const version = (n: number) =>
  answer('GET /api/v1/projects/p1?counts=1', {
    id: 'p1', orgId: 'o1', name: project.name, slug: 'band', version: n, counts: { documents: 1, assets: 3, apiKeys: 1, webhooks: 0, members: 2 },
  })

describe('who is offered what', () => {
  it('offers to duplicate it to who may also create projects (US-R319)', async () => {
    await open()
    expect(w.text()).not.toContain('duplicate')
    canCreateProject.value = true
    await flushPromises()
    expect(w.text()).toContain('duplicate')
  })

  it('gives an admin of the project who does not own the organisation the names of those who do', async () => {
    orgs.value = [org('o1', HERE, 'admin'), org('o2', THERE, 'owner')]
    answer('GET /api/v1/organisations/o1/contacts', { contacts: [{ personId: '0', displayName: person(0).name, role: 'owner' }] })
    await open()
    expect(w.findAll('button')).toHaveLength(0)
    expect(w.text()).toContain('Only an owner of the organisation can move or delete the project.')
    expect(w.text()).toContain(person(0).name)
  })

  it('offers no move without another organisation to move to', async () => {
    orgs.value = [org('o1', HERE, 'owner'), org('o2', THERE, 'admin'), org('o3', organisation(2).name, 'owner', { disabled: true })]
    await open()
    expect(w.findAll('button').map((b) => b.text())).toEqual(['Delete project'])
  })
})

describe('Delete project', () => {
  const DELETE = 'DELETE /api/v1/projects/p1?confirm=band'

  it('US-R320 AC-1: is a red button beside what it does', async () => {
    await open()
    expect(button('Delete project')!.className).toContain('gt-btn--negative')
    expect(w.text()).toContain('Hides the project and everything in it, and stops its API')
  })

  it('shows how much is hidden, and deletes once the address is typed', async () => {
    answer(DELETE, null)
    await open()
    await press('Delete project')
    expect([...document.body.querySelectorAll('[role="dialog"] li')].map((l) => l.textContent)).toEqual(['1 document', '3 files', '1 API key', '0 webhooks', '2 members'])
    expect(dialogText()).toContain('until the administrator of this installation removes it for good')
    await vi.waitFor(() => expect(document.activeElement).toBe(field('Type band to confirm')))
    expect(button('Delete project')!.disabled).toBe(true)
    await type('Type band to confirm', 'band')
    await press('Delete project')
    expect(writes()).toEqual([[DELETE, undefined, '"7"']])
    expect(endAccess).toHaveBeenCalledOnce()
  })

  it('US-R320 AC-5: Cancel closes it and deletes nothing', async () => {
    await open()
    await press('Delete project')
    await type('Type band to confirm', 'band')
    await press('Cancel')
    expect(writes()).toEqual([])
    expect(endAccess).not.toHaveBeenCalled()
  })

  it('has the focus in the field from the start, before the address is known', async () => {
    answer('GET /api/v1/projects/p1?counts=1', () => new Promise(() => {}))
    await open()
    await press('Delete project')
    await vi.waitFor(() => expect(document.activeElement).toBe(field('Type … to confirm')))
    await type('Type … to confirm', '…')
    expect(button('Delete project')!.disabled).toBe(true)
    await submit()
    expect(writes()).toEqual([])
  })

  it('says why a project that is being exported stays', async () => {
    refuse(DELETE, 409, 'project_exporting')
    await open()
    await press('Delete project')
    await type('Type band to confirm', 'band')
    await submit()
    expect(dialogText()).toContain('The project is being exported. Delete it when the export is done.')
  })

  it('deletes nothing for a version that is no longer the newest, until it is reloaded', async () => {
    refuse(DELETE, 412)
    await open()
    await press('Delete project')
    await type('Type band to confirm', 'band')
    await submit()
    expect(dialogText()).toContain('Changed by someone else.')
    expect(button('Delete project')!.disabled).toBe(true)
    version(8)
    answer(DELETE, null)
    await press('Reload')
    await submit()
    expect(writes()[1]).toEqual([DELETE, undefined, '"8"'])
    expect(dialogText()).toBe('')
  })
})

describe('Move project', () => {
  const PREVIEW = 'POST /api/v1/projects/p1/move?dryRun=true'
  const MOVE = 'POST /api/v1/projects/p1/move'
  const plan = {
    slug: 'band', gains: ['a'], loses: ['b'], missing: [] as string[],
    people: [0, 1, 2].map((i) => ({ personId: 'abc'[i]!, displayName: person(i).name })),
  }
  const addMembers = () => document.body.querySelector<HTMLInputElement>('input[type="checkbox"]')!
  async function choose(more: object = {}) {
    answer(PREVIEW, { ...plan, ...more })
    await open()
    await press('Move project')
    expect(button('Move project')!.disabled).toBe(true)
    await type('Move to', 'o2')
  }

  it('says who gains and who loses access before anything moves', async () => {
    answer(MOVE, plan)
    await choose()
    expect(writes()).toEqual([[PREVIEW, { orgId: 'o2' }, undefined]])
    expect(dialogText()).toContain(`Owners and admins of ${THERE} get access to the settings, webhooks and API keys of the project. Those of ${HERE} lose it.`)
    expect([...document.body.querySelectorAll('dd')].map((d) => d.textContent)).toEqual([person(0).name, person(1).name])
    await submit()
    expect(writes()[1]).toEqual([MOVE, { orgId: 'o2' }, '"7"'])
    expect(moved).toHaveBeenCalledWith('o2')
  })

  it('waits for the choice about members who are not in the other organisation', async () => {
    answer(MOVE, plan)
    await choose({ missing: ['c'] })
    expect(dialogText()).toContain(person(2).name)
    await submit()
    expect(writes()).toHaveLength(1)
    addMembers().click()
    await flushPromises()
    await submit()
    expect(writes()[1]![1]).toEqual({ orgId: 'o2', addMissingMembers: true })
  })

  it('asks for another address when this one is taken there', async () => {
    refuse(MOVE, 409, 'address_taken')
    await choose({ slugTaken: true })
    await submit()
    expect(writes()).toHaveLength(1)
    await type('New address', 'band-2')
    await submit()
    expect(writes()[1]![1]).toEqual({ orgId: 'o2', slug: 'band-2' })
    expect(dialogText()).toContain('This address is taken. Choose another.')
    expect(moved).not.toHaveBeenCalled()
  })

  it('marks who is disabled', async () => {
    const people = plan.people.map((p) => ({ ...p, ...(p.personId === 'c' && { disabled: true }) }))
    await choose({ missing: ['c'], people })
    expect(dialogText()).toContain(`${person(2).name} (disabled)`)
    expect(dialogText()).not.toContain(`${person(0).name} (disabled)`)
  })

  it('asks for an address when it was taken after the preview, and keeps the choice made', async () => {
    refuse(MOVE, 409, 'address_taken')
    await choose({ missing: ['c'] })
    addMembers().click()
    await flushPromises()
    answer(PREVIEW, { ...plan, missing: ['c'], slugTaken: true })
    await submit()
    expect(field('New address').getAttribute('aria-invalid')).toBe('true')
    expect(addMembers().checked).toBe(true)
    answer(MOVE, plan)
    await type('New address', 'band-2')
    await submit()
    expect(writes().at(-1)).toEqual([MOVE, { orgId: 'o2', addMissingMembers: true, slug: 'band-2' }, '"7"'])
    expect(moved).toHaveBeenCalledWith('o2')
  })

  it('names the members who came after the preview, and keeps the address typed', async () => {
    refuse(MOVE, 409, 'members_missing')
    await choose({ slugTaken: true })
    await type('New address', 'band-2')
    answer(PREVIEW, { ...plan, missing: ['c'], slugTaken: true })
    await submit()
    expect(dialogText()).toContain('The members of the project have changed.')
    expect(dialogText()).toContain(person(2).name)
    expect(field('New address').value).toBe('band-2')
    expect(button('Move project')!.disabled).toBe(true)
  })

  it('asks to reload when someone else changed the project, and looks again at what the move does', async () => {
    refuse(MOVE, 412)
    await choose({ missing: ['c'] })
    addMembers().click()
    await flushPromises()
    await submit()
    expect(button('Move project')!.disabled).toBe(true)
    version(8)
    answer(MOVE, plan)
    answer(PREVIEW, { ...plan, missing: ['b'] })
    await press('Reload')
    expect(dialogText()).not.toContain('Changed by someone else.')
    expect(dialogText()).toContain(`role in the project: ${person(1).name}.`)
    await submit()
    expect(writes().at(-1)).toEqual([MOVE, { orgId: 'o2', addMissingMembers: true }, '"8"'])
  })

  it('says why a preview is refused, and moves nothing', async () => {
    refuse(PREVIEW, 409, 'organisation_deleted')
    await open()
    await press('Move project')
    await type('Move to', 'o2')
    expect(dialogText()).toContain('The organisation has just been deleted.')
    await submit()
    expect(request.mock.calls.filter(([p]) => p.endsWith('/move'))).toEqual([])
  })
})
