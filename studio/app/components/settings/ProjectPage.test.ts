// Project settings, Project: the name and the id (US-R310), the page it opens
// on and its time zone (US-R041), the approval (US-R166) and the content types.
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { stubNuxt, track } from '~/test/nuxt'
import { answer, button, clearRequests, field, press, refuse, stubManage, type, writes } from '~/test/manage'
import { facts, loadMe, openPage, project, resetSettings, role, signedIn, stubSettings } from '~/test/settings'
import type { HomePage } from '~/composables/useResonans'
import { album, band } from '../../../test/fake'

stubNuxt()
await stubSettings()
const refreshNuxtData = vi.fn()
vi.stubGlobal('refreshNuxtData', refreshNuxtData)
const pages = [0, 1].map((i) => ({ id: `d${i}`, type: 'page', title: album(i).title, slug: `s${i}` }))
const home = (documentId: string | null, source: HomePage['source'], i?: number): HomePage => ({ documentId, source, document: i === undefined ? null : pages[i]! })
const api = {
  getSettings: vi.fn(async () => ({ enabledTypes: [] as string[], allTypes: ['page', 'post'] })),
  putSettings: vi.fn(async () => ({})),
  schema: async () => ({ docTypes: [{ type: 'page' }, { type: 'post' }, { type: 'site', singleton: true }], blocks: [] }),
  documentSettings: async () => ({ defaultType: '', specialSlugs: false }),
  setDocumentSettings: vi.fn(async (d: object) => d),
  homePage: vi.fn(async () => home(null, 'slug', 0)),
  setHomePage: vi.fn(async (id: string | null) => home(id, 'setting', 1)),
  timeZone: vi.fn(async () => 'Europe/Copenhagen'),
  setTimeZone: vi.fn(async (z: string) => z),
  approvalRequired: vi.fn(async () => false),
  setApprovalRequired: vi.fn(async (on: boolean) => on),
  editor: { tree: async () => pages },
}
await stubManage(api)
vi.stubGlobal('useCopy', (await import('~/composables/useCopy')).useCopy)
const Page = (await import('./ProjectPage.vue')).default

const PROJECT = `/api/v1/projects/${project.id}`
const RENAMED = band(1).name
let w: VueWrapper
const open = async () => (w = await openPage(Page))
const click = async (name: string) => {
  document.querySelector<HTMLInputElement>(`[name="${name}"]`)!.click()
  await flushPromises()
}
const choose = (name: string, value: string) => w.get<HTMLSelectElement>(`select[name="${name}"]`).setValue(value)
const calls = () => [api.putSettings, api.setDocumentSettings, api.setHomePage, api.setTimeZone, api.setApprovalRequired].map((f) => f.mock.calls.length)
beforeEach(() => {
  resetSettings()
  vi.clearAllMocks()
  clearRequests()
  answer(`GET ${PROJECT}?counts=1`, { id: 'p1', name: project.name, version: 3 })
})

it('US-R310: gives the project another name, which the menu bar then shows', async () => {
  answer(`PATCH ${PROJECT}`, { id: 'p1', name: RENAMED, version: 4 })
  await open()
  expect(field('Project name').value).toBe(project.name)
  await type('Project name', ` ${RENAMED} `)
  await press('Save')
  expect(writes()).toEqual([[`PATCH ${PROJECT}`, { name: RENAMED }, '"3"']])
  expect(loadMe).toHaveBeenCalledOnce()
  expect(calls()).toEqual([0, 0, 0, 0, 0])
  expect(w.get('.sp__save [role="status"]').text()).toBe('Saved')
  expect(button('Save')!.disabled).toBe(true)
})

it('US-R310: needs a name, and never overwrites another person\'s change', async () => {
  await open()
  await type('Project name', ' ')
  await press('Save')
  expect(w.text()).toContain('Name is required')
  expect(writes()).toEqual([])
  refuse(`PATCH ${PROJECT}`, 412)
  await type('Project name', RENAMED)
  await press('Save')
  expect(w.get('[role="alert"]').text()).toBe('Someone else changed the settings, reload')
  expect(field('Project name').value).toBe(RENAMED)
})

it('US-R310: copies the id, which cannot be changed', async () => {
  const writeText = vi.fn(async () => {})
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
  await open()
  expect(field('Project id').readOnly).toBe(true)
  await press('Copy')
  expect(writeText).toHaveBeenCalledWith('p1')
})

it('US-R310: saves the default type and the rule for slugs', async () => {
  await open()
  expect(w.findAll('select[name="default-type"] option').map((o) => o.attributes('value')).filter(Boolean)).toEqual(['page', 'post'])
  await choose('default-type', 'post')
  await click('special-slugs')
  await press('Save')
  expect(api.setDocumentSettings).toHaveBeenCalledExactlyOnceWith({ defaultType: 'post', specialSlugs: true })
  expect(calls()).toEqual([0, 1, 0, 0, 0])
})

