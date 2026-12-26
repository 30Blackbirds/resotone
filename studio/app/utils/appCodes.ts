// The second sign-in step of a Resotone account (US-R016).

/** What a person can do about their app on My account. */
export type AppChange = 'set-up' | 'replace' | 'codes' | 'remove'

/** The recovery codes as the file a person keeps. */
export function recoveryFile(title: string, codes: string[]): Blob {
  return new Blob([`${title}\n\n${codes.join('\n')}\n`], { type: 'text/plain' })
}
