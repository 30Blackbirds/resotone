// A project's lists (US-R250 to US-R258): shared values, such as genres or
// venues, that option fields take their choices from. Lists replace the
// datasources that were planned and never built.
//
// The calls are built on one `request` function, so the tests can hand in a
// fake one; the Lists overlay takes them from useLists(). What a refusal means
// to a person is said in one place (taxonomyRefusal), shared with useTags.

import { apiText } from '~/utils/errorText'
import type { Translate } from '~/utils/shell'

/** One of a project's lists. `name` is what fields refer to. */
export interface List {
  id: string
  name: string
  label: string
  entries: number
  languages?: string[]
  createdAt: string
  updatedAt: string
}

/** One value of a list: what documents store, its name per language, its place. */
export interface ListEntry {
  value: string
  names: Record<string, string>
  position: number
}

export interface EntryPage {
  entries: ListEntry[]
  total: number
}

/** A field that takes its choices from a list. */
export interface FieldRef {
  component: string
  /** The field's technical name; "tracks.mood" for one inside a list of objects. */
  field: string
  label?: string
}

/** Who holds a value of a list. */
export interface EntryUse {
  documents: number
  /** How many of them are published. */
  live: number
  fields: FieldRef[]
  /** The fields that have the value as their default. */
  defaults: FieldRef[]
  /** Stands for exactly these documents; '' when nothing uses the value. */
  confirm: string
}

export interface ImportResult {
  added: number
  updated: number
  unchanged: number
}

/** Why a row of a file is refused. */
export interface RowProblem {
  code: string
  /** For `duplicate`: the line the value is on already. */
  line?: number
  /** For `name`: the language of the name. */
  language?: string
}

export interface ImportRow {
  line: number
  status: 'new' | 'changed' | 'unchanged' | 'refused'
  value: string
  /** The names in the file; an empty cell is left out and keeps the name. */
  names: Record<string, string>
  /** The names the value has now. */
  was?: Record<string, string>
  problem?: RowProblem
}

/** What a file would do to a list. Nothing is stored by asking. */
export interface ImportCheck extends ImportResult {
  refused: number
  languages: string[]
  rows: ImportRow[]
  /** Stands for exactly these additions and changes; '' while a row is refused. */
  confirm: string
}

export type Request = <T>(path: string, opts?: Record<string, unknown>) => Promise<T>

/** The page size the overlay asks for; the API allows up to 500. */
export const PAGE_SIZE = 100

const LIST_NAME = /^[a-z][a-z0-9_]{0,62}$/

/** Whether s can be a list's technical name. The API checks the same shape. */
export function validListName(s: string): boolean {
  return LIST_NAME.test(s)
}

/** The entry's name in `locale`, else in `fallback`, else its value. */
export function entryName(e: Pick<ListEntry, 'value' | 'names'>, locale: string, fallback = ''): string {
  return e.names[locale] || (fallback && e.names[fallback]) || e.value
}

/** A field as a list says it: "release.genre". */
export const refName = (f: FieldRef): string => `${f.component}.${f.field}`

/** Every field by its technical name: "a.b, c.d and e.f". */
export const refNames = (t: Translate, fields: FieldRef[]): string => joined(t, fields.map(refName))

/** "a", "a and b", "a, b and c". */
export function joined(t: Translate, words: string[]): string {
  return words.length < 2 ? (words[0] ?? '') : t('{list} and {last}', { list: words.slice(0, -1).join(', '), last: words.at(-1)! })
}

interface FetchError {
  statusCode?: number
  status?: number
  data?: { code?: string; error?: string; fields?: FieldRef[]; use?: EntryUse; check?: ImportCheck; line?: number; tags?: string[] }
}

/** What the API answered with a refusal. */
export const refusalData = (err: unknown): NonNullable<FetchError['data']> => ((err ?? {}) as FetchError).data ?? {}

/** Why a value cannot be changed: the documents that hold it, or else the fields
 *  that have it as their default. */
export function heldBy(t: Translate, { documents, defaults }: Pick<EntryUse, 'documents' | 'defaults'>): string {
  if (!documents) return t('It is the default value of {fields}, so it cannot be changed. The names can.', { fields: refNames(t, defaults) })
  return documents === 1 ? t('1 document uses this value, so it cannot be changed. The names can.') : t('{n} documents use this value, so it cannot be changed. The names can.', { n: documents })
}

/** The refusal as a sentence for a person. The API refuses rather than loses
 *  data: a list or value in use, a name already taken, a file that is wrong. */
