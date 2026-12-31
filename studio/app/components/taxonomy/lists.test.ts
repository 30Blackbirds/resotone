// The Lists overlay with its dialogs (US-R250 to US-R258), over a small API
// that keeps the values in order, places counted from 0 as the real one does.
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { downloadBlob } from '@grundtone/utils'
import type { EntryUse, FieldRef, ImportCheck, List, ListEntry } from '~/composables/useLists'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { tag, venue } from '../../../test/fake'

vi.mock('@grundtone/utils', async (real) => ({ ...(await real<typeof import('@grundtone/utils')>()), downloadBlob: vi.fn(() => true) }))

const toast = { success: vi.fn(), error: vi.fn() }
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))

stubNuxt()
const list: List = { id: 'l1', name: 'genres', label: 'Genres', entries: 0, createdAt: '', updatedAt: '' }
const other: List = { ...list, id: 'l2', name: 'venues', label: 'Venues' }
const genre = (i: number) => tag(i).toLowerCase().replaceAll(/\W+/g, '-')
let values: ListEntry[] = []
let lists: List[] = []
let fields: FieldRef[] = []
let use: EntryUse
const nobody: EntryUse = { documents: 0, live: 0, fields: [], defaults: [], confirm: '' }
const refusal = (data: object, statusCode = 409) => Object.assign(new Error('refused'), { statusCode, data })
const place = () => values.map((e, position) => ({ ...e, position }))

const api = {
  lists: vi.fn(async () => lists.map((l) => ({ ...l, entries: l.id === 'l1' ? values.length : 0 }))),
  create: vi.fn(async (name: string, label: string) => {
    const made = { ...list, id: 'new', name, label }
    lists.push(made)
    return made
  }),
  rename: vi.fn(async (_l: string, c: Partial<List>) => ({ ...list, ...c })),
  remove: vi.fn(async (_l: string) => {}),
  usage: vi.fn(async (_l: string) => fields),
  entries: vi.fn(async (_l: string, q: { search?: string; offset?: number }) => {
    const found = place().filter((e) => e.value.includes(q.search ?? ''))
    return { entries: found.slice(q.offset ?? 0, (q.offset ?? 0) + 100), total: found.length }
  }),
  entryUse: vi.fn(async () => use),
  addEntries: vi.fn(async (_l: string, e: Pick<ListEntry, 'value' | 'names'>[]) => void values.push(...(e as ListEntry[]))),
  updateEntry: vi.fn(async (_l: string, _v: string, _c: object) => ({})),
  moveEntry: vi.fn(async (_l: string, v: string, to: number) => {
    const from = values.findIndex((e) => e.value === v)
    values.splice(to, 0, ...values.splice(from, 1))
  }),
  removeEntry: vi.fn(async (_l: string, v: string, _confirm: string) => {
    values = values.filter((e) => e.value !== v)
  }),
  checkCSV: vi.fn(async (_l: string, _f: File): Promise<ImportCheck> => check),
  importCSV: vi.fn(async (_l: string, _f: File, _confirm: string) => ({ added: check.added, updated: check.updated, unchanged: check.unchanged })),
  exportCSV: vi.fn(async (_l: string) => new Blob(['value'])),
}
let check: ImportCheck
vi.mock('~/composables/useLists', async (real) => ({ ...(await real<object>()), useLists: () => api }))
const languages = ref(['da', 'en'])
vi.mock('~/composables/useContentLanguages', () => ({ useContentLanguages: () => ({ languages, main: ref('en'), load: async () => {} }) }))
const openSection = vi.fn()
vi.stubGlobal('useShell', () => ({ openSection }))

const ListsOverlay = (await import('./ListsOverlay.vue')).default

