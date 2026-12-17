import { describe, expect, it } from 'vitest'
import { userLabel } from './useAuth'

describe('userLabel', () => {
  it('prefers the name, then the address, then the subject', () => {
    expect(userLabel({ sub: 's', email: 'a@example.org', name: 'A' })).toBe('A')
    expect(userLabel({ sub: 's', email: 'a@example.org' })).toBe('a@example.org')
    expect(userLabel({ sub: 's' })).toBe('s')
  })

  it('is empty, never "undefined", without a user', () => {
    expect(userLabel(null)).toBe('')
    expect(userLabel(undefined)).toBe('')
  })
})
