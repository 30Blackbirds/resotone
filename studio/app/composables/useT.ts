// The interface's language and its texts (US-R011). English is the source
// language: the English text IS the key, so a string with no translation still
// reads correctly. The other languages are listed in app/i18n/languages.ts, and
// app/i18n/i18n.test.ts fails when one of them lacks a string.
//
// A person's own choice is stored on their account (GET /api/v1/me) and follows
// them. Until they choose, and on the sign-in screens, the installation's
// applies: NUXT_PUBLIC_EDITOR_LOCALE. This is the language of the interface
// only, not of the content being edited.
import { formatDate as writeDate, formatRelativeTime } from '@grundtone/utils'
import type { Me } from '~/composables/useResonans'
import { pickLanguage } from '~/i18n/languages'
import type { TParams, Translate } from '~/utils/shell'

/** Translates `key` and fills `{name}` placeholders; a number is written as the
 *  language writes it. Pure, so it can be tested. */
export function translate(locale: string, key: string, params?: TParams): string {
  const { code, format, texts } = pickLanguage(locale)
  const text = texts[key] ?? key
  if (!params) return text
  return text.replaceAll(/\{(\w+)\}/g, (whole, name: string) => {
    const v = params[name]
    if (v === undefined) return whole
    return typeof v === 'number' ? v.toLocaleString(format ?? code) : v
  })
}

/** The reader's own time zone; grundtone's own is Copenhagen's. */
const zone = () => new Intl.DateTimeFormat().resolvedOptions().timeZone

/** A date, or a date and time, as the language writes it; '' for none. */
export function formatDate(locale: string, iso: string | null | undefined, time = false): string {
  if (!iso) return ''
  const { code, format } = pickLanguage(locale)
  return writeDate(iso, { locale: format ?? code, dateStyle: 'medium', time, timeZone: zone() })
}

/** How long ago, as the language writes it: "5 min ago", and the date after a
 *  week, in the reader's own time zone. A server clock ahead of theirs is "now",
 *  never the future. */
export function formatAgo(locale: string, iso: string, now = new Date()): string {
  const { code, format } = pickLanguage(locale)
  return formatRelativeTime(new Date(Math.min(Date.parse(iso), now.getTime())), {
    now,
    locale: format ?? code,
    style: 'short',
    dateStyle: 'medium',
    timeZone: zone(),
  })
}

export function useT() {
  const me = useState<Me | null>('me', () => null)
  const installation = useRuntimeConfig().public.editorLocale
  const locale = computed(() => pickLanguage(me.value?.person.language, installation).code)
  return {
    /** The language now: it changes when the person is known, or chooses. */
    locale,
    t: ((key, params) => translate(locale.value, key, params)) as Translate,
    date: (iso?: string | null) => formatDate(locale.value, iso),
    ago: (iso: string) => formatAgo(locale.value, iso),
    dateTime: (iso?: string | null) => formatDate(locale.value, iso, true),
  }
}
