// The overview for someone with no organisation yet (US-R020, US-R022).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { answer, clearRequests, manageComponents, stubManage } from '~/test/manage'
import { plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'
import type { WorkspaceOrg } from '~/utils/workspace'
import { band, organisation, person } from '../../test/fake'

stubNuxt()
const canCreateOrg = ref(true)
const me = ref<unknown>({ orgs: [] })
const meError = ref(false)
const orgs = ref<WorkspaceOrg[]>([])
const enter = vi.fn()
vi.stubGlobal('useArrival', () => ({ enter }))
vi.stubGlobal('useWorkspace', () => ({
  me, canCreateOrg, orgs, org: computed(() => orgs.value[0] ?? null), openProject: vi.fn(), projectOpen: ref(false), meError, canCreateProject: ref(false),
}))
const { useShell } = await stubShell()
await stubManage()
const components = await manageComponents()
const Page = (await import('./index.vue')).default
const open = () => mount(Page, { global: { plugins: [plugins], components } })

beforeEach(() => {
  resetNuxt()
  canCreateOrg.value = true
  me.value = { orgs: [] }
  meError.value = false
  orgs.value = []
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
