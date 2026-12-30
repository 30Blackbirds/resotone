import { describe, expect, it } from 'vitest'
import type { OrgInvitation } from '~/composables/useResonans'
import { grantList, INVITE_DAYS, inviteRefusal, mailUnderway, notDelivered, openInvitations, renewal } from './invitations'
import { band, person } from '../../test/fake'
import { t } from '~/test/nuxt'

const inv = (i: number, status: OrgInvitation['status'], id = `inv-${i}`, projectId = 'p1'): OrgInvitation => ({
  id,
  orgId: 'o1',
  email: person(i).email,
  orgRole: 'member',
  status,
  grants: [{ projectId, projectName: band(0).name, role: 'editor' }],
  createdAt: '2026-12-01T00:00:00Z',
  expiresAt: '2026-12-31T00:00:00Z',
})
const ids = (list: OrgInvitation[]) => list.map((i) => i.id)

describe('openInvitations', () => {
  it('keeps what still needs the inviter: waiting, expired and declined (US-R036)', () => {
    const list = [inv(0, 'pending'), inv(1, 'accepted'), inv(2, 'expired'), inv(3, 'revoked'), inv(4, 'declined')]
    expect(ids(openInvitations(list))).toEqual(['inv-0', 'inv-2', 'inv-4'])
  })

  it('shows an address once, by its newest invitation, so a renewed one replaces the expired (US-R036)', () => {
    expect(ids(openInvitations([inv(0, 'pending', 'new'), inv(0, 'expired', 'old')]))).toEqual(['new'])
    expect(ids(openInvitations([inv(0, 'accepted', 'new'), inv(0, 'expired', 'old')]))).toEqual([])
    expect(ids(openInvitations([inv(0, 'revoked', 'new'), inv(0, 'expired', 'old')]))).toEqual([])
  })

  it('can keep to one project', () => {
    expect(ids(openInvitations([inv(0, 'pending'), inv(1, 'pending', 'other', 'p2')], 'p1'))).toEqual(['inv-0'])
  })
})

describe('the mail of an invitation (US-R380 AC-6)', () => {
  const made = Date.parse(inv(0, 'pending').createdAt)

  it('is a failure only while the invitation waits', () => {
    expect(notDelivered({ ...inv(0, 'pending'), mailFailed: true })).toBe(true)
    expect(notDelivered({ ...inv(0, 'accepted'), mailFailed: true })).toBe(false)
    expect(notDelivered(inv(0, 'pending'))).toBe(false)
  })

  it('is watched for ten minutes, until it failed or was answered', () => {
    expect(mailUnderway(inv(0, 'pending'), made + 60_000)).toBe(true)
    expect(mailUnderway(inv(0, 'pending'), made + 11 * 60_000)).toBe(false)
    expect(mailUnderway({ ...inv(0, 'pending'), mailFailed: true }, made)).toBe(false)
    expect(mailUnderway(inv(0, 'accepted'), made)).toBe(false)
  })
})

describe('grantList', () => {
  it('names each project with the role in it', () => {
    const [a, b] = [band(0).name, band(1).name]
    expect(grantList(t, [{ projectName: a, role: 'editor' }, { name: b, role: 'admin' }, { role: 'viewer' }])).toBe(
      `${a}, editor; ${b}, admin; a project, viewer`,
    )
  })
})

describe('a project that is gone', () => {
  const [kept, gone] = [band(0).name, band(1).name]
  const invitation = {
    ...inv(0, 'expired'),
    grants: [
      { projectId: 'p1', projectName: kept, role: 'editor' },
      { projectId: 'p2', projectName: gone, role: 'viewer', gone: true },
    ],
  }
  it('is not something the invitation gives', () => {
    expect(grantList(t, invitation.grants)).toBe(`${kept}, editor`)
  })
  it('is left out when the invitation is sent again (US-R036)', () => {
    expect(renewal(invitation).grants).toEqual([{ projectId: 'p1', role: 'editor' }])
  })
})

describe('renewal', () => {
  it('invites the same address again with the same roles and lifetime (US-R036)', () => {
    expect(renewal(inv(0, 'expired'))).toEqual({
      email: person(0).email,
      orgRole: 'member',
      grants: [{ projectId: 'p1', role: 'editor' }],
      expiresInDays: 30,
    })
  })
  it('takes the place of one that still waits (US-R036)', () => {
    expect(renewal(inv(0, 'pending')).replaces).toBe('inv-0')
  })
})

describe('inviteRefusal', () => {
  const refused = (status: number, code?: string) => inviteRefusal(t, { status, data: { error: 'worded any way', code } }, 'a@example.test')
  it('says what to do about each refusal (US-R035)', () => {
    expect(refused(409, 'already_invited')).toBe('This address already has an open invitation.')
    expect(refused(409, 'already_member')).toBe(
      'a@example.test is already a member. Change their role instead.',
    )
    expect(refused(409, 'too_many_invitations')).toBe(
      'The organisation has too many open invitations. Withdraw some first.',
    )
    expect(refused(409, 'invitation_closed')).toBe('This invitation is no longer open.')
    expect(refused(403, 'other_projects')).toBe(
      'This invitation is also to projects you do not administer. Ask an organisation admin to send it again.',
    )
    expect(refused(400, 'invalid_email')).toBe('Enter one email address.')
    expect(refused(400)).toBe('The invitation could not be sent. Try again.')
    expect(refused(403)).toBe('You may not give this role.')
    expect(refused(500)).toBe('The invitation could not be sent. Try again.')
  })
})

describe('INVITE_DAYS', () => {
  it('stays inside what the server accepts and offers its default', () => {
    expect(INVITE_DAYS.every((d) => d >= 1 && d <= 90)).toBe(true)
    expect(INVITE_DAYS).toContain(14)
  })
})