it('turns a content type off, which is then no default type', async () => {
  await open()
  await choose('default-type', 'post')
  await click('type-post')
  expect(w.get<HTMLSelectElement>('select[name="default-type"]').element.value).toBe('')
  await press('Save')
  expect(api.putSettings).toHaveBeenCalledExactlyOnceWith(['page'])
  expect(refreshNuxtData).toHaveBeenCalledWith('schema')
  // All of them is stored as none, so a new type is on by itself.
  await click('type-post')
  await press('Save')
  expect(api.putSettings).toHaveBeenLastCalledWith([])
})

it('US-R041: chooses the page by its id, or the one with the address "home"', async () => {
  await open()
  const select = w.get<HTMLSelectElement>('select[name="home-page"]')
  expect(select.element.value).toBe('')
  expect(select.findAll('option').map((o) => o.text()).filter(Boolean)).toEqual(['The page with the address "home"', pages[0]!.title, pages[1]!.title])
  await select.setValue('d1')
  await press('Save')
  expect(api.setHomePage).toHaveBeenCalledExactlyOnceWith('d1')
  api.setHomePage.mockResolvedValueOnce(home(null, 'slug', 0))
  await select.setValue('')
  await press('Save')
  expect(api.setHomePage).toHaveBeenLastCalledWith(null)
})

it.each([
  ['the page with the slug home', home('gone', 'slug', 0), `so the project opens on "${pages[0]!.title}"`],
  ['the list of content', home('gone', 'none'), 'so the project opens on the list of content'],
])('US-R041: says that the chosen page is in the bin, and that %s opens', async (_, page, say) => {
  api.homePage.mockResolvedValueOnce(page)
  await open()
  expect(w.text()).toContain(say)
  expect(w.get<HTMLSelectElement>('select[name="home-page"]').element.value).toBe('gone')
})

it('US-R041: says under the field what was refused, and keeps the choice', async () => {
  await open()
  await choose('home-page', 'd1')
  api.setHomePage.mockRejectedValueOnce({ statusCode: 422, data: { code: 'not_a_page' } })
  await press('Save')
  expect(w.text()).toContain('That page is gone or in the bin.')
  expect(w.get<HTMLSelectElement>('select[name="home-page"]').element.value).toBe('d1')
})

it('US-R041: saves the time zone, and says first what that does', async () => {
  await open()
  expect(w.text()).not.toContain('No stored time is changed')
  const box = w.get('[role="combobox"]')
  await box.setValue('lisbon')
  await box.trigger('keydown', { key: 'Enter' })
  expect(w.text()).toContain('No stored time is changed, and the site gets the same times as before.')
  expect(w.text()).toContain('what is 19:30 in Copenhagen is shown as 18:30 in Lisbon. Pages that are planned go live at the same moment.')
  await press('Save')
  expect(api.setTimeZone).toHaveBeenCalledExactlyOnceWith('Europe/Lisbon')
  expect(w.text()).not.toContain('No stored time is changed')

  await w.get('[aria-label="Clear the time zone"]').trigger('click')
  expect(w.text()).toContain('Each person sees them in their own time zone.')
  api.setTimeZone.mockRejectedValueOnce({ statusCode: 400, data: { code: 'invalid_time_zone' } })
  await press('Save')
  expect(w.text()).toContain('The server does not know this time zone. Choose another city.')
})

it('US-R166: an Admin decides that pages must be approved, with Save', async () => {
  await open()
  expect(w.text()).toContain('Global settings are not pages, and are published without approval.')
  await click('approval-required')
  expect(api.setApprovalRequired).not.toHaveBeenCalled()
  await press('Save')
  expect(api.setApprovalRequired).toHaveBeenCalledExactlyOnceWith(true)
  expect(track).toHaveBeenCalledWith('project.approval_required_set', { on: 'on' })
  expect(button('Save')!.disabled).toBe(true)
})

it('leaves the name and the approval to an Admin', async () => {
  role.value = 'developer'
  await open()
  expect(field('Project name').disabled).toBe(true)
  expect(document.querySelector<HTMLInputElement>('[name="approval-required"]')!.disabled).toBe(true)
  expect(w.text()).toContain('Only an Admin can change this.')
  expect(w.get<HTMLSelectElement>('select[name="home-page"]').element.disabled).toBe(false)
})

it('is read, not changed, by the others', async () => {
  role.value = 'viewer'
  await open()
  expect(w.find('input, select, button').exists()).toBe(false)
  expect(facts(w)).toEqual({
    'Project name': project.name,
    'Project id': 'p1',
    'Default content type': 'None: it is chosen each time',
    'Allow special characters in slugs': 'No',
    'Home page': 'The page with the address "home"',
    'Time zone': 'Europe/Copenhagen',
    'Pages must be approved before they are published': 'No',
    'Content types in use': 'Page, Post',
  })
  expect(w.text()).toContain('Only an Admin or a Developer can change these settings')
})

it('has no name to change in development mode', async () => {
  signedIn.value = false
  await open()
  expect(field('Project name').disabled).toBe(true)
  expect(button('Save')).toBeDefined()
})

it('says when it could not be read, and has nothing to change then', async () => {
  api.timeZone.mockRejectedValueOnce(new TypeError('Failed to fetch'))
  await open()
  expect(w.find('[role="alert"]').exists()).toBe(true)
  expect(button('Save')).toBeUndefined()
})
