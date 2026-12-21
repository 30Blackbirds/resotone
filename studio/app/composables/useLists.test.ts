// The parts of the Lists and Tags overlays that decide something: names, what
// a refusal says, and which call each action makes.
import { describe, expect, it, vi } from 'vitest'

vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
const { translate } = await import('./useT')
const { entryLanguages, entryName, listsClient, suggestName, taxonomyRefusal, validListName } = await import(
  './useLists'
)
const { filterTags, tagsClient, validTagName } = await import('./useTags')
const { tag } = await import('../../test/fake')
// Tags and list values come from rockfaker (seed 42): genre 4 is "Viking Metal",
// genre 6 "Hygge Pop". A technical name is the genre in lower case with "-".
const techName = (label: string) => label.toLowerCase().replaceAll(' ', '-')
const metal = { label: tag(4), name: techName(tag(4)) }
const pop = { label: tag(6), name: techName(tag(6)) }
const en = (key: string, params?: Record<string, string | number>) => translate('en', key, params)

function fakeRequest<T>(answer: T) {
  const calls: { path: string; opts: Record<string, unknown> }[] = []
  const request = vi.fn(async (path: string, opts: Record<string, unknown> = {}) => {
    calls.push({ path, opts })
    return answer
  })
  return { request: request as unknown as <R>(p: string, o?: Record<string, unknown>) => Promise<R>, calls }
}

describe('names', () => {
  it('takes the API shape of a list name', () => {
    expect(validListName('genres')).toBe(true)
    expect(validListName('music_genres2')).toBe(true)
    expect(validListName('2genres')).toBe(false)
    expect(validListName('Genres')).toBe(false)
    expect(validListName('a-b')).toBe(false)
    expect(validListName('')).toBe(false)
  })

  it('takes the API shape of a tag name', () => {
    expect(validTagName('summer-2027')).toBe(true)
    expect(validTagName('2027')).toBe(true)
    expect(validTagName('-x')).toBe(false)
    expect(validTagName('Summer')).toBe(false)
  })

  it('proposes a name from a label, spelling out Danish letters', () => {
    expect(suggestName('Music genres')).toBe('music_genres')
    expect(suggestName('Spillesteder i \u00e5rhus')).toBe('spillesteder_i_aarhus')
    expect(suggestName('S\u00f8 og \u00e6ble')).toBe('soe_og_aeble')
    expect(suggestName('Caf\u00e9')).toBe('cafe')
    expect(suggestName('2027 season')).toBe('season')
    expect(suggestName('2027 season', '-')).toBe('2027-season')
    expect(validListName(suggestName('x'.repeat(100)))).toBe(true)
  })
})

describe('entries', () => {
  const e = { value: metal.name, names: { da: `${metal.label} (dansk)`, en: metal.label }, position: 1 }

  it('names an entry in the language asked, then the default, then its value', () => {
    expect(entryName(e, 'da')).toBe(`${metal.label} (dansk)`)
    expect(entryName(e, 'de', 'en')).toBe(metal.label)
    expect(entryName(e, 'de')).toBe(metal.name)
    expect(entryName({ value: 'x', names: {} }, 'da', 'en')).toBe('x')
  })

  it('lists the languages the entries are named in', () => {
    expect(entryLanguages([e, { value: 'pop', names: { sv: 'Pop' }, position: 2 }])).toEqual(['da', 'en', 'sv'])
    expect(entryLanguages([])).toEqual([])
  })
})

describe('taxonomyRefusal', () => {
  const refuse = (status: number, data?: Record<string, unknown>) => taxonomyRefusal(en, { statusCode: status, data })

  it('names the fields that use a list', () => {
    expect(refuse(409, { fields: [{ component: 'concert', field: 'genre' }], documents: 0 })).toBe(
      'Used by 1 fields: concert.genre. Remove the list from them first.',
    )
  })

  it('counts the documents that hold a value', () => {
    expect(refuse(409, { fields: [], documents: 3 })).toBe('3 documents use this value. Change them first.')
  })

  it('tells a taken name from a value in use', () => {
    expect(refuse(409, { error: 'the name or value is already taken' })).toBe('That name is already taken.')
  })

  it('points at the line of a CSV file that is wrong', () => {
    expect(refuse(422, { error: 'the value "rock" is in the file twice', line: 4 })).toBe(
      'Line 4 of the file: the value "rock" is in the file twice',
    )
  })

  it('names unknown tags', () => {
    expect(refuse(422, { tags: ['a', 'b'] })).toBe('Unknown tags: a, b')
  })

  it.each([
    [403, 'Only administrators can change lists and tags.'],
    [404, 'It is no longer there. Reload and try again.'],
    [413, 'The file is too large: at most 5,000 rows and 1 MB.'],
    [415, 'Choose a CSV file.'],
    [422, 'Something in the form is not right. Check it and try again.'],
    [502, 'We could not reach Resotone. Try again in a moment.'],
    [503, 'We could not reach Resotone. Try again in a moment.'],
    [500, 'Something went wrong. Try again.'],
  ])('words %i for a person', (status, text) => {
    expect(refuse(status)).toBe(text)
  })

  it('reads `status` as well as `statusCode`, and survives no error at all', () => {
    expect(taxonomyRefusal(en, { status: 403 })).toBe('Only administrators can change lists and tags.')
    expect(taxonomyRefusal(en, undefined)).toBe('Something went wrong. Try again.')
  })
})

