// The status lamp (redesign §4.10): one class per state, and a name for a
// screen reader, since colour alone carries no meaning.
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StatusLamp from './StatusLamp.vue'

describe('the status lamp', () => {
  it.each(['published', 'draft', 'changed', 'scheduled', 'failed'] as const)('shows %s', (state) => {
    const w = mount(StatusLamp, { props: { state, label: `Is ${state}` } })
    expect(w.classes()).toContain(`rz-lamp--${state}`)
    expect(w.text()).toBe(`Is ${state}`)
    expect(w.get('.gt-status-lamp__dot').attributes('aria-hidden')).toBe('true')
  })

  it('falls back to the state as its name', () => {
    expect(mount(StatusLamp, { props: { state: 'failed' } }).text()).toBe('failed')
  })

  it('draws the word only when asked to', () => {
    const label = (showLabel: boolean) => mount(StatusLamp, { props: { state: 'draft', label: 'Draft', showLabel } }).find('.gt-status-lamp__label')
    expect(label(false).exists()).toBe(false)
    expect(label(true).text()).toBe('Draft')
  })
})