async function show(props: Record<string, unknown> = {}) {
  const w = mount(ListsOverlay, { props: { heading: false, ...props }, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
  return w
}
type Shown = Awaited<ReturnType<typeof show>>
const buttons = (root: ParentNode, name: string) => [...root.querySelectorAll<HTMLButtonElement>('button')].filter((b) => (b.getAttribute('aria-label') ?? b.textContent!.trim()) === name)
const dialog = () => [...document.querySelectorAll<HTMLElement>('[role=dialog], [role=alertdialog]')].at(-1)!
const words = (el: Element = dialog()) => el.textContent!.replaceAll(/\s+/g, ' ')
async function press(name: string, root: ParentNode = document) {
  buttons(root, name)[0]!.click()
  await flushPromises()
}
async function write(name: string, value: string) {
  const el = dialog().querySelector<HTMLInputElement>(`input[name="${name}"]`)!
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}
const items = () => [...document.querySelectorAll<HTMLElement>('[role=menuitem]')]
const item = (label: string) => items().find((x) => x.textContent!.includes(label))!
const menu = (name: string) => press(`Actions for ${name}`)
async function pick(name: string, label: string) {
  await menu(name)
  item(label).click()
  await flushPromises()
}
const order = (w: Shown) => w.findAll('tbody tr').map((r) => r.get('code').text())

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  vi.clearAllMocks()
  lists = [list, other]
  values = [0, 1, 2].map((i): ListEntry => ({ value: genre(i), names: i === 2 ? { da: tag(i), sv: 'x' } : { da: tag(i), en: `${tag(i)} (en)` }, position: 0 }))
  fields = [
    { component: 'release', field: 'genre' },
    { component: 'release', field: 'tracks.mood', label: 'Feeling' },
  ]
  use = nobody
  languages.value = ['da', 'en']
})
afterEach(() => vi.useRealTimers())

