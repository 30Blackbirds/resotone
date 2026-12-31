// The menus over the rows of Activity (US-R342).
import { mount } from '@vue/test-utils'
import { beforeEach, expect, it } from 'vitest'
import { plugins, resetNuxt, stubNuxt, track } from '~/test/nuxt'
import { person } from '../../../test/fake'

stubNuxt()
const ActivityFilters = (await import('./ActivityFilters.vue')).default
const kinds = [{ value: 'pages', label: 'Pages' }, { value: 'media', label: 'Media' }]
const show = (members = [{ id: 'u1', name: person(0).name }]) =>
  mount(ActivityFilters, { props: { kinds, members, modelValue: { member: '', kind: '' } }, global: { plugins: [plugins] } })
beforeEach(resetNuxt)

it('hands back the member and the kind that are chosen, and keeps the other (US-R342 AC-2, AC-3)', async () => {
  const w = show()
  const select = (name: string) => w.get<HTMLSelectElement>(`select[aria-label="${name}"]`)
  expect(select('Member').findAll('option').map((o) => o.text())).toEqual(['All members', person(0).name])
  expect(select('Kind').findAll('option').map((o) => o.text())).toEqual(['All kinds', 'Pages', 'Media'])
  await select('Member').setValue('u1')
  await w.setProps({ modelValue: { member: 'u1', kind: '' } })
  await select('Kind').setValue('media')
  expect(w.emitted('update:modelValue')).toEqual([[{ member: 'u1', kind: '' }], [{ member: 'u1', kind: 'media' }]])
  expect(track).toHaveBeenCalledWith('activity.filtered', { by: 'kind' })
})

it('has no menu of members without any', () => {
  expect(show([]).findAll('select').map((s) => s.attributes('aria-label'))).toEqual(['Kind'])
})
