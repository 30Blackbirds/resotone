import { describe, expect, it } from 'vitest'
import type { Invitation } from '~/composables/useResonans'
import { INVITE_DAYS, inviteLink, openInvitations } from './invitations'

const inv = (id: string, status: Invitation['status']): Invitation => ({
  id,
  email: `${id}@example.org`,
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
    const list = [inv('a', 'pending'), inv('b', 'accepted'), inv('c', 'expired'), inv('d', 'revoked')]
    expect(openInvitations(list).map((i) => i.id)).toEqual(['a', 'c'])
  })
})

describe('INVITE_DAYS', () => {
  it('stays inside what the server accepts and offers its default', () => {
    expect(INVITE_DAYS.every((d) => d >= 1 && d <= 90)).toBe(true)
    expect(INVITE_DAYS).toContain(14)
  })
})
