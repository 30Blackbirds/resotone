// The languages Studio's interface can be read in (US-R011). To add one, write
// its dictionary next to da.ts and add an entry here; nothing else knows which
// languages there are. i18n.test.ts holds every dictionary to the source.
import { da } from './da'

export interface Language {
  /** The language tag: what is stored on the account, and the page's lang. */
  code: string
  /** The language's own name for itself, as the user menu shows it. */
  name: string
  /** The tag dates and numbers are written by, when it is not the code. */
  format?: string
  /** The text for each English one. English needs none: it is the key. */
  texts: Record<string, string>
}

export const LANGUAGES: readonly Language[] = [
  { code: 'en', name: 'English', format: 'en-GB', texts: {} },
  { code: 'da', name: 'Dansk', texts: da },
]

const byCode = new Map(LANGUAGES.map((l) => [l.code, l]))

/** The first of `codes` Studio has texts for, else English. */
export function pickLanguage(...codes: (string | null | undefined)[]): Language {
  const code = codes.find((c) => c && byCode.has(c))
  return byCode.get(code ?? 'en')!
}
