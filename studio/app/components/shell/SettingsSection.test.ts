// Project settings in its window (US-R321): the menu of pages, each with its
// own address, and who is told whom to ask instead (US-R028 AC-2).
import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { answer, clearRequests, manageComponents, stubManage } from '~/test/manage'
import { route, router, stubNuxt, track } from '~/test/nuxt'
import { openPage, resetSettings, role, stubSettings } from '~/test/settings'
import { person } from '../../../test/fake'

stubNuxt()
await stubSettings()
await stubManage()
vi.mock('~/components/settings/ProjectPage.vue', () => ({ __esModule: true, default: { render: () => h('h2', 'Project') } }))
vi.mock('~/components/settings/MediaPage.vue', () => ({ __esModule: true, default: { render: () => h('h2', 'Media') } }))
vi.mock('~/components/settings/WebhooksPage.vue', () => ({ __esModule: true, default: { render: () => h('h2', 'All of it') } }))
vi.mock('~/components/settings/WebhookRunsPage.vue', () => ({ __esModule: true, default: { render: () => h('h2', 'Builds') } }))
const Section = (await import('./SettingsSection.vue')).default
const components = await manageComponents()
async function open() {
  const w = await openPage(Section, components)
  if (w.find('nav').exists()) await vi.waitFor(() => w.get('h2'))
  return w
}
beforeEach(() => {
  resetSettings()
  clearRequests()
  localStorage.clear()
  route.query = { overlay: 'settings' }
})

it('opens on the first page, names it in the address, and marks it in the menu', async () => {
  const w = await open()
  expect(route.query).toEqual({ overlay: 'settings', tab: 'project' })
  expect(w.get('nav').attributes('aria-label')).toBe('Project settings')
  expect(w.findAll('nav h3').map((x) => x.text())).toEqual(['General', 'Configuration', 'Team', 'Misc'])
  expect(w.findAll('nav [aria-current]').map((x) => x.text())).toEqual(['Project'])
  expect(track).toHaveBeenCalledWith('project.settings_opened', { page: 'project' })
})

it('goes to another page by its link, and opens there the next time', async () => {
  const w = await open()
  const media = w.findAll('nav a').find((a) => a.text() === 'Media')!
  expect(media.attributes('href')).toBe('?overlay=settings&tab=media')
  await media.trigger('click')
  expect(route.query.tab).toBe('media')
  await vi.waitFor(() => expect(w.get('h2').text()).toBe('Media'))
  resetSettings()
  route.query = { overlay: 'settings' }
  expect((await open()).get('h2').text()).toBe('Media')
})

it('leaves a click for a new tab to the browser', async () => {
  const w = await open()
  router.push.mockClear()
  await w.findAll('nav a').find((a) => a.text() === 'Media')!.trigger('click', { metaKey: true })
  expect(router.push).not.toHaveBeenCalled()
})

it.each([['developer', 'All of it'], ['publisher', 'Builds']])('has the Webhooks page a %s may see', async (who, title) => {
  role.value = who
  route.query = { overlay: 'settings', tab: 'webhooks' }
  expect((await open()).get('h2').text()).toBe(title)
})

it('tells who can help where the role sees none of it', async () => {
  role.value = null
  answer('GET /api/v1/organisations/o1/contacts', { contacts: [{ personId: '0', displayName: person(0).name, role: 'owner' }] })
  const w = await open()
  expect(w.find('nav').exists()).toBe(false)
  expect(w.text()).toContain('You cannot see the settings of this project.')
  expect(w.text()).toContain(person(0).name)
})
