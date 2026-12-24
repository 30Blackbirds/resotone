// The overview for someone with no organisation yet (US-R020, US-R022).
import { mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'

stubNuxt()
const canCreateOrg = ref(true)
const me = ref<unknown>({ orgs: [] })
const meError = ref(false)
const enter = vi.fn()
vi.stubGlobal('useArrival', () => ({ enter }))
vi.stubGlobal('useWorkspace', () => ({
  me, canCreateOrg, orgs: ref([]), org: ref(null), projectOpen: ref(false), meError, canCreateProject: ref(false),
}))
const { useShell } = await stubShell()
const Page = (await import('./index.vue')).default
const open = () => mount(Page, { global: { plugins: [plugins] } })

beforeEach(() => {
  resetNuxt()
  canCreateOrg.value = true
  me.value = { orgs: [] }
  meError.value = false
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