export function taxonomyRefusal(t: Translate, err: unknown): string {
  const e = (err ?? {}) as FetchError
  const status = e.statusCode ?? e.status ?? 0
  const d = e.data ?? {}
  const reason = apiText(t, d.error ?? '')
  switch (status) {
    case 403:
      return t('Only administrators can change lists and tags.')
    case 404:
      return t('It is no longer there. Reload and try again.')
    case 409:
      if (d.code === 'list_in_use') return t('The list is used by {fields}. Take it off there first.', { fields: refNames(t, d.fields ?? []) })
      if (d.code === 'value_in_use' && d.use) return heldBy(t, d.use)
      return t('That name is already taken.')
    case 413:
      return t('The file is too large: at most 5,000 rows and 1 MB.')
    case 415:
      return t('Choose a CSV file.')
    case 422:
      if (d.line) return t('Line {line} of the file: {reason}', { line: d.line, reason: reason ?? t('Something in the form is not right. Check it and try again.') })
      if (reason) return t('The file cannot be used: {reason}', { reason })
      if (d.tags?.length) return t('Unknown tags: {tags}', { tags: d.tags.join(', ') })
      return t('Something in the form is not right. Check it and try again.')
    case 502:
    case 503:
      return t('We could not reach Resotone. Try again in a moment.')
  }
  return t('Something went wrong. Try again.')
}

const enc = encodeURIComponent

function upload(file: Blob): FormData {
  const form = new FormData()
  form.append('file', file)
  return form
}

/** The list calls on one request function. */
export function listsClient(request: Request) {
  const base = (list: string) => `/api/v1/lists/${enc(list)}`
  const json = { 'Content-Type': 'application/json' }
  return {
    lists: () => request<{ lists: List[] }>('/api/v1/lists').then((r) => r.lists),
    create: (name: string, label: string) =>
      request<List>('/api/v1/lists', { method: 'POST', body: { name, label }, headers: json }),
    rename: (list: string, change: { name?: string; label?: string }) =>
      request<List>(base(list), { method: 'PATCH', body: change, headers: json }),
    remove: (list: string) => request<void>(base(list), { method: 'DELETE' }),
    usage: (list: string) => request<{ fields: FieldRef[] }>(`${base(list)}/usage`).then((r) => r.fields),
    entries: (list: string, q: { search?: string; offset?: number; limit?: number } = {}) => {
      const p = new URLSearchParams()
      if (q.search) p.set('search', q.search)
      p.set('limit', String(q.limit ?? PAGE_SIZE))
      if (q.offset) p.set('offset', String(q.offset))
      return request<EntryPage>(`${base(list)}/entries?${p}`)
    },
    addEntries: (list: string, entries: Pick<ListEntry, 'value' | 'names'>[]) =>
      request<{ entries: ListEntry[] }>(`${base(list)}/entries`, {
        method: 'POST',
        body: { entries },
        headers: json,
      }).then((r) => r.entries),
    updateEntry: (list: string, value: string, change: { value?: string; names?: Record<string, string> }) =>
      request<ListEntry>(`${base(list)}/entries/${enc(value)}`, { method: 'PATCH', body: change, headers: json }),
    moveEntry: (list: string, value: string, position: number) =>
      request<ListEntry>(`${base(list)}/entries/${enc(value)}/move`, {
        method: 'POST',
        body: { position },
        headers: json,
      }),
    entryUse: (list: string, value: string) => request<EntryUse>(`${base(list)}/entries/${enc(value)}/usage`),
    /** Removes a value; `confirm` is the answer to who uses it. */
    removeEntry: (list: string, value: string, confirm = '') =>
      request<void>(`${base(list)}/entries/${enc(value)}${confirm && `?confirm=${enc(confirm)}`}`, { method: 'DELETE' }),
    /** What a file would do, row by row. */
    checkCSV: (list: string, file: Blob) => request<ImportCheck>(`${base(list)}/import?check=1`, { method: 'POST', body: upload(file) }),
    /** Imports the file the check was made of. */
    importCSV: (list: string, file: Blob, confirm: string) =>
      request<ImportResult>(`${base(list)}/import?confirm=${enc(confirm)}`, { method: 'POST', body: upload(file) }),
    exportCSV: (list: string) => request<Blob>(`${base(list)}/export`, { responseType: 'blob' }),
  }
}

export type ListsClient = ReturnType<typeof listsClient>

export function useLists(): ListsClient {
  return listsClient(useResonans().request as Request)
}
