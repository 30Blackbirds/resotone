// Someone else saved a newer version (US-R141 AC-2, AC-3).
import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, expect, it } from 'vitest'
import { plugins, stubNuxt } from '~/test/nuxt'
import { person } from '../../../test/fake'

stubNuxt()
const ConflictDialog = (await import('./ConflictDialog.vue')).default
let w: VueWrapper
afterEach(() => w.unmount())

it.each([['Reload', 'theirs'], ['Keep mine', 'mine']])('names who saved, and "%s" is the person\'s own choice', (button, keep) => {
  w = mount(ConflictDialog, { props: { conflict: { editor: 'u2', updatedAt: '' }, members: [{ id: 'u2', name: person(1).name }] }, global: { plugins: [plugins] }, attachTo: document.body })
  expect(document.body.textContent).toContain(`${person(1).name} saved a newer version.`)
  expect(w.emitted('resolve')).toBeUndefined()
  ;[...document.body.querySelectorAll('button')].find((b) => b.textContent?.trim() === button)!.click()
  expect(w.emitted('resolve')).toEqual([[keep]])
})
