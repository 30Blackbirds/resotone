import { describe, expect, it } from 'vitest'
import { userLabel } from './useAuth'
import { person } from '../../test/fake'

const ada = person(0)

describe('userLabel', () => {
  it('prefers the name, then the address, then the subject', () => {
    expect(userLabel({ sub: 's', email: ada.email, name: ada.name })).toBe(ada.name)
    expect(userLabel({ sub: 's', email: ada.email })).toBe(ada.email)
    expect(userLabel({ sub: 's' })).toBe('s')
  })

  it('is empty, never "undefined", without a user', () => {
    expect(userLabel(null)).toBe('')
    expect(userLabel(undefined)).toBe('')
  })
})
