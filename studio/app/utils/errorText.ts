// What a failed call says to a person, in the interface language. The API
// answers in English; the sentences a person can meet are in i18n/apiTexts.ts,
// and one that is not there is said by what kind of refusal it was. The API's
// own words are never shown untranslated.
import { API_TEXTS } from '~/i18n/apiTexts'
import { errorStatus, type Translate } from '~/utils/shell'

const escaped = (s: string) => s.replaceAll(/[.*+?^${}()|[\]\\]/g, String.raw`\$&`)

// The sentence with the most words of its own is tried first, so that
// "{name} is not one of {names}" does not take a more exact one's place.
const own = (key: string) => key.replaceAll(/\{\w+\}/g, '').length
const PATTERNS = [...API_TEXTS]
  .sort((a, b) => own(b) - own(a))
  .map((key) => {
    const names: string[] = []
    // "{token}" of a preview URL is a word of the sentence, not a value.
    const re = key
      .split(/(\{(?!token\})\w+\})/)
      .map((part, i) => {
        if (i % 2 === 0) return escaped(part)
        names.push(part.slice(1, -1))
        return '(.+?)'
      })
      .join('')
    return { key, names, re: new RegExp(`^${re}$`, 's') }
  })

/** An API sentence in the interface language; null for one Studio does not know. */
export function apiText(t: Translate, said: string): string | null {
  for (const { key, names, re } of PATTERNS) {
    const m = re.exec(said)
    if (!m) continue
    // A value can be a sentence itself: "the default value breaks a rule: …".
    return t(key, Object.fromEntries(names.map((n, i) => [n, apiText(t, m[i + 1]!) ?? m[i + 1]!])))
  }
  return null
}

/** Why a call failed, for a person: the API's reason, or what its status means. */
export function errorText(t: Translate, e: unknown): string {
  const said = (e as { data?: { error?: unknown } } | null)?.data?.error
  const known = typeof said === 'string' ? apiText(t, said) : null
  if (known) return known
  const status = errorStatus(e)
  if (!status || status === 502 || status === 503) return t('We could not reach Resotone. Try again in a moment.')
  if (status === 403) return t('You do not have permission to do this')
  if (status === 404) return t('It is no longer there. Reload and try again.')
  if (status === 400 || status === 422) return t('Something in the form is not right. Check it and try again.')
  return t('Something went wrong. Try again.')
}
