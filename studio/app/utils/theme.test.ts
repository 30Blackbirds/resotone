// The installation's theme on the page (US-R384).
import { describe, expect, it } from 'vitest'
import { applyTheme, themeVariables } from './theme'

describe('themeVariables', () => {
  it('maps each token to its variable', () => {
    expect(themeVariables({ ink: '#123456', selection: '#abc', selectionSoft: '#fff', accent: '#e94560', success: '#2f9e44' })).toEqual({
      '--rz-theme-ink': '#123456',
      '--rz-theme-selection': '#abc',
      '--rz-theme-selection-soft': '#fff',
      '--rz-theme-accent': '#e94560',
      '--rz-theme-success': '#2f9e44',
    })
  })

  it('leaves out a token that is missing or not a colour', () => {
    expect(themeVariables({ ink: 'red', accent: 'url(x)', success: 42, selection: '#12345' })).toEqual({})
    expect(themeVariables(null)).toEqual({})
  })
})

describe('applyTheme', () => {
  it('sets the variables, and a second theme removes what the first set', () => {
    const el = document.createElement('div')
    applyTheme({ ink: '#111111', accent: '#222222' }, el)
    expect(el.style.getPropertyValue('--rz-theme-ink')).toBe('#111111')
    expect(el.style.getPropertyValue('--rz-theme-accent')).toBe('#222222')
    applyTheme({ ink: '#333333' }, el)
    expect(el.style.getPropertyValue('--rz-theme-ink')).toBe('#333333')
    expect(el.style.getPropertyValue('--rz-theme-accent')).toBe('')
  })

  it('works on the page root by default', () => {
    applyTheme({ success: '#00ff00' })
    expect(document.documentElement.style.getPropertyValue('--rz-theme-success')).toBe('#00ff00')
    applyTheme(null)
    expect(document.documentElement.style.getPropertyValue('--rz-theme-success')).toBe('')
  })
})
