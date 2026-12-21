// The status lamp (redesign §4.10): one class per state, and a name for a
// screen reader, since colour alone carries no meaning.
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StatusLamp from './StatusLamp.vue'

describe('the status lamp', () => {
  it.each(['published', 'draft', 'changed', 'scheduled', 'failed'] as const)('shows %s', (state) => {
    const w = mount(StatusLamp, { props: { state, label: `Is ${state}` } })
    expect(w.classes()).toContain(`rz-lamp--${state}`)
    expect(w.attributes()).toMatchObject({ role: 'img', 'aria-label': `Is ${state}` })
  })

  it('falls back to the state as its name', () => {
    expect(mount(StatusLamp, { props: { state: 'failed' } }).attributes('aria-label')).toBe('failed')
  })
})