describe('listsClient', () => {
  it('reads the lists', async () => {
    const f = fakeRequest({ lists: [{ name: 'genres' }] })
    expect(await listsClient(f.request).lists()).toEqual([{ name: 'genres' }])
    expect(f.calls[0]!.path).toBe('/api/v1/lists')
  })

  it('creates, renames and deletes a list', async () => {
    const f = fakeRequest({})
    const c = listsClient(f.request)
    await c.create('genres', 'Genres')
    await c.rename('genres', { label: 'Music genres' })
    await c.remove('genres')
    expect(f.calls.map((x) => [x.opts.method, x.path, x.opts.body])).toEqual([
      ['POST', '/api/v1/lists', { name: 'genres', label: 'Genres' }],
      ['PATCH', '/api/v1/lists/genres', { label: 'Music genres' }],
      ['DELETE', '/api/v1/lists/genres', undefined],
    ])
  })

  it('asks for a page of entries with a search', async () => {
    const f = fakeRequest({ entries: [], total: 0 })
    const c = listsClient(f.request)
    await c.entries('genres')
    await c.entries('genres', { search: 'r&b', offset: 100, limit: 50 })
    expect(f.calls.map((x) => x.path)).toEqual([
      '/api/v1/lists/genres/entries?limit=100',
      '/api/v1/lists/genres/entries?search=r%26b&limit=50&offset=100',
    ])
  })

  it('reads what uses a list', async () => {
    const f = fakeRequest({ fields: [{ component: 'c', field: 'f' }] })
    expect(await listsClient(f.request).usage('genres')).toEqual([{ component: 'c', field: 'f' }])
    expect(f.calls[0]!.path).toBe('/api/v1/lists/genres/usage')
  })

  it('adds, changes, moves and deletes entries, escaping the value', async () => {
    const f = fakeRequest({ entries: [{ value: 'r/b' }] })
    const c = listsClient(f.request)
    expect(await c.addEntries('genres', [{ value: 'r/b', names: {} }])).toEqual([{ value: 'r/b' }])
    await c.updateEntry('genres', 'r/b', { names: { da: 'R&B' } })
    await c.moveEntry('genres', 'r/b', 1)
    await c.removeEntry('genres', 'r/b')
    expect(f.calls.map((x) => [x.opts.method, x.path, x.opts.body])).toEqual([
      ['POST', '/api/v1/lists/genres/entries', { entries: [{ value: 'r/b', names: {} }] }],
      ['PATCH', '/api/v1/lists/genres/entries/r%2Fb', { names: { da: 'R&B' } }],
      ['POST', '/api/v1/lists/genres/entries/r%2Fb/move', { position: 1 }],
      ['DELETE', '/api/v1/lists/genres/entries/r%2Fb', undefined],
    ])
  })

  it('sends a CSV file as the multipart field the API reads', async () => {
    const f = fakeRequest({ added: 2, updated: 1 })
    const res = await listsClient(f.request).importCSV('genres', new Blob([`value\n${metal.name}\n`]))
    expect(res).toEqual({ added: 2, updated: 1 })
    const body = f.calls[0]!.opts.body as FormData
    expect(f.calls[0]!.path).toBe('/api/v1/lists/genres/import')
    expect(body.get('file')).toBeInstanceOf(Blob)
  })

  it('exports as a file, with the languages asked for', async () => {
    const f = fakeRequest(new Blob())
    const c = listsClient(f.request)
    await c.exportCSV('genres')
    await c.exportCSV('genres', ['da', 'en'])
    expect(f.calls.map((x) => [x.path, x.opts.responseType])).toEqual([
      ['/api/v1/lists/genres/export', 'blob'],
      ['/api/v1/lists/genres/export?languages=da%2Cen', 'blob'],
    ])
  })
})

describe('tags', () => {
  const tags = [
    { id: '1', name: metal.name, label: metal.label, documents: 2, files: 1, createdAt: '', updatedAt: '' },
    { id: '2', name: pop.name, label: pop.label, documents: 0, files: 0, createdAt: '', updatedAt: '' },
  ]

  it('filters by name or label, case ignored', () => {
    expect(filterTags(tags, '').map((t) => t.name)).toEqual([metal.name, pop.name])
    expect(filterTags(tags, ` ${metal.label.split(' ')[1]!.toUpperCase()} `).map((t) => t.name)).toEqual([metal.name])
    expect(filterTags(tags, pop.name.slice(0, 3)).map((t) => t.name)).toEqual([pop.name])
    expect(filterTags(tags, 'nothing')).toEqual([])
  })

  it('reads, creates, renames and deletes, answering the documents touched', async () => {
    const f = fakeRequest({ tags, removedFrom: 2 })
    const c = tagsClient(f.request)
    expect(await c.tags()).toEqual(tags)
    await c.create(metal.name, metal.label)
    await c.rename(metal.name, { name: `${metal.name}-2027` })
    // A name with a space (never valid, but encoded all the same).
    expect(await c.remove(`${metal.name} 2027`)).toBe(2)
    expect(f.calls.map((x) => [x.opts.method, x.path, x.opts.body])).toEqual([
      [undefined, '/api/v1/tags', undefined],
      ['POST', '/api/v1/tags', { name: metal.name, label: metal.label }],
      ['PATCH', `/api/v1/tags/${metal.name}`, { name: `${metal.name}-2027` }],
      ['DELETE', `/api/v1/tags/${metal.name}%202027`, undefined],
    ])
  })
})
