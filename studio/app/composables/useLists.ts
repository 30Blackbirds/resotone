// A project's lists (US-R250 to US-R258): shared values, such as genres or
// venues, that option fields take their choices from. Lists replace the
// datasources that were planned and never built.
//
// The calls are built on one `request` function, so the tests can hand in a
// fake one; the Lists overlay takes them from useLists(). What a refusal means
// to a person is said in one place (taxonomyRefusal), shared with useTags.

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

/** A component field that takes its choices from a list. */
export interface FieldRef {
  component: string
  field: string
}

export interface ImportResult {
  added: number
  updated: number
}

export type Request = <T>(path: string, opts?: Record<string, unknown>) => Promise<T>
type Translate = (key: string, params?: Record<string, string | number>) => string

/** The page size the overlay asks for; the API allows up to 500. */
export const PAGE_SIZE = 100

const LIST_NAME = /^[a-z][a-z0-9_]{0,62}$/

/** Whether s can be a list's technical name. The API checks the same shape. */
export function validListName(s: string): boolean {
  return LIST_NAME.test(s)
}

// TODO(grundtone): no slugify helper; move there when it ships.
/** A technical name proposed from a label: lower case, ASCII, `sep` between
 *  words. Danish ae, oe and aa are spelled out rather than dropped. */
export function suggestName(label: string, sep: '_' | '-' = '_'): string {
  const ascii = label
    .toLowerCase()
    .replaceAll('\u00e6', 'ae')
    .replaceAll('\u00f8', 'oe')
    .replaceAll('\u00e5', 'aa')
    .normalize('NFKD')
    .replaceAll(/[̀-ͯ]/g, '')
  const words = ascii.split(/[^a-z0-9]+/).filter(Boolean)
  let name = words.join(sep)
  // A list name starts with a letter; a tag name may start with a digit.
  if (sep === '_') name = name.replace(/^[0-9_]+/, '')
  return name.slice(0, 63)
}

/** The entry's name in `locale`, else in `fallback`, else its value. */
export function entryName(e: Pick<ListEntry, 'value' | 'names'>, locale: string, fallback = ''): string {
  return e.names[locale] || (fallback && e.names[fallback]) || e.value
}

/** The languages the entries are named in, sorted, for the table's columns. */
export function entryLanguages(entries: ListEntry[]): string[] {
  return [...new Set(entries.flatMap((e) => Object.keys(e.names)))].sort()
}

interface FetchError {
  statusCode?: number
  status?: number
  data?: { error?: string; fields?: FieldRef[]; documents?: number; line?: number; tags?: string[] }
}

/** The refusal as a sentence for a person. The API refuses rather than loses
 *  data: a list or value in use, a name already taken, a file that is wrong. */
export function taxonomyRefusal(t: Translate, err: unknown): string {
  const e = (err ?? {}) as FetchError
  const status = e.statusCode ?? e.status ?? 0
  const d = e.data ?? {}
  switch (status) {
    case 403:
      return t('Only administrators can change lists and tags.')
    case 404:
      return t('It is no longer there. Reload and try again.')
    case 409: {
      const fields = d.fields?.length ?? 0
      if (fields > 0) {
        return t('Used by {n} fields: {fields}. Remove the list from them first.', {
          n: fields,
          fields: d.fields!.map((f) => `${f.component}.${f.field}`).join(', '),
        })
      }
      if (d.documents) return t('{n} documents use this value. Change them first.', { n: d.documents })
      return t('That name is already taken.')
    }
    case 413:
      return t('The file is too large: at most 5,000 rows and 1 MB.')
    case 415:
      return t('Choose a CSV file.')
    case 422:
      if (d.line) return t('Line {line} of the file: {reason}', { line: d.line, reason: d.error ?? '' })
      if (d.tags?.length) return t('Unknown tags: {tags}', { tags: d.tags.join(', ') })
      return t('Something in the form is not right. Check it and try again.')
    case 502:
    case 503:
      return t('We could not reach Resotone. Try again in a moment.')
  }
  return t('Something went wrong. Try again.')
}

const enc = encodeURIComponent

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
    removeEntry: (list: string, value: string) =>
      request<void>(`${base(list)}/entries/${enc(value)}`, { method: 'DELETE' }),
    importCSV: (list: string, file: Blob) => {
      const form = new FormData()
      form.append('file', file)
      return request<ImportResult>(`${base(list)}/import`, { method: 'POST', body: form })
    },
    exportCSV: (list: string, languages: string[] = []) =>
      request<Blob>(
        `${base(list)}/export${languages.length ? `?languages=${enc(languages.join(','))}` : ''}`,
        { responseType: 'blob' },
      ),
  }
}

export type ListsClient = ReturnType<typeof listsClient>

export function useLists(): ListsClient {
  return listsClient(useResonans().request as Request)
}
