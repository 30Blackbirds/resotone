// Invitations to an organisation, as the two Members pages show them. Kept
// out of the pages so the rules can be tested without a browser.
import type { NewInvitation, OrgInvitation } from '~/composables/useResonans'
import { errorCode, errorStatus, type Translate } from '~/utils/shell'
import { projectRoleLabel } from '~/utils/workspace'

/** The invitations still worth showing beside the members, one per address:
 *  its newest, when it waits, expired or was declined. An accepted one is a
 *  member now, and a withdrawn one was put away on purpose. `list` is newest
 *  first, as the server sends it. */
export function openInvitations(list: OrgInvitation[], projectId?: string): OrgInvitation[] {
  const seen = new Set<string>()
  return list
    .filter((i) => !seen.has(i.email) && !!seen.add(i.email))
    .filter((i) => i.status !== 'accepted' && i.status !== 'revoked')
    .filter((i) => !projectId || i.grants.some((g) => g.projectId === projectId))
}

/** Whether the inviter must hear that the invitation never arrived. */
export const notDelivered = (i: OrgInvitation) => i.status === 'pending' && !!i.mailFailed

/** Whether its mail may still turn out not to arrive: it is new, and nothing
 *  went wrong yet. */
export const mailUnderway = (i: OrgInvitation, now = Date.now()) =>
  i.status === 'pending' && !i.mailFailed && now - Date.parse(i.createdAt) < 10 * 60_000

/** Projects with the role in each, as "Album, editor; Tour, viewer", without
 *  the ones that are gone. */
export function grantList(
  t: (key: string) => string,
  grants: { name?: string; projectName?: string; role: string; gone?: boolean }[],
): string {
  return grants.filter((g) => !g.gone).map((g) => `${g.name ?? g.projectName ?? t('a project')}, ${projectRoleLabel(t, g.role).toLocaleLowerCase()}`).join('; ')
}

const DAY = 24 * 60 * 60 * 1000

/** The same invitation once more, without the projects that are gone: the
 *  server refuses those. It takes the place of one that still waits. */
export function renewal(i: OrgInvitation): NewInvitation {
  return {
    email: i.email,
    orgRole: i.orgRole,
    grants: i.grants.filter((g) => !g.gone).map(({ projectId, role }) => ({ projectId, role })),
    expiresInDays: Math.round((Date.parse(i.expiresAt) - Date.parse(i.createdAt)) / DAY),
    ...(i.status === 'pending' ? { replaces: i.id } : {}),
  }
}

/** Why an invitation to an address was refused, as a sentence for the inviter. */
export function inviteRefusal(t: Translate, e: unknown, address: string): string {
  switch (errorCode(e)) {
    case 'already_invited':
      return t('This address already has an open invitation.')
    case 'already_member':
      return t('{address} is already a member. Change their role instead.', { address })
    case 'too_many_invitations':
      return t('The organisation has too many open invitations. Withdraw some first.')
    case 'invitation_closed':
      return t('This invitation is no longer open.')
    case 'other_projects':
      return t('This invitation is also to projects you do not administer. Ask an organisation admin to send it again.')
    case 'invalid_email':
      return t('Enter one email address.')
  }
  return errorStatus(e) === 403 ? t('You may not give this role.') : t('The invitation could not be sent. Try again.')
}

/** The choices for how long an invitation stays open, in days. The server
 *  accepts 1-90 and defaults to 14. */
export const INVITE_DAYS = [7, 14, 30, 90] as const
export const DEFAULT_INVITE_DAYS = 14