describe('browsing (US-R250, US-R258)', () => {
  it('US-R250 AC-2: lists the lists by label with how many values each has, and opens another', async () => {
    const w = await show()
    const rows = () => w.findAll('.lo__item').map((x) => x.text().replaceAll(/\s+/g, ' '))
    expect(rows()).toEqual(['Genres 3', 'Venues 0'])
    await w.findAll('.lo__item')[1]!.trigger('click')
    await flushPromises()
    expect(w.get('.lo__item--on').text()).toContain(other.label)
    expect(api.entries).toHaveBeenLastCalledWith(other.name, expect.anything())
    w.unmount()
  })

  it('opens the list it was given, or the first when that one is gone (US-R343 AC-2)', async () => {
    for (const [first, label] of [[other.name, other.label], ['gone', list.label]] as const) {
      const w = await show({ first })
      expect(w.get('.lo__item--on').text()).toContain(label)
      w.unmount()
    }
  })

  it('US-R250 AC-4: has the button for a new value under the table, for those who may use it', async () => {
    const w = await show()
    expect(buttons(document, 'Add value')).toHaveLength(1)
    expect(w.get('table').element.compareDocumentPosition(buttons(document, 'Add value')[0]!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    w.unmount()
    const reader = await show({ canEdit: false })
    expect(buttons(document, 'Add value')).toHaveLength(0)
    expect(reader.find('table').exists()).toBe(true)
    reader.unmount()
  })

  it('US-R250 AC-3: has a column for each language of the project, and says where a name is missing', async () => {
    const w = await show()
    expect(w.get('h3.lo__title').text()).toBe(list.label)
    expect(w.get('h3.lo__title + code').text()).toBe(list.name)
    expect(w.findAll('thead th').map((x) => x.text())).toEqual(['Value', 'Name (da)', 'Name (en)', 'Actions'])
    expect(w.findAll('tbody tr')[2]!.findAll('td').slice(1, 3).map((x) => x.text())).toEqual([tag(2), 'No name'])
    // A name in a language the project does not have is not shown.
    expect(w.text()).not.toContain('Name (sv)')
    w.unmount()
  })

  it('US-R258 AC-1, AC-2: has a line for each field that uses the list, with a link to it', async () => {
    const w = await show()
    expect(w.findAll('.lo__used li').map((x) => x.text().replaceAll(/\s+/g, ' '))).toEqual(['release.genre Release, Genre', 'release.tracks.mood Release, Feeling'])
    await press('release.tracks.mood')
    expect(openSection).toHaveBeenCalledWith('components', { tab: 'release', field: 'tracks' })
    w.unmount()
  })

  it('US-R258 AC-3: says when no field uses it', async () => {
    fields = []
    const w = await show()
    expect(w.get('.lo__used').text()).toBe('No field uses this list yet.')
    w.unmount()
  })

  it('US-R250 AC-5: has the button in the middle while there are no lists, for those who may use it', async () => {
    lists = []
    const w = await show()
    expect(w.get('.gt-empty-state').text()).toContain('New list')
    expect(buttons(document, 'New list')).toHaveLength(1)
    w.unmount()
    const reader = await show({ canEdit: false })
    expect(buttons(document, 'New list')).toHaveLength(0)
    reader.unmount()
  })

  it('US-R250 AC-6: pages through a long list', async () => {
    values = Array.from({ length: 250 }, (_, i) => ({ value: `${genre(0)}-${i}`, names: {}, position: i }))
    const w = await show()
    const nav = w.get('.gt-pagination')
    expect(nav.get('.gt-pagination__range').text()).toBe('1–100 of 250')
    await nav.findAll('button').at(-1)!.trigger('click')
    await flushPromises()
    expect(api.entries).toHaveBeenLastCalledWith('genres', { search: '', offset: 100 })
    expect(w.get('.gt-pagination__range').text()).toBe('101–200 of 250')
    w.unmount()
  })

  it('US-R250 AC-6: searches after a pause, from the first page, and keeps the newest answer', async () => {
    const w = await show()
    vi.useFakeTimers()
    const calls = api.entries.mock.calls.length
    let slow = (_: { entries: ListEntry[]; total: number }) => {}
    api.entries.mockImplementationOnce(() => new Promise((done) => (slow = done)))
    const box = w.get('input[type=search]')
    await box.setValue('a')
    expect(api.entries).toHaveBeenCalledTimes(calls)
    await vi.advanceTimersByTimeAsync(250)
    expect(api.entries).toHaveBeenLastCalledWith('genres', { search: 'a', offset: 0 })
    await box.setValue(genre(2))
    await vi.advanceTimersByTimeAsync(250)
    slow({ entries: [place()[1]!], total: 1 })
    await vi.advanceTimersByTimeAsync(0)
    expect(order(w)).toEqual([genre(2)])
    w.unmount()
  })
})

describe('the list itself (US-R251, US-R252)', () => {
  it('US-R251 AC-1, AC-2: creates a list under the name its label gives, and opens it', async () => {
    const w = await show()
    await press('New list')
    await write('label', 'Tour venues')
    expect(dialog().querySelector<HTMLInputElement>('input[name=name]')!.value).toBe('tour_venues')
    await press('Cancel', dialog())
    expect(api.create).not.toHaveBeenCalled()
    await press('New list')
    expect(dialog().querySelector<HTMLInputElement>('input[name=label]')!.value).toBe('')
    await write('label', 'Tour venues')
    await press('Save', dialog())
    expect(api.create).toHaveBeenCalledWith('tour_venues', 'Tour venues')
    expect(w.get('.lo__item--on').text()).toContain('Tour venues')
    w.unmount()
  })

  it('US-R251 AC-4: calls a list without a label by its technical name, which it must have', async () => {
    const w = await show()
    await press('New list')
    await press('Save', dialog())
    expect(words(dialog().querySelector('[role=alert]')!)).toContain('Give the list a technical name.')
    await write('name', 'stages')
    await press('Save', dialog())
    expect(api.create).toHaveBeenCalledWith('stages', 'stages')
    w.unmount()
  })

  it('US-R252 AC-1: says that the fields follow another technical name, and that a site may have to', async () => {
    const w = await show()
    await pick('Genres', 'Rename')
    await write('label', 'Music genres')
    expect(words()).not.toContain('follow')
    await write('name', 'music_genres')
    expect(words()).toContain('2 fields follow: release.genre and release.tracks.mood. No document changes.')
    expect(words()).toContain("The list is called music_genres in the content model. If a site's code looks for genres there, change the code as well.")
    await press('Save', dialog())
    expect(api.rename).toHaveBeenCalledWith('genres', { label: 'Music genres', name: 'music_genres' })
    w.unmount()
  })

  it('US-R252 AC-1: shows why a name was refused, and keeps what was typed', async () => {
    api.rename.mockRejectedValueOnce(refusal({ error: 'the name or value is already taken' }))
    const w = await show()
    await pick('Genres', 'Rename')
    await write('name', 'venues')
    await press('Save', dialog())
    expect(words(dialog().querySelector('[role=alert]')!)).toContain('That name is already taken.')
    expect(dialog().querySelector<HTMLInputElement>('input[name=name]')!.value).toBe('venues')
    w.unmount()
  })

  it('US-R252 AC-2: deletes a list after asking, and says which fields stop it', async () => {
    const w = await show()
    await pick('Genres', 'Delete')
    api.remove.mockRejectedValueOnce(refusal({ code: 'list_in_use', fields }))
    await press('Delete', dialog())
    expect(toast.error).toHaveBeenCalledWith('The list is used by release.genre and release.tracks.mood. Take it off there first.')
    lists = [other]
    await pick('Genres', 'Delete')
    await press('Delete', dialog())
    expect(api.remove).toHaveBeenCalledTimes(2)
    expect(w.get('.lo__item--on').text()).toContain('Venues')
    w.unmount()
  })
})

describe('its values (US-R253, US-R254)', () => {
  it('US-R253 AC-1: adds a value with a name for each language', async () => {
    const w = await show()
    await press('Add value')
    await write('value', ` ${genre(5)} `)
    await write('name-da', tag(5))
    await press('Save', dialog())
    expect(api.addEntries).toHaveBeenCalledWith('genres', [{ value: genre(5), names: { da: tag(5) } }])
    expect(order(w)).toContain(genre(5))
    w.unmount()
  })

  it('US-R253 AC-7: locks a value that documents use, and keeps the names it does not show', async () => {
    use = { ...nobody, documents: 6, live: 4, confirm: 'c' }
    const w = await show()
    await pick(genre(2), 'Edit')
    expect(dialog().querySelector('input[name=value]')).toBeNull()
    expect(words()).toContain('6 documents use this value, so it cannot be changed. The names can.')
    expect(words()).toContain('Is the value itself wrong? Add the right one, choose it in the documents, and delete this one.')
    expect(words()).not.toContain('Add a language')
    await write('name-en', tag(6))
    await press('Save', dialog())
    expect(api.updateEntry).toHaveBeenCalledWith('genres', genre(2), { names: { da: tag(2), en: tag(6), sv: 'x' } })
    w.unmount()
  })

  it('US-R253 AC-7: locks a value that is only a default, and says of which field', async () => {
    use = { ...nobody, defaults: [{ component: 'release', field: 'genre' }], confirm: 'd' }
    const w = await show()
    await pick(genre(2), 'Edit')
    expect(dialog().querySelector('input[name=value]')).toBeNull()
    expect(words()).toContain('It is the default value of release.genre, so it cannot be changed. The names can.')
    expect(words()).toContain('Add the right one, make it the default, and delete this one.')
    w.unmount()
  })

  it('US-R253 AC-7: changes a value that no document uses', async () => {
    const w = await show()
    await pick(genre(0), 'Edit')
    expect(words()).toContain('No document uses it yet, so it can still be changed.')
    await write('value', genre(7))
    await write('name-en', ' ')
    await press('Save', dialog())
    expect(api.updateEntry).toHaveBeenCalledWith('genres', genre(0), { names: { da: tag(0) }, value: genre(7) })
    w.unmount()
  })

  it('US-R254 AC-1, AC-2: moves a value up, down, to the top and to the end', async () => {
    const [a, b, c] = [genre(0), genre(1), genre(2)]
    const w = await show()
    await pick(b!, 'Move up')
    expect(order(w)).toEqual([b, a, c])
    await pick(b!, 'Move down')
    expect(order(w)).toEqual([a, b, c])
    await pick(c!, 'Move to top')
    expect(order(w)).toEqual([c, a, b])
    await pick(c!, 'Move to end')
    expect(order(w)).toEqual([a, b, c])
    w.unmount()
  })

  it('US-R254 AC-1: does not offer the first a way up, nor the last a way down, and says why', async () => {
    const off = () => items().filter((x) => x.getAttribute('aria-disabled') === 'true' || (x as HTMLButtonElement).disabled).map((x) => words(x).trim())
    const w = await show()
    await menu(genre(0))
    expect(off()).toEqual([expect.stringMatching(/^Move to top ?Already first/), expect.stringMatching(/^Move up ?Already first/)])
    await menu(genre(0))
    await menu(genre(1))
    expect(off()).toEqual([])
    await menu(genre(1))
    await menu(genre(2))
    expect(off()).toEqual([expect.stringMatching(/^Move down ?Already last/), expect.stringMatching(/^Move to end ?Already last/)])
    w.unmount()
  })

  it('US-R254 AC-4: the menu of a row is worked with the keyboard, and gives the focus back', async () => {
    const w = await show()
    const key = async (name: string) => {
      document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true }))
      await flushPromises()
    }
    await menu(genre(1))
    const row = document.activeElement!
    expect(words(row)).toContain('Edit')
    await key('ArrowDown')
    expect(words(document.activeElement!)).toContain('Move to top')
    await key('End')
    expect(words(document.activeElement!)).toContain('Delete')
    await key('Escape')
    expect(items()).toEqual([])
    expect(document.activeElement!.getAttribute('aria-label')).toBe(`Actions for ${genre(1)}`)
    w.unmount()
  })

  it('US-R254 AC-3: deletes a value that nothing uses after one question', async () => {
    const w = await show()
    await pick(genre(1), 'Delete')
    expect(words()).toContain(`No document uses ${genre(1)} (${tag(1)} (en)).`)
    expect(words()).toContain('After this, editors cannot choose it in release.genre and release.tracks.mood.')
    await press('Cancel', dialog())
    expect(api.removeEntry).not.toHaveBeenCalled()
    await pick(genre(1), 'Delete')
    await press('Delete the value', dialog())
    expect(api.removeEntry).toHaveBeenCalledWith('genres', genre(1), '')
    expect(order(w)).toEqual([genre(0), genre(2)])
    w.unmount()
  })
})

