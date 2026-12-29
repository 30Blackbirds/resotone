// The choices typed on an Option field (US-R231), as the field stores them and
// as the rows they are written in. A list's entries are in useLists.
import type { Field } from '~/composables/useResonans'
import { entryName } from '~/composables/useLists'

type Typed = Pick<Field, 'options' | 'optionNames'>

/** One choice as it is written. `key` stays the same while its value is typed. */
export interface ChoiceRow {
  key: string
  value: string
  names: Record<string, string>
  /** The value it is saved with, '' for one that is not saved. */
  was: string
}

/** What a typed choice is called in `locale`, else in the main language, else
 *  its value. */
export const optionName = (f: Typed, value: string, locale: string, main: string): string =>
  entryName({ value, names: f.optionNames?.[value] ?? {} }, locale, main)

let made = 0
export const newRow = (value = '', names: Record<string, string> = {}, was = ''): ChoiceRow => ({ key: `choice-${++made}`, value, names: { ...names }, was })

/** The choices as rows; those in `saved` are saved. */
export const toRows = (f: Typed, saved: readonly string[]): ChoiceRow[] =>
  (f.options ?? []).map((v) => newRow(v, f.optionNames?.[v], saved.includes(v) ? v : ''))

/** The rows as the field stores them. A row with nothing in it is not there
 *  yet; one with only a name keeps its empty value, which a save refuses. */
export function fromRows(rows: readonly ChoiceRow[]): Typed {
  const options: string[] = []
  const names: NonNullable<Field['optionNames']> = {}
  for (const row of rows) {
    const value = row.value.trim()
    const said = Object.fromEntries(Object.entries(row.names).filter(([, name]) => name.trim()))
    const named = Object.keys(said).length > 0
    if (!value && !named) continue
    options.push(value)
    if (named && value) names[value] = said
  }
  return { options, optionNames: Object.keys(names).length ? names : undefined }
}
