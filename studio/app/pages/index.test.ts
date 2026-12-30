// The overview for someone with no organisation yet (US-R020, US-R022).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { answer, clearRequests, manageComponents, stubManage } from '~/test/manage'
import { plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'
import type { WorkspaceOrg } from '~/utils/workspace'
import { band, organisation, person, venue } from '../../test/fake'

stubNuxt()
const canCreateOrg = ref(true)
const me = ref<unknown>({ orgs: [] })
const meError = ref(false)
const orgs = ref<WorkspaceOrg[]>([])
const enter = vi.fn()
const openProject = vi.fn()
const loadMe = vi.fn(async () => {})
const canCreateProject = ref(false)
vi.stubGlobal('useArrival', () => ({ enter }))
vi.stubGlobal('useWorkspace', () => ({
  me, loadMe, canCreateOrg, orgs, org: computed(() => orgs.value[0] ?? null), openProject, projectOpen: ref(false), meError, canCreateProject,
}))
const { useShell } = await stubShell()
await stubManage()
const components = { ...(await manageComponents()), ShellSecondStepNotice: { template: '<p>the step</p>' } }
const Page = (await import('./index.vue')).default
let shown: VueWrapper | undefined
const open = () => (shown = mount(Page, { global: { plugins: [plugins], components } }))

beforeEach(() => {
  shown?.unmount()
  resetNuxt()
  canCreateOrg.value = true
  me.value = { orgs: [] }
  meError.value = false
  orgs.value = []
  canCreateProject.value = false
  openProject.mockClear()
  clearRequests()
  enter.mockClear()
})

it('explains organisations and offers to create one', async () => {
  const w = open()
  expect(w.text()).toContain('You are not in an organisation yet.')
  expect(w.text()).toContain('An organisation holds projects and the people who work on them')
  await w.get('button').trigger('click')
  expect(useShell().dialog.value).toBe('new-organisation')
})

it('sends them to the administrator when only the operator creates organisations', () => {
  canCreateOrg.value = false
  const w = open()
  expect(w.text()).toContain('Ask the administrator of this installation')
  expect(w.find('button').exists()).toBe(false)
})

it('says nothing about organisations before it knows of any', () => {
  me.value = null
  expect(open().text()).not.toContain('You are not in an organisation yet')
})

it('enters again on "Try again", so what a first sign-in accepted is not lost', async () => {
  meError.value = true
  await open().get('button').trigger('click')
  expect(enter).toHaveBeenCalled()
})

const org = (more: Partial<WorkspaceOrg>): WorkspaceOrg => ({ id: 'o1', name: organisation(0).name, role: 'member', canCreateProject: false, projects: [], ...more })

it('tells a person whose membership is disabled so, in that organisation (US-R032)', () => {
  orgs.value = [org({ disabled: true })]
  expect(open().text()).toContain(`Your account is disabled in ${organisation(0).name}.`)
})

it('names whom to ask when a member has no project here (US-R028)', async () => {
  answer('GET /api/v1/organisations/o1/contacts', { contacts: [{ personId: 'x', displayName: person(0).name, role: 'owner' }] })
  orgs.value = [org({})]
  const w = open()
  await flushPromises()
  expect(w.text()).toContain('You have no access to a project here yet.')
  expect(w.text()).toContain(`Owners and admins: ${person(0).name}`)
})

it('says which access comes through the organisation (US-R050)', () => {
  const p = (i: number, via: 'direct' | 'organisation') => ({ id: `p${i}`, name: band(i).name, orgId: 'o1', role: 'admin' as const, via })
  orgs.value = [org({ projects: [p(0, 'direct'), p(1, 'organisation')] })]
  expect(open().findAll('.ov__role').map((r) => r.text())).toEqual(['Admin', 'Admin · through the organisation'])
})

describe('the projects (US-R040)', () => {
  const names = [band(0).name, band(1).name, band(2).name]
  const projects = names.map((name, i) => ({ id: `p${i}`, name, orgId: 'o1', role: 'viewer' as const }))
  const summary = (updatedAt: string, more = {}) => ({ domain: '', locales: [], documents: 0, updatedAt, ...more })
  const cards = (w: VueWrapper) => w.findAll('.ov__card').map((c) => names.find((n) => c.text().includes(n)))
  const byName = [...names].sort((a, b) => a.localeCompare(b))

  async function show() {
    orgs.value = [org({ projects })]
    const w = open()
    await flushPromises()
    return w
  }

  it('shows the organisation, how many there are, and what each one is (AC-1, AC-2)', async () => {
    answer('GET /api/v1/organisations/o1/projects?summary=1', {
      projects: [
        { id: 'p0', summary: summary(new Date(Date.now() - 2 * 3600_000).toISOString(), { domain: 'www.example.com', locales: ['da', 'en'], documents: 12 }) },
        { id: 'p1', summary: summary('2026-01-02T10:00:00Z', { documents: 1 }) },
      ],
    })
    const w = await show()
    expect(w.get('.ov__sub').text()).toMatch(new RegExp(`^${organisation(0).name} ·\\s+3 projects$`))
    const card = (name: string) => w.findAll('.ov__card').find((c) => c.text().includes(name))!
    expect(card(names[0]!).findAll('.ov__line').map((l) => l.text())).toEqual(['www.example.com', '12 documents · da, en', 'Updated 2 hr ago'])
    expect(card(names[1]!).findAll('.ov__line').map((l) => l.text())).toEqual(['1 document', 'Updated 2 Jan 2026'])
    expect(card(names[2]!).findAll('.ov__line')).toHaveLength(0)
    await card(names[1]!).trigger('click')
    expect(openProject).toHaveBeenCalledWith(projects[1])
  })

  it('sorts by the last change, or by name (AC-3)', async () => {
    answer('GET /api/v1/organisations/o1/projects?summary=1', {
      projects: [
        { id: 'p0', summary: summary('2026-01-01T00:00:00Z') },
        { id: 'p1', summary: summary('2026-03-01T00:00:00Z') },
        { id: 'p2', summary: summary('2026-02-01T00:00:00Z') },
      ],
    })
    const w = await show()
    expect(cards(w)).toEqual([names[1], names[2], names[0]])
    await w.get('select').setValue('name')
    expect(cards(w)).toEqual(byName)
  })

  it('shows them by name when nothing more is known', async () => {
    const w = await show()
    expect(cards(w)).toEqual(byName)
  })

  it('narrows them with Search, and says when none is left (AC-3, AC-4)', async () => {
    const w = await show()
    const search = w.get('input[type="search"]')
    await search.setValue(names[0]!.toUpperCase())
    expect(cards(w)).toEqual([names[0]])
    await search.setValue(venue(0).name)
    expect(cards(w)).toEqual([])
    expect(w.text()).toContain('No projects match the search.')
  })

  it('shows only the dashed "New project" card when there are none (AC-4)', () => {
    canCreateProject.value = true
    orgs.value = [org({ role: 'owner', canCreateProject: true })]
    const w = open()
    expect(w.findAll('.ov__card')).toHaveLength(0)
    expect(w.get('.ov__grid').findAll('button').map((b) => b.text())).toEqual(['New project'])
    expect(w.text()).not.toContain('No projects match the search.')
  })
})

it('asks an owner for the second sign-in step here, and for nothing the API would refuse (US-R015)', async () => {
  canCreateProject.value = true
  orgs.value = [org({ role: 'owner', needsSecondStep: true, projects: [{ id: 'p1', name: band(0).name, orgId: 'o1', role: 'admin' }] })]
  const w = open()
  await flushPromises()
  expect(w.text()).toContain('the step')
  expect(w.text()).not.toContain(band(0).name)
  expect(w.find('button').exists()).toBe(false)
})

it('says how far a project is that is being copied, until it is ready (US-R319)', async () => {
  vi.useFakeTimers()
  const at = (percent?: number) => {
    orgs.value = [org({ projects: [{ id: 'p1', name: band(0).name, orgId: 'o1', role: 'admin', ...(percent !== undefined && { copying: { from: 'p0', percent } }) }] })]
  }
  at(12)
  const w = open()
  expect(w.get('.ov__line').text()).toBe('Copying, 12 %')
  loadMe.mockImplementationOnce(async () => at(80)).mockImplementationOnce(async () => at())
  await vi.advanceTimersByTimeAsync(2000)
  expect(w.get('.ov__line').text()).toBe('Copying, 80 %')
  await vi.advanceTimersByTimeAsync(6000)
  expect(w.find('.ov__line').exists()).toBe(false)
  expect(loadMe).toHaveBeenCalledTimes(2)
  vi.useRealTimers()
})
