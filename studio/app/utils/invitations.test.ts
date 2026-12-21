import { describe, expect, it } from 'vitest'
import type { Invitation } from '~/composables/useResonans'
import { INVITE_DAYS, inviteLink, openInvitations } from './invitations'
import { person } from '../../test/fake'

const inv = (i: number, status: Invitation['status']): Invitation => ({
  id: `inv-${i}`,
  email: person(i).email,
  role: 'editor',
  status,
  createdAt: '2026-12-17T00:00:00Z',
  expiresAt: '2026-12-31T00:00:00Z',
})

describe('inviteLink', () => {
  it('is the editor login page and carries nothing else', () => {
    expect(inviteLink('https://cms.example.org')).toBe('https://cms.example.org/login')
    expect(inviteLink('https://cms.example.org/')).toBe('https://cms.example.org/login')
  })
})

describe('openInvitations', () => {
  it('keeps waiting and expired invitations, in order', () => {
    const list = [inv(0, 'pending'), inv(1, 'accepted'), inv(2, 'expired'), inv(3, 'revoked')]
    expect(openInvitations(list).map((i) => i.id)).toEqual(['inv-0', 'inv-2'])
  })
})

describe('INVITE_DAYS', () => {
  it('stays inside what the server accepts and offers its default', () => {
    expect(INVITE_DAYS.every((d) => d >= 1 && d <= 90)).toBe(true)
    expect(INVITE_DAYS).toContain(14)
  })
})
