// Invitations on the Members page. Kept out of the page so the rules can be
// tested without a browser.
import type { Invitation } from '~/composables/useResonans'

// The link an admin passes on. It carries no secret: the invitation is matched
// on the address the identity provider verified at login (ADR 0002), so the link
// is simply the editor's login page.
export function inviteLink(origin: string): string {
  return `${origin.replace(/\/+$/, '')}/login`
}

// Invitations still worth showing beside the members: waiting ones, and expired
// ones (so the admin sees why someone got no role). An accepted invitation is
// a member now; a revoked one was put away on purpose.
export function openInvitations(list: Invitation[]): Invitation[] {
  return list.filter((i) => i.status === 'pending' || i.status === 'expired')
}

// The choices for how long an invitation stays open, in days. The server
// accepts 1-90 and defaults to 14.
export const INVITE_DAYS = [7, 14, 30, 90] as const