describe('a value that documents use (US-R255)', () => {
  beforeEach(() => {
    use = { documents: 6, live: 4, fields, defaults: [fields[0]!], confirm: 'first' }
  })

  it('AC-1, AC-4: says how many use it, where, what becomes of them, and that it is a default', async () => {
    const w = await show()
    await pick(genre(0), 'Delete')
    const said = words()
    expect(said).toContain(`Delete the value ${genre(0)}?`)
    expect(said).toMatch(new RegExp(`6 ?documents use ${genre(0)}`))
    expect(said).toContain('4 of them are live')
    expect(said).toContain('They use it in release.genre and release.tracks.mood.')
    expect(said).toContain('The value stays in those documents, and live pages stay up as they are.')
    expect(said).toContain('They cannot be published again until an editor picks another value in each.')
    expect(said).toContain(`${genre(0)} is also the default value of release.genre. Choose another default there.`)
    await press('Delete the value', dialog())
    expect(api.removeEntry).toHaveBeenCalledWith('genres', genre(0), 'first')
    w.unmount()
  })

  it('AC-1: asks again when other documents use it by then, and deletes nothing', async () => {
    api.removeEntry.mockRejectedValueOnce(refusal({ code: 'value_in_use', use: { ...use, documents: 7, live: 5, confirm: 'second' } }))
    const w = await show()
    await pick(genre(0), 'Delete')
    await press('Delete the value', dialog())
    expect(words()).toContain('A document was saved in the meantime')
    expect(words()).toMatch(/7 ?documents use/)
    expect(order(w)).toContain(genre(0))
    await press('Delete the value', dialog())
    expect(api.removeEntry).toHaveBeenLastCalledWith('genres', genre(0), 'second')
    expect(order(w)).not.toContain(genre(0))
    w.unmount()
  })

  it('AC-1: a value that is only a default is not deleted unseen', async () => {
    use = { ...nobody, defaults: [fields[0]!], confirm: 'd' }
    const w = await show()
    await pick(genre(0), 'Delete')
    expect(words()).toContain('No document uses')
    expect(words()).toContain('is also the default value of release.genre')
    await press('Delete the value', dialog())
    expect(api.removeEntry).toHaveBeenCalledWith('genres', genre(0), 'd')
    w.unmount()
  })
})

