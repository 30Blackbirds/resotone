// Reads what Resotone mailed from the stack's mail sink (internal/e2efake).
import { expect } from '@playwright/test'
import { stack } from './stack'

export interface Mail {
  to: string
  subject: string
  body: string
  links: string[]
}

export async function mailsTo(email: string, base = stack.fake): Promise<Mail[]> {
  const res = await fetch(`${base}/mail?to=${encodeURIComponent(email)}`)
  if (!res.ok) throw new Error(`mail sink answered ${res.status}`)
  return (await res.json()) as Mail[]
}

/** Waits until the address has received `count` mails whose subject matches,
 *  and returns them, oldest first. */
export async function waitForMails(email: string, subject: RegExp, count = 1): Promise<Mail[]> {
  let found: Mail[] = []
  await expect
    .poll(
      async () => {
        found = (await mailsTo(email)).filter((m) => subject.test(m.subject))
        return found.length
      },
      { message: `${count} mail(s) to ${email} with a subject like ${subject}`, timeout: 15_000 },
    )
    .toBeGreaterThanOrEqual(count)
  return found
}

/** The one link in a mail that leads into the editor (it carries the token in
 *  its #fragment). */
export function editorLink(mail: Mail, path: string): string {
  const link = mail.links.find((l) => new URL(l).pathname === path)
  if (!link) throw new Error(`no ${path} link in "${mail.subject}": ${mail.links.join(', ')}`)
  return link
}

/** Moves the expiry of every open link, or invitation, for the address into
 *  the past, as the clock would. */
export async function age(what: 'links' | 'invitations', email: string): Promise<void> {
  const res = await fetch(`${stack.fake}/control/age/${what}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ email }),
  })
  if (!res.ok) throw new Error(`ageing ${what} answered ${res.status}`)
  const { aged } = (await res.json()) as { aged: number }
  if (aged < 1) throw new Error(`nothing to age: no open ${what} for ${email}`)
}

/** The pattern each kind of mail's subject matches (internal/accounts/templates.go). */
export const SUBJECTS = {
  confirm: /^Confirm your email address/,
  signIn: /^Your sign-in link/,
  reset: /^Choose a new password/,
  invitation: /^Join /,
  emailChange: /^Confirm your new email address/,
} as const