describe('CSV (US-R256, US-R257)', () => {
  const file = new File(['value,da,en\n'], 'venues.csv', { type: 'text/csv' })
  /** The fixture has six venues; those after them are second halls. */
  const hall = (i: number) => (i < 6 ? venue(i).name : `${venue(i - 6).name} 2`)
  const slug = (i: number) => hall(i).toLowerCase().replaceAll(/\W+/g, '-')
  async function choose() {
    const input = dialog().querySelector<HTMLInputElement>('input[type=file]')!
    Object.defineProperty(input, 'files', { value: [file], configurable: true })
    input.dispatchEvent(new Event('change', { bubbles: true }))
    await flushPromises()
  }
  const cells = () => [...dialog().querySelectorAll('tbody tr')].map((r) => [...r.querySelectorAll('td')].map((c) => words(c).trim()))

  beforeEach(() => {
    const fresh = [2, 3, 4, 5, 6, 7, 8, 9].map((i) => ({ line: i + 1, status: 'new' as const, value: slug(i), names: { da: hall(i) } }))
    check = {
      added: 8,
      updated: 1,
      unchanged: 1,
      refused: 0,
      languages: ['da', 'en'],
      confirm: 'as shown',
      rows: [
        { line: 2, status: 'unchanged', value: slug(1), names: { da: hall(1) }, was: { da: hall(1) } },
        ...fresh,
        { line: 12, status: 'changed', value: slug(0), names: { da: hall(0) }, was: { da: tag(0), en: tag(1) } },
      ],
    }
  })

  it('US-R256 AC-1, AC-2: shows what the chosen file does, changes first, and imports exactly that', async () => {
    const w = await show()
    await press('Import CSV')
    await choose()
    expect(api.checkCSV).toHaveBeenCalledWith('genres', file)
    expect(words()).toContain('Import CSV into Genres')
    expect(words()).toMatch(/venues\.csv ?10 rows/)
    expect(words()).toMatch(/8 ?new values ?1 ?value gets another name ?1 ?is unchanged/)
    expect(words()).toContain('Nothing is saved yet. Import adds values and changes names. It never deletes a value.')
    expect(cells()[0]).toEqual(['12', 'Changed', slug(0), `${hall(0)} was ${tag(0)}`, `${tag(1)} empty in the file, the name stays`])
    expect(cells()[1]).toEqual(['3', 'New', slug(2), hall(2), 'No name'])
    expect(cells()).toHaveLength(7)
    expect(words()).toContain('Showing 7 of 9 rows that are new or changed')
    await press('Show 2 more')
    expect(cells()).toHaveLength(9)
    await press('Show the unchanged row')
    expect(cells().at(-1)).toEqual(['2', 'Unchanged', slug(1), hall(1), 'No name'])
    expect(api.importCSV).not.toHaveBeenCalled()
    await press('Import 9 rows')
    expect(api.importCSV).toHaveBeenCalledWith('genres', file, 'as shown')
    expect(toast.success).toHaveBeenCalledWith('8 added, 1 updated')
    w.unmount()
  })

  it('US-R256 AC-3: says what is wrong with each refused row, and imports nothing', async () => {
    const wrong = (line: number, value: string, code: string, more = {}) => ({ line, status: 'refused' as const, value, names: {}, problem: { code, ...more } })
    check = {
      ...check,
      refused: 6,
      confirm: '',
      rows: [
        ...check.rows,
        wrong(20, slug(0), 'duplicate', { line: 12 }),
        wrong(21, '', 'missing'),
        wrong(22, '..', 'dots'),
        wrong(23, slug(3), 'cells'),
        wrong(24, slug(4), 'name', { language: 'da' }),
        wrong(25, slug(5), 'value'),
      ],
    }
    const w = await show()
    await press('Import CSV')
    await choose()
    expect(words()).toMatch(/6 ?rows are refused ?10 ?rows are fine: 8 new, 1 changed and 1 unchanged/)
    expect(cells().map((c) => c.at(-1))).toEqual([
      'The value is also on line 12',
      'The value is missing',
      'A value cannot be . or ..',
      'The row has more or fewer cells than the first line',
      'The name in da is too long or holds characters that cannot be shown',
      'The value is too long or holds characters that cannot be shown',
    ])
    expect(cells()[1]![2]).toBe('Empty')
    expect(words()).toContain('Nothing can be imported while rows are refused. Correct them in the file, and choose it again.')
    expect(buttons(dialog(), 'Import')[0]!.disabled).toBe(true)
    await press('Choose another file')
    expect(dialog().querySelector('input[type=file]')).not.toBeNull()
    w.unmount()
  })

  it('US-R256 AC-3: says what is wrong with the file where it was chosen', async () => {
    api.checkCSV.mockRejectedValueOnce(refusal({ error: 'the column "value" is missing', line: 1 }, 422))
    const w = await show()
    await press('Import CSV')
    await choose()
    expect(words(dialog().querySelector('[role=alert]')!)).toContain('Line 1 of the file: the column "value" is missing')
    expect(dialog().querySelector('input[type=file]')).not.toBeNull()
    w.unmount()
  })

  it('US-R256 AC-2: shows what the file does now when the list was changed in between, and asks again', async () => {
    api.importCSV.mockRejectedValueOnce(refusal({ code: 'list_changed', check: { ...check, added: 7, confirm: 'as it is now', rows: check.rows.slice(2) } }))
    const w = await show()
    await press('Import CSV')
    await choose()
    await press('Import 9 rows')
    expect(words()).toContain('The list was changed in the meantime. This is what the file does now. Nothing is saved yet.')
    await press('Import 8 rows')
    expect(api.importCSV).toHaveBeenLastCalledWith('genres', file, 'as it is now')
    w.unmount()
  })

  it('US-R256 AC-2: has nothing to import when the list has it all', async () => {
    check = { ...check, added: 0, updated: 0, rows: check.rows.slice(0, 1) }
    const w = await show()
    await press('Import CSV')
    await choose()
    expect(words()).toContain('There is nothing to import')
    expect(buttons(dialog(), 'Import')[0]!.disabled).toBe(true)
    w.unmount()
  })

  it('US-R257 AC-1, AC-2: saves the export under the name of the list', async () => {
    const w = await show()
    await press('Export CSV')
    expect(downloadBlob).toHaveBeenCalledWith(expect.any(Blob), 'genres.csv')
    w.unmount()
  })
})
