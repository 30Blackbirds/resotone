// The Components screen (US-R200 to US-R243) against a small API in memory:
// what each control does to the draft, what a save sends, and what is asked
// before something is lost.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref, toValue } from 'vue'
import { plugins, readLanguages, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import type { ChoiceUse, TypePreview } from '~/composables/useComponents'
import type { FieldTypeInfo, ModelComponent } from '~/utils/components'

const { track, toast } = vi.hoisted(() => ({ track: vi.fn(), toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock('~/utils/telemetry', () => ({ track }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))

const follows: Record<string, string[]> = { string: ['text', 'richtext', 'number'], text: ['string', 'richtext', 'number'] }
const type = (t: string, translatable = false, offered = true) => ({ type: t, label: t, translatable, translatedByDefault: translatable, offered, defaultable: true, convertsTo: follows[t] ?? [] }) as unknown as FieldTypeInfo
const fieldTypes = [
  type('string', true), type('text', true), type('richtext', true), type('number'), type('boolean'), type('date'), type('asset'), type('enum'),
  type('link'), type('reference'), type('blocks'), type('component'), type('mediaEmbed'), type('url', false, false),
]
const comp = (name: string, kind: ModelComponent['kind'], fields: ModelComponent['fields'], used: string[] = [], documents = 0) =>
  ({ id: `id-${name}`, name, kind, fields, version: 1, createdAt: '', updatedAt: '', usage: { fields: used, documents, unused: !used.length && !documents } }) as unknown as ModelComponent

const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v))
let store: ModelComponent[]
/** What a change does to the values of a field, by its name. */
let reports: Record<string, TypePreview> = {}
let requireAlt = false
let locales: string[] = []
const find = (id: string) => store.find((c) => c.id === id)!
const refused = (status: number, data: object) => Object.assign(new Error('refused'), { status, statusCode: status, data })
/** The stored component, refused when it changed since `version` was read. */
function at(c: Pick<ModelComponent, 'id' | 'version'>) {
  const s = find(c.id)
  if (s.version !== c.version) throw refused(409, { error: 'the component changed since you read it' })
  return s
}
const api = {
  list: vi.fn(async () => copy(store)),
  fieldTypes: vi.fn(async () => fieldTypes),
  create: vi.fn(async (name: string, kind: ModelComponent['kind']) => {
    const c = comp(name, kind, [])
    store.push(c)
    return copy(c)
  }),
  rename: vi.fn(async (c: ModelComponent, name: string) => Object.assign(find(c.id), { name })),
  save: vi.fn(async (c: ModelComponent, fields: ModelComponent['fields']) => {
    const s = at(c)
    s.fields = [...fields.map(({ renamedFrom: _r, confirmDropped: _d, confirmFilled: _f, confirmRemoved: _c, ...f }: any) => f), ...s.fields.filter((f) => f.removed)]
    s.version++
    return copy(s)
  }),
  remove: vi.fn(async (id: string) => void (store = store.filter((c) => c.id !== id))),
  removeField: vi.fn(async (c: ModelComponent, name: string) => {
    const s = at(c)
    s.fields.find((f) => f.name === name)!.removed = true
    s.version++
    return { component: copy(s), documentsWithValues: 2 }
  }),
  restoreField: vi.fn(async (c: ModelComponent, name: string) => {
    const s = at(c)
    delete s.fields.find((f) => f.name === name)!.removed
    s.version++
    return copy(s)
  }),
  choicesInUse: vi.fn(async (): Promise<ChoiceUse[]> => []),
  previewType: vi.fn(async (_id: string, name: string, _to: object, _offset = 0): Promise<TypePreview> => reports[name] ?? { values: 0, convert: 0, lost: 0, live: 0 }),
}
vi.mock('~/composables/useComponents', () => ({ useComponents: () => api }))
/** The answer about the list "genres"; a test may make the list a long one. */
let genres = (_search?: string) => ({ entries: [{ value: 'rock', names: {} }], total: 1 })
vi.mock('~/composables/useLists', async (real) => ({
  ...(await real<object>()),
  useLists: () => ({ lists: async () => [{ id: 'l1', name: 'genres', label: 'Genres' }], entries: async (_list: string, q: { search?: string }) => genres(q.search) }),
}))

stubNuxt()
const role = ref<string | null>('admin')
vi.stubGlobal('useWorkspace', () => ({ role, project: ref({ id: 'p1' }), projectOpen: ref(true) }))
vi.stubGlobal('useResonans', () => ({ listAssets: async () => ({ rules: { requireAlt } }), timeZone: async () => '', languages: async () => readLanguages(locales) }))
vi.stubGlobal('toValue', toValue)
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
const { useShell } = await stubShell()
const ComponentsSection = (await import('./ComponentsSection.vue')).default

let w: VueWrapper
async function open(tab?: string) {
  if (tab) route.query = { tab }
  w = mount(ComponentsSection, { global: { plugins: [plugins], stubs: { transition: true } }, attachTo: document.body })
  await flushPromises()
  return w
}

// What is on screen, dialogs included, found the way a person finds it.
const all = (sel: string) => [...document.body.querySelectorAll<HTMLElement>(sel)]
const nameOf = (el: HTMLElement) => (el.getAttribute('aria-label') ?? el.textContent ?? '').replace(/\s+/g, ' ').trim()
const button = (name: string, within = 'body') => all(`${within} button`).find((b) => nameOf(b) === name)
async function press(name: string, within?: string) {
  const b = button(name, within)
  if (!b) throw new Error(`no button "${name}"; there are: ${all('button').map(nameOf).join(' | ')}`)
  b.click()
  await flushPromises()
}
const input = (name: string) => document.body.querySelector<HTMLInputElement & HTMLSelectElement>(`input[name="${name}"], textarea[name="${name}"], select[name="${name}"]`)
async function type_(name: string, value: string) {
  const el = input(name)!
  el.value = value
  el.dispatchEvent(new Event('input'))
  el.dispatchEvent(new Event('change'))
  await flushPromises()
}
async function tick(name: string) {
  input(name)!.click()
  await flushPromises()
}
const fields = () => all('.fl__name').map((x) => x.textContent)
const pick = (name: string) => {
  all('.fl__open').find((b) => b.textContent!.trim().startsWith(name))!.click()
  return flushPromises()
}
const tab = (name: string) => {
  all('[role="tab"]').find((b) => b.textContent!.trim() === name)!.click()
  return flushPromises()
}
const sent = (): any[] => api.save.mock.calls.at(-1)![1]
const page = () => document.body.textContent!.replace(/\s+/g, ' ')

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  vi.clearAllMocks()
  role.value = 'admin'
  reports = {}
  requireAlt = false
  locales = []
  store = [
    comp('page', 'content_type', [{ name: 'body', type: 'blocks', allow: ['hero'] }], [], 4),
    comp('hero', 'nestable', [
      { name: 'heading', type: 'string', maxLength: 80, required: true },
      { name: 'cover_image', type: 'asset' },
      { name: 'caption', type: 'text', i18n: true },
      { name: 'old', type: 'string', removed: true },
    ], ['page.body'], 3),
    comp('quote', 'nestable', [{ name: 'words', type: 'text' }]),
    comp('site', 'global', [{ name: 'footer', type: 'string' }], [], 1),
  ]
})
afterEach(() => w.unmount())

describe('the list', () => {
  it('groups the components by kind, leaves out a kind with none, and opens the one in the address', async () => {
    await open('hero')
    expect(all('.cs__kind').map((x) => x.textContent)).toEqual(['Content type', 'Global', 'Nestable'])
    expect(document.querySelector('.cs__title')!.textContent).toBe('hero')
    expect(page()).toContain('In 3 documents')
  })

  it('marks what nothing uses and can show only that, without changing anything (US-R207)', async () => {
    await open()
    const marks = () => all('.cs__item').filter((x) => x.textContent!.includes('Unused')).map((x) => x.querySelector('.cs__name')!.textContent)
    expect(marks()).toEqual(['quote'])
    await tick('only-unused')
    expect(all('.cs__item .cs__name').map((x) => x.textContent)).toEqual(['quote'])
    expect(track).toHaveBeenCalledWith('components.unused_listed', { components: 1 })
    expect(api.save).not.toHaveBeenCalled()
    expect(api.remove).not.toHaveBeenCalled()
  })

  it('opens where a component is used, with that field selected (US-R206)', async () => {
    await open('hero')
    await press('page.body')
    expect(document.querySelector('.cs__title')!.textContent).toBe('page')
    expect(route.query.tab).toBe('page')
    expect(document.querySelector('.fs__name')!.textContent).toBe('body')
  })

  it('opens at a field that is in the address, as Lists links to it (US-R258 AC-2)', async () => {
    route.query = { tab: 'hero', field: 'cover_image' }
    await open()
    expect(document.querySelector('.fs__name')!.textContent).toBe('cover_image')
    await press('page.body')
    expect(route.query).toMatchObject({ tab: 'page' })
    expect(route.query.field).toBeUndefined()
  })

  it('US-R255: says that a default is no longer in the list, and offers the values that are', async () => {
    store[2]!.fields = [{ name: 'genre', type: 'enum', list: 'genres', default: 'jazz' }]
    await open('quote')
    await tab('Rules')
    expect(page()).toContain('jazz is no longer in the list, so new documents get no default. Choose another.')
    expect([...input('field-default')!.options].map((o) => o.text)).toEqual(['None', 'rock', 'jazz (no longer a choice)'])
    await type_('field-default', 'rock')
    expect(page()).not.toContain('no longer in the list')
  })

  describe('the default from a list with more than 500 values', () => {
    const box = () => all('[role="combobox"]').find((x) => document.querySelector(`label[for="${x.id}"]`)?.textContent === 'Default value') as HTMLInputElement
    const notes = () => box().getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)!.textContent!.trim())
    const short = genres
    beforeEach(() => {
      genres = (search = '') => (search && !'rock'.includes(search) ? { entries: [], total: 0 } : { entries: [{ value: 'rock', names: {} }], total: search ? 1 : 501 })
    })
    afterEach(() => void (genres = short))
    async function openWith(value?: string) {
      store[2]!.fields = [{ name: 'genre', type: 'enum', list: 'genres', default: value }]
      await open('quote')
      await tab('Rules')
    }

    it('is searched for, and can be taken away', async () => {
      await openWith()
      expect(notes()).toEqual(['Filled in on new documents'])
      box().focus()
      await flushPromises()
      document.querySelector('[role="option"]')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
      await flushPromises()
      expect(box().value).toBe('rock')
      await press('Remove rock')
      expect(box().value).toBe('')
    })

    it('US-R255: says once that it is no longer in the list', async () => {
      await openWith('jazz')
      expect(box().value).toBe('jazz')
      expect(box().getAttribute('aria-invalid')).toBe('true')
      expect(notes()).toEqual(['Filled in on new documents', 'jazz is no longer in the list, so new documents get no default. Choose another.'])
    })

    it('is off for one who may not change it', async () => {
      role.value = 'editor'
      await openWith('rock')
      expect(box().disabled).toBe(true)
      expect(button('Remove rock')).toBeUndefined()
    })
  })

  it('US-R200 AC-4: says that the order is what editors see, and where a global component is edited', async () => {
    const order = 'Drag to change the order editors see. A change takes effect at once, with no new release'
    const global = 'A global component is edited in Global settings, not as a page'
    await open('hero')
    expect(page()).toContain(order)
    expect(page()).not.toContain(global)
    w.unmount()
    await open('site')
    expect(page()).toContain(order)
    expect(page()).toContain(global)
  })

  it('US-R206 AC-3: says that a component is used nowhere', async () => {
    await open('quote')
    expect(document.querySelector('.cs__used')!.textContent).toContain('Not used')
    w.unmount()
    await open('hero')
    expect(document.querySelector('.cs__used')!.textContent).not.toContain('Not used')
  })

  it('says when there is none, and offers the first (US-R201)', async () => {
    store = []
    await open()
    expect(page()).toContain('No components yet')
    await press('New component')
    expect(document.querySelector('[role="dialog"]')).not.toBeNull()
  })

  it('can only be read below Admin (US-R201)', async () => {
    role.value = 'developer'
    await open('hero')
    for (const b of ['New component', 'Save', 'Rename', 'Delete', 'Add field', 'Duplicate', 'Delete field']) expect(button(b), b).toBeUndefined()
    expect(all('.gt-sortable-list__handle:not(:disabled)')).toEqual([])
    expect(all('.fl [aria-haspopup]')).toEqual([])
    expect(input('field-name')!.disabled).toBe(true)
  })

  it('says what went wrong when it cannot be loaded, and tries again', async () => {
    api.list.mockRejectedValueOnce(refused(500, { error: 'the database is away' }))
    await open()
    expect(document.querySelector('[role="alert"]')).not.toBeNull()
    await press('Try again')
    expect(all('.cs__item')).toHaveLength(4)
  })
})

describe('the order of the fields (US-R215)', () => {
  const rowOf = (name: string) => all('.gt-sortable-list__item').find((r) => r.querySelector('.fl__name')!.textContent === name)!
  const grip = (name: string) => rowOf(name).querySelector<HTMLElement>('.gt-sortable-list__handle')!
  const more = (name: string) => rowOf(name).querySelector<HTMLElement>('[aria-haspopup]')
  const said = () => all('[role="status"], [aria-live]').map((x) => x.textContent!.trim()).filter((x) => x.includes(' is number '))
  const key = async (name: string, k: string, altKey = false) => {
    grip(name).focus()
    grip(name).dispatchEvent(new KeyboardEvent('keydown', { key: k, altKey, bubbles: true, cancelable: true }))
    await flushPromises()
  }

  it.each([false, true])('is changed with the arrow keys on the grip, which keeps the focus and says where the field is (Alt: %s)', async (alt) => {
    await open('hero')
    await key('caption', 'ArrowUp', alt)
    expect(fields()).toEqual(['heading', 'caption', 'cover_image'])
    expect(document.activeElement).toBe(grip('caption'))
    expect(said()).toEqual(['caption is number 2 of 3'])
    await press('Save')
    expect(sent().map((f) => f.name)).toEqual(['heading', 'caption', 'cover_image'])
    expect(toast.success).toHaveBeenCalledWith('Saved')
    expect(track).toHaveBeenCalledWith('field.reordered', { fields: 3 })
  })

  describe('is changed by dragging the grip', () => {
    /** One event of the pointer. jsdom draws nothing: each row is 40 px high, one under the other. */
    async function pointer(at: EventTarget, type: string, clientY = 0) {
      all('.gt-sortable-list__item').forEach((r, i) => {
        Object.defineProperty(r, 'offsetTop', { value: i * 40, configurable: true })
        Object.defineProperty(r, 'offsetHeight', { value: 40, configurable: true })
      })
      at.dispatchEvent(new PointerEvent(type, { clientY, pointerId: 1, bubbles: true }))
      await flushPromises()
    }

    it('down', async () => {
      await open('hero')
      const held = grip('heading')
      await pointer(held, 'pointerdown', 20)
      await pointer(held, 'pointermove', 119)
      await pointer(held, 'pointerup', 119)
      expect(fields()).toEqual(['cover_image', 'caption', 'heading'])
      expect(said()).toEqual(['heading is number 3 of 3'])
    })

    it('up, where the browser takes the pointer from the grip as its row moves', async () => {
      await open('hero')
      const held = grip('caption')
      await pointer(held, 'pointerdown', 100)
      await pointer(held, 'pointermove', 50)
      expect(fields()).toEqual(['heading', 'caption', 'cover_image'])
      await pointer(held, 'lostpointercapture')
      await pointer(document.body, 'pointermove', 5)
      await pointer(document.body, 'pointerup', 5)
      expect(fields()).toEqual(['caption', 'heading', 'cover_image'])
      expect(said()).toEqual(['caption is number 1 of 3'])
      // The grip is let go: the pointer moves nothing more.
      await pointer(document.body, 'pointermove', 119)
      expect(fields()).toEqual(['caption', 'heading', 'cover_image'])
    })

    it('and goes back when the drag is cancelled', async () => {
      await open('hero')
      const held = grip('caption')
      await pointer(held, 'pointerdown', 100)
      await pointer(held, 'pointermove', 5)
      await pointer(document.body, 'pointercancel')
      expect(fields()).toEqual(['heading', 'cover_image', 'caption'])
      expect(button('Save')!.hasAttribute('disabled')).toBe(true)
    })
  })

  it('is changed with Move up and Move down in the menu, which keeps the focus and says where the field is', async () => {
    await open('hero')
    more('heading')!.click()
    await flushPromises()
    expect(all('[role="menuitem"]').map((x) => [nameOf(x), x.getAttribute('aria-disabled')])).toEqual([['Move up', 'true'], ['Move down', null]])
    await press('Move down')
    expect(fields()).toEqual(['cover_image', 'heading', 'caption'])
    expect(document.activeElement).toBe(more('heading'))
    expect(said()).toEqual(['heading is number 2 of 3'])
    more('heading')!.click()
    await flushPromises()
    await press('Move up')
    expect(fields()).toEqual(['heading', 'cover_image', 'caption'])
  })

  it('does not change past the ends, or with one field, which has no menu', async () => {
    await open('quote')
    await key('words', 'ArrowDown')
    await key('words', 'ArrowUp')
    expect(fields()).toEqual(['words'])
    expect(more('words')).toBeNull()
    expect(button('Save')!.hasAttribute('disabled')).toBe(true)
  })

  it('leaves the arrow keys alone outside the grip', async () => {
    await open('hero')
    const e = new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true })
    all('.fl__open')[0]!.dispatchEvent(e)
    await flushPromises()
    expect(e.defaultPrevented).toBe(false)
    expect(fields()).toEqual(['heading', 'cover_image', 'caption'])
  })
})

describe('the settings of a field (US-R216)', () => {
  it('US-R205 AC-1: the kind of a component is text, and nothing changes it', async () => {
    await open('hero')
    expect(document.querySelector('.cs__title')!.nextElementSibling!.outerHTML).toMatch(/^<span[^>]*>Nestable<\/span>$/)
    await press('Rename')
    expect(all('[role="dialog"] :is(input, select, textarea)')).toHaveLength(1)
  })

  it('US-R218: says what a technical name is for, and asks before a new one is saved', async () => {
    await open('hero')
    expect(input('field-name')!.closest('.fs__mono')!.textContent).toContain('Used in the API. Changing it renames stored values')
    await type_('field-name', 'headline')
    await press('Save')
    expect(api.save).not.toHaveBeenCalled()
    expect(document.querySelector('[role="alertdialog"], [role="dialog"]')!.textContent!.replace(/\s+/g, ' ')).toContain(
      'Stored values follow the new names: heading to headline. A site that reads the old names stops finding them.',
    )
  })

  it('US-R226: the default of a Yes or no is neither until one is chosen, and can be neither again', async () => {
    store[2]!.fields = [{ name: 'dark', type: 'boolean', required: true }]
    await open('quote')
    await tab('Rules')
    const box = input('field-default')!
    expect([...box.querySelectorAll('option')].map((o) => o.textContent!.trim())).toEqual(['None', 'Yes', 'No'])
    expect(box.value).toBe('')
    for (const [value, stored] of [['false', { default: false }], ['true', { default: true }]] as const) {
      await type_('field-default', value)
      await press('Save')
      expect(sent()[0]).toMatchObject(stored)
    }
    await type_('field-default', '')
    await press('Save')
    expect(sent()[0]).not.toHaveProperty('default')
  })

  it('are three tabs beside the list, with the name, the type, Duplicate and Delete field over them', async () => {
    await open('hero')
    expect(all('.fs [role="tab"]').map((x) => x.textContent!.trim())).toEqual(['General', 'Rules', 'Display'])
    expect(document.querySelector('.fs__head')!.textContent).toMatch(/heading\s*Text/)
    expect(button('Duplicate', '.fs__head')).toBeDefined()
    expect(button('Delete field', '.fs__head')).toBeDefined()
  })

  it('say so when a type has no more rules', async () => {
    store[2]!.fields = [{ name: 'dark', type: 'boolean' }]
    await open('quote')
    await tab('Rules')
    expect(input('field-required')).not.toBeNull()
    expect(input('field-default')).not.toBeNull()
    expect(page()).toContain('This type has no further rules')
  })

  it('keep what was changed when another field is opened, and are saved together', async () => {
    await open('hero')
    await type_('field-help', 'Short')
    await pick('caption')
    await type_('field-label', 'Lead')
    await pick('heading')
    expect(input('field-help')!.value).toBe('Short')
    expect(page()).toContain('Unsaved changes')
    await press('Save')
    expect(sent().find((f) => f.name === 'heading')).toMatchObject({ help: 'Short', maxLength: 80 })
    expect(sent().find((f) => f.name === 'caption')).toMatchObject({ label: 'Lead' })
    expect(track).toHaveBeenCalledWith('field.updated', { settings: 'help,label' })
    expect(page()).not.toContain('Unsaved changes')
  })

  it('show the label editors see while it is typed (US-R217)', async () => {
    await open('hero')
    await pick('cover_image')
    expect(input('field-label')!.placeholder).toBe('Cover image')
    expect(page()).toContain('Editors see: Cover image')
    await type_('field-label', 'Cover')
    expect(page()).toContain('Editors see: Cover')
  })

  const rules: [string, Record<string, unknown>, string[]][] = [
    ['string', {}, ['min-length', 'max-length', 'pattern']],
    ['text', {}, ['min-length', 'max-length', 'pattern']],
    ['richtext', {}, ['formatting']],
    ['number', {}, ['min', 'max', 'integer']],
    ['date', {}, ['include-time']],
    ['asset', {}, ['asset-kinds', 'require-alt', 'multiple']],
    ['enum', { options: ['a'] }, ['choices-from', 'choice-value', 'multiple', 'display']],
    ['link', {}, ['link-kinds', 'new-tab']],
    ['reference', { refs: ['page'] }, ['refs']],
    ['blocks', { allow: ['hero'] }, ['allow', 'min-items', 'max-items']],
    ['component', { component: 'hero' }, ['component']],
    ['mediaEmbed', {}, ['sites']],
  ]
  it.each(rules)('has the rules of %s', async (t, over, want) => {
    store[2]!.fields = [{ name: 'x', type: t, ...over } as never]
    await open('quote')
    await tab('Rules')
    for (const n of want) expect(document.body.querySelector(`[name="${n}"], [name="${n}[]"]`), n).not.toBeNull()
    expect(page()).not.toContain('This type has no further rules')
  })

  it('components inside text are offered only to a field that already has them', async () => {
    store[2]!.fields = [{ name: 'plain', type: 'richtext', formatting: ['boldItalic'] }, { name: 'mixed', type: 'richtext', formatting: ['boldItalic', 'components'] }] as never
    await open('quote')
    await tab('Rules')
    const option = () => document.body.querySelector('input[value="components"]')
    expect(option()).toBeNull()
    await pick('mixed')
    await tab('Rules')
    expect(option()).not.toBeNull()
  })

  it('a rule is sent as the API takes it, and an emptied one is left out', async () => {
    await open('hero')
    await tab('Rules')
    await type_('min-length', '3')
    await type_('max-length', '')
    await press('Save')
    expect(sent()[0]).toEqual({ name: 'heading', type: 'string', required: true, minLength: 3 })
  })

  it('a default of a translated field goes to every language, and follows when that is turned off', async () => {
    await open('hero')
    await pick('caption')
    await tab('Rules')
    await type_('field-default', 'Hi')
    await press('Save')
    expect(sent()[2]!.default).toEqual({ da: 'Hi', en: 'Hi' })
    await tab('General')
    await tick('field-i18n')
    await press('Save')
    expect(sent()[2]).toEqual({ name: 'caption', type: 'text', default: 'Hi' })
  })

  it('a Date with time has a default with a time, stored as an instant (US-R222, US-R227)', async () => {
    store[2]!.fields = [{ name: 'doors', type: 'date', default: '2027-01-31' }] as never
    await open('quote')
    await tab('Rules')
    const box = () => document.body.querySelector<HTMLInputElement>('.fs__native input')!
    const pickDate = async (value: string) => {
      box().value = value
      box().dispatchEvent(new Event('input'))
      await flushPromises()
    }
    expect([box().type, box().value]).toEqual(['date', '2027-01-31'])
    await tick('include-time')
    expect([box().type, box().value]).toEqual(['datetime-local', ''])
    await pickDate('2027-01-31T19:30')
    expect(box().value).toBe('2027-01-31T19:30')
    await press('Save')
    expect(sent()).toEqual([{ name: 'doors', type: 'date', includeTime: true, default: new Date(2027, 0, 31, 19, 30).toISOString() }])
    await pickDate('')
    await press('Save')
    expect(sent()).toEqual([{ name: 'doors', type: 'date', includeTime: true }])
  })

  it('suggests 80 as the longest Text, and saves no limit nobody chose (US-R223)', async () => {
    store[2]!.fields = [{ name: 'words', type: 'string' }, { name: 'body', type: 'text' }] as never
    await open('quote')
    await tab('Rules')
    expect(input('max-length')).toMatchObject({ value: '', placeholder: '80' })
    await type_('min-length', '1')
    await pick('body')
    await tab('Rules')
    expect(input('max-length')!.placeholder).toBe('No limit')
    await press('Save')
    expect(sent()).toEqual([{ name: 'words', type: 'string', minLength: 1 }, { name: 'body', type: 'text' }])
  })

  it('US-R219 AC-1, US-R220 AC-1, US-R222 AC-1: say what the type, Translated and a default do', async () => {
    await open('hero')
    await tab('General')
    expect(page()).toContain('Changing the type converts values where it can, and shows you first what is lost')
    expect(page()).toContain('Each language gets its own value. Off: one value for all languages')
    await tab('Rules')
    expect(page()).toContain('Filled in on new documents')
  })

  it('locks the alt text rule when the project has it, and leaves it to the field when not (US-R229)', async () => {
    requireAlt = true
    await open('hero')
    await pick('cover_image')
    await tab('Rules')
    expect(input('require-alt')).toMatchObject({ checked: true, disabled: true })
    expect(page()).toContain('Required by the project')
    w.unmount()
    requireAlt = false
    await open('hero')
    await pick('cover_image')
    await tab('Rules')
    expect(input('require-alt')).toMatchObject({ checked: false, disabled: false })
    await tick('require-alt')
    await press('Save')
    expect(sent()[1]).toEqual({ name: 'cover_image', type: 'asset', requireAlt: true })
  })
})

describe('the display settings', () => {
  const options = (name: string) => [...input(name)!.options].map((o) => o.textContent!.trim())

  it('group: the three, then a new one that asks for its name (US-R238)', async () => {
    await open('hero')
    await tab('Display')
    expect(options('group')).toEqual(['Content', 'SEO', 'Settings', 'New group…'])
    await type_('group', ':new')
    await press('Add')
    expect(page()).toContain('Enter a name.')
    await type_('group-name', 'Press')
    await press('Add')
    expect(options('group')).toEqual(['Content', 'SEO', 'Settings', 'Press', 'New group…'])
    await press('Save')
    expect(sent()[0]!.group).toBe('Press')
    // No field uses it any more: it is gone.
    await type_('group', 'SEO')
    expect(options('group')).toEqual(['Content', 'SEO', 'Settings', 'New group…'])
  })

  it('width: full until half is chosen (US-R239)', async () => {
    await open('hero')
    await tab('Display')
    expect(options('width')).toEqual(['Full', 'Half'])
    expect(input('width')!.value).toBe('full')
    await type_('width', 'half')
    await press('Save')
    expect(sent()[0]!.width).toBe('half')
  })

  it('title: the first field until another takes over, which says so (US-R240)', async () => {
    await open('hero')
    await tab('Display')
    expect(input('use-as-title')).toMatchObject({ checked: true, disabled: true })
    await pick('cover_image')
    expect(input('use-as-title')).toBeNull()
    await pick('caption')
    expect(input('use-as-title')!.checked).toBe(false)
    await tick('use-as-title')
    expect(page()).toContain('Replaces heading as the title')
    await press('Save')
    expect(sent().filter((f) => f.useAsTitle).map((f) => f.name)).toEqual(['caption'])
  })

  it('condition: always, or another field that does not wait for this one (US-R241)', async () => {
    await open('hero')
    await pick('caption')
    await tab('Display')
    expect(options('show-when')).toEqual(['Always', 'heading is filled in', 'cover_image is filled in'])
    await type_('show-when', 'cover_image')
    await pick('cover_image')
    expect(options('show-when')).toEqual(['Always', 'heading is filled in'])
    // The condition follows the other field's new name.
    await tab('General')
    await type_('field-name', 'image')
    await press('Save')
    await press('Save', ':is([role="dialog"], [role="alertdialog"])')
    expect(sent()[1]).toMatchObject({ name: 'image', renamedFrom: 'cover_image' })
    expect(sent()[2]).toMatchObject({ name: 'caption', showWhen: 'image' })
  })
})

describe('adding, copying and deleting fields', () => {
  it('adds one with what its type needs, not required, translated as the type is by default', async () => {
    await open('hero')
    await press('Add field')
    await type_('new-field-type', 'blocks')
    await press('Add')
    expect(page()).toContain('Enter a name.')
    await type_('new-field-name', 'heading')
    expect(page()).toContain('The component already has a field with this name.')
    await type_('new-field-name', 'cards')
    await press('Add')
    expect(document.querySelector('.fs__name')!.textContent).toBe('cards')
    await press('Save')
    expect(sent().at(-1)).toEqual({ name: 'cards', type: 'blocks', allow: ['hero', 'quote'] })
    expect(track).toHaveBeenCalledWith('field.added', { type: 'blocks' })
  })

  it('asks which component a Component field takes, and does not take the first (US-R233)', async () => {
    await open('page')
    await press('Add field')
    await type_('new-field-name', 'banner')
    expect(input('new-field-component')).toBeNull()
    await type_('new-field-type', 'component')
    expect(input('new-field-component')!.value).toBe('')
    expect([...input('new-field-component')!.options].map((o) => o.textContent!.trim())).toEqual(['Choose a component', 'hero', 'quote'])
    await press('Add')
    expect(page()).toContain('Choose a component.')
    expect(fields()).toEqual(['body'])
    await type_('new-field-component', 'quote')
    expect(page()).not.toContain('Choose a component.')
    await press('Add')
    await press('Save')
    expect(sent().at(-1)).toEqual({ name: 'banner', type: 'component', component: 'quote' })
  })

  it('says what is missing when there is no component to choose', async () => {
    store = [comp('page', 'content_type', [])]
    await open('page')
    await press('Add field')
    await type_('new-field-type', 'component')
    expect(page()).toContain('Create a nestable or universal component first')
  })

  it('a new link may open in a new tab, and one that is saved keeps its setting (US-R234)', async () => {
    store[2]!.fields = [{ name: 'more', type: 'link' }] as never
    await open('quote')
    await press('Add field')
    await type_('new-field-type', 'link')
    await type_('new-field-name', 'tickets')
    await press('Add')
    await press('Save')
    expect(sent()).toEqual([{ name: 'more', type: 'link' }, { name: 'tickets', type: 'link', newTab: true }])
  })

  it('duplicates right after the original, asks for a new name, and selects the copy (US-R242)', async () => {
    await open('hero')
    await press('Duplicate')
    await type_('new-field-name', 'old')
    await press('Duplicate', '[role="dialog"]')
    expect(page()).toContain('The component already has a field with this name.')
    await type_('new-field-name', 'subheading')
    await press('Duplicate', '[role="dialog"]')
    expect(fields()).toEqual(['heading', 'subheading', 'cover_image', 'caption'])
    expect(document.querySelector('.fs__name')!.textContent).toBe('subheading')
    await press('Save')
    expect(sent()[1]).toEqual({ name: 'subheading', type: 'string', maxLength: 80, required: true })
  })

  it('asks before deleting, with the number of values, and can restore', async () => {
    reports.caption = { values: 2, convert: 2, lost: 0, live: 0 }
    await open('hero')
    await type_('field-help', 'kept')
    await pick('caption')
    await press('Delete field')
    expect(page()).toContain('Stored values: 2. They are no longer shown')
    await press('Cancel', ':is([role="dialog"], [role="alertdialog"])')
    expect(api.removeField).not.toHaveBeenCalled()
    await press('Delete field')
    await press('Delete field', ':is([role="dialog"], [role="alertdialog"])')
    expect(fields()).toEqual(['heading', 'cover_image'])
    await press('Restore caption')
    expect(fields()).toEqual(['heading', 'cover_image', 'caption'])
    // What was typed on another field is still there to save.
    await press('Save')
    expect(sent()[0]!.help).toBe('kept')
  })

  it('does not delete a field others wait for (US-R241)', async () => {
    store[1]!.fields[2]!.showWhen = 'cover_image'
    await open('hero')
    await pick('cover_image')
    await press('Delete field')
    expect(page()).toContain('Other fields are shown only when this one is filled in: caption')
    expect(api.removeField).not.toHaveBeenCalled()
  })
})

const ask = ':is([role="dialog"], [role="alertdialog"])'
const asked = () => all(ask).map((x) => x.textContent!.replace(/\s+/g, ' ')).join(' ')
/** NuxtLink is left as it is written here. */
const links = () => all(`${ask} nuxtlink`)
/** One value that loses something, live in a page unless `over` says else. */
const place = (title: string, over: object = {}) => ({
  documentId: title, type: 'page', title, slug: `releases/${title}`, path: 'body[1].heading', published: true, draft: false, bin: false,
  kept: [], lost: [{ kind: 'text' as const, text: 'Spring 1979' }], ...over,
})
const dropped = (confirm: string, first = [place('Midnat Havn')], places = first.length) => ({ documents: places, places, first, confirm })

describe('one file or several (US-R228 AC-7)', () => {
  const file = (name: string) => ({ kind: 'file' as const, id: name, name })
  const files = (confirm: string, title = 'Midnat Havn') => ({
    ...dropped(confirm, [place(title, { path: 'body[1].cover_image', kept: [file('kept.jpg')], lost: [file('b.jpg'), { kind: 'file', id: 'gone' }], more: 2 })], 3), files: 7,
  })
  async function switched(several: boolean) {
    find('id-hero').fields.find((f) => f.name === 'cover_image')!.multiple = !several
    await open('hero')
    await pick('cover_image')
    await tab('Rules')
    await tick('multiple')
  }
  const sentField = () => sent().find((f: any) => f.name === 'cover_image') as any

  it('to several: says the site gets a list and that nothing is lost, then saves', async () => {
    reports.cover_image = { values: 4, convert: 4, lost: 0, live: 0 }
    await switched(true)
    await press('Save')
    expect(api.save).not.toHaveBeenCalled()
    for (const text of ['Change cover_image?', 'All 4 values fit, so nothing is lost. Each becomes a list with its value first.', 'The site gets a list instead of one value']) expect(asked()).toContain(text)
    await press('Save', ask)
    expect(sentField()).toMatchObject({ multiple: true })
    expect(sentField().confirmDropped).toBeUndefined()
    expect(all(ask)).toHaveLength(0)
  })

  it('saves at once when the field holds nothing', async () => {
    await switched(true)
    await press('Save')
    expect(sentField()).toMatchObject({ multiple: true })
  })

  it('to one: shows which files go from where, and Cancel saves nothing', async () => {
    reports.cover_image = { values: 5, convert: 2, lost: 3, live: 1, dropped: files('sum-1') }
    await switched(false)
    await press('Save')
    for (const text of ['2of 5 values fit', '3do not fit whole, and the rest of them is removed. 1 of them is live', 'Midnat HavnLive', '/releases/Midnat Havn · body[1].cover_image', 'kept.jpg stays', 'b.jpg is removed', 'A file that is no longer in Media is removed', 'and 2 more', 'Showing 1 of 3', 'The site gets one value instead of a list', 'The files stay in Media.']) {
      expect(asked()).toContain(text)
    }
    await press('Cancel', ask)
    expect(api.save).not.toHaveBeenCalled()
  })

  it('sends back what was confirmed, and asks again when the files are others by then', async () => {
    reports.cover_image = { values: 5, convert: 2, lost: 3, live: 1, dropped: files('sum-1') }
    await switched(false)
    const now = files('sum-2', 'Rav Fortissimo')
    api.save.mockRejectedValueOnce(refused(409, { code: 'confirm_dropped', error: 'x', field: 'cover_image', dropped: now, preview: { values: 6, convert: 3, lost: 3, live: 1, dropped: now } }))
    await press('Save')
    await press('Remove what does not fit and save', ask)
    expect(sentField().confirmDropped).toBe('sum-1')
    expect(asked()).toContain('A document was saved in the meantime')
    expect(asked()).toContain('Rav Fortissimo')
    expect(asked()).toContain('3of 6 values fit')
    await press('Remove what does not fit and save', ask)
    expect(sentField().confirmDropped).toBe('sum-2')
    expect(all(ask)).toHaveLength(0)
    expect(toast.success).toHaveBeenCalledWith('Saved')
  })

  it('says a new name in the same question', async () => {
    reports.cover_image = { values: 1, convert: 1, lost: 0, live: 0 }
    await switched(true)
    await tab('General')
    await type_('field-name', 'covers')
    await press('Save')
    expect(asked()).toContain('cover_image to covers')
    await press('Save', ask)
    expect(sent().find((f: any) => f.name === 'covers')).toMatchObject({ renamedFrom: 'cover_image', multiple: true })
  })

  it('fewest and most are asked for only while it takes several, and go with it', async () => {
    store[1]!.fields[1] = { name: 'cover_image', type: 'asset' }
    await open('hero')
    await pick('cover_image')
    await tab('Rules')
    expect(input('min-items')).toBeNull()
    await tick('multiple')
    await type_('min-items', '2')
    await type_('max-items', '5')
    await press('Save')
    expect(sentField()).toMatchObject({ multiple: true, minItems: 2, maxItems: 5 })
    await type_('max-items', '')
    await press('Save')
    expect(sentField()).toMatchObject({ multiple: true, minItems: 2 })
    expect(sentField()).not.toHaveProperty('maxItems')
    await tick('multiple')
    expect(input('min-items')).toBeNull()
    await press('Save')
    expect(sentField()).not.toHaveProperty('minItems')
    expect(sentField()).not.toHaveProperty('multiple')
  })

  it('a number stored on a field for one file is sent back as it is with another change', async () => {
    store[1]!.fields[1] = { name: 'cover_image', type: 'asset', minItems: 3, maxItems: 1 }
    await open('hero')
    await pick('cover_image')
    await type_('field-help', 'typed')
    await tab('Rules')
    expect(input('min-items')).toBeNull()
    await press('Save')
    expect(sentField()).toMatchObject({ minItems: 3, maxItems: 1 })
  })

  it('says at Fewest what is wrong with the numbers', async () => {
    await switched(true)
    await type_('min-items', '4')
    await type_('max-items', '1')
    api.save.mockRejectedValueOnce(refused(422, { error: 'x', problems: [{ field: 'cover_image', setting: 'minItems', message: 'fewest is more than most' }] }))
    await press('Save')
    const box = input('min-items')!
    expect(box.closest('.fs__pair')!.textContent).toContain('fewest is more than most')
  })

  it('keeps the change when the values cannot be looked up', async () => {
    await switched(false)
    api.previewType.mockRejectedValueOnce(refused(500, { error: 'x' }))
    await press('Save')
    expect(page()).toContain('Something went wrong. Try again.')
    expect(api.save).not.toHaveBeenCalled()
  })
})

describe('typed choices (US-R231)', () => {
  const dialog = ':is([role="dialog"], [role="alertdialog"])'
  const rows = () => all('.cr li')
  const boxes = (i: number) => [...rows()[i]!.querySelectorAll('input')]
  const write = async (el: HTMLInputElement, value: string) => {
    el.value = value
    el.dispatchEvent(new Event('input'))
    await flushPromises()
  }
  const sentField = () => sent()[0] as any
  const names = { lp: { da: 'Vinylplade', en: 'Vinyl LP' }, tape: { da: 'Kassette', en: 'Cassette tape' } }
  async function openChoices(used: ChoiceUse[] = [], over = {}) {
    locales = ['da', 'en']
    find('id-quote').fields = [{ name: 'format', type: 'enum', options: ['lp', 'tape'], optionNames: structuredClone(names), ...over }]
    api.choicesInUse.mockResolvedValueOnce(used)
    await open('quote')
    await tab('Rules')
  }
  const refusal = (confirm: string, documents = 6) =>
    refused(409, { code: 'confirm_removed', error: 'x', removed: [{ field: 'format', choices: [{ value: 'tape', documents, live: 4 }], confirm }] })

  it('are rows with a value and a name in each language; one that is used is no box', async () => {
    await openChoices([{ value: 'tape', documents: 6, live: 4 }])
    expect(api.choicesInUse).toHaveBeenCalledWith('id-quote', 'format')
    expect(rows()).toHaveLength(2)
    expect(boxes(0)[0]!.value).toBe('lp')
    expect(rows()[1]!.querySelector('code')!.textContent).toBe('tape')
    expect(boxes(1).every((x) => x.name === 'choice-name')).toBe(true)
  })

  it('cannot be typed in while it is not known which are used', async () => {
    find('id-quote').fields = [{ name: 'format', type: 'enum', options: ['lp'] }]
    api.choicesInUse.mockRejectedValueOnce(new Error('offline'))
    await open('quote')
    await tab('Rules')
    expect(rows()[0]!.querySelector('[name="choice-value"]')).toBeNull()
  })

  it('are added, named and saved; an empty row is not', async () => {
    await openChoices()
    await press('Add choice')
    expect(document.activeElement).toBe(boxes(2)[0])
    expect(button('Save')!.hasAttribute('disabled')).toBe(true)
    await write(boxes(2)[0]!, 'cd')
    await write(boxes(2)[1]!, 'Cd')
    await press('Save')
    expect(sentField()).toMatchObject({ options: ['lp', 'tape', 'cd'], optionNames: { ...names, cd: { da: 'Cd' } } })
    expect(sentField().confirmRemoved).toBeUndefined()
  })

  it('a removed one that documents use is asked about first; Cancel saves nothing more', async () => {
    await openChoices([{ value: 'tape', documents: 6, live: 4 }])
    await press('Remove tape')
    api.save.mockRejectedValueOnce(refusal('sum-1'))
    await press('Save')
    const said = all(dialog).map((x) => x.textContent!.replace(/\s+/g, ' ')).join(' ')
    for (const text of ['Remove the choice tape?', '6', 'documents use tape (Cassette tape). 4 of them are live', 'They cannot be published again until an editor picks another choice in each.']) expect(said).toContain(text)
    await press('Cancel', dialog)
    expect(api.save).toHaveBeenCalledOnce()
    expect(toast.success).not.toHaveBeenCalled()
  })

  it('what is confirmed is what is removed: other documents by then are asked about again', async () => {
    await openChoices([{ value: 'tape', documents: 6, live: 4 }])
    await press('Remove tape')
    api.save.mockRejectedValueOnce(refusal('sum-1')).mockRejectedValueOnce(refusal('sum-2', 7))
    await press('Save')
    await press('Remove the choice and save', dialog)
    expect(sentField().confirmRemoved).toBe('sum-1')
    expect(page()).toContain('A document was saved in the meantime')
    await press('Remove the choice and save', dialog)
    expect(sentField()).toMatchObject({ confirmRemoved: 'sum-2', options: ['lp'], optionNames: { lp: names.lp } })
    expect(all(dialog)).toHaveLength(0)
    expect(toast.success).toHaveBeenCalledWith('Saved')
  })

  it('go with their names when the choices come from a list', async () => {
    await openChoices()
    await type_('choices-from', 'genres')
    await press('Save')
    expect(sentField().list).toBe('genres')
    expect(sentField().options).toBeUndefined()
    expect(sentField().optionNames).toBeUndefined()
  })
})

describe('another type (US-R219)', () => {
  const toNumber = async () => {
    await open('hero')
    await type_('field-type', 'number')
  }

  it('changes the draft only; Save says what goes, from where, and what the site gets', async () => {
    reports.heading = { values: 10, convert: 8, lost: 2, live: 1, dropped: dropped('sum-1', [place('Midnat Havn'), place('Skygger Vinyl', { path: 'heading', published: false, draft: true, type: 'site' })]) }
    await toNumber()
    expect(all(ask)).toHaveLength(0)
    await press('Save')
    expect(api.save).not.toHaveBeenCalled()
    for (const text of [
      'Change heading to Number?', '8of 10 values fit and are converted', '2do not fit and are removed. 1 of them is live', 'Midnat HavnLive', 'Skygger VinylDraft', 'Spring 1979 is removed',
      'removed: Longest', 'The site gets the new values at once, also on live pages. Change the code that reads heading as well.', 'History keeps the old versions',
    ]) expect(asked()).toContain(text)
    // A page has an editor to open, beside this one; the settings of the site do not.
    expect(links().map((a) => [a.textContent, a.getAttribute('to'), a.getAttribute('target')])).toEqual([['Midnat Havn', '/page/Midnat Havn', '_blank']])
    await press('Remove 2 values and save', ask)
    expect(sent()[0]).toEqual({ name: 'heading', type: 'number', required: true, confirmDropped: 'sum-1' })
    expect(track).toHaveBeenCalledWith('field.type_changed', { from: 'string', to: 'number' })
  })

  it('AC-3: Cancel saves nothing', async () => {
    reports.heading = { values: 1, convert: 0, lost: 1, live: 1, dropped: dropped('sum-1') }
    await toNumber()
    await press('Save')
    expect(asked()).toContain('1does not fit and is removed. It is live')
    expect(button('Remove 1 value and save', ask)).toBeTruthy()
    await press('Cancel', ask)
    expect(api.save).not.toHaveBeenCalled()
  })

  it('says it when everything fits, and it is no red button then', async () => {
    reports.heading = { values: 3, convert: 3, lost: 0, live: 0 }
    await toNumber()
    await press('Save')
    expect(asked()).toContain('All 3 values fit, so nothing is lost.')
    expect(asked()).not.toContain('History keeps')
    expect(button('Change the type and save', ask)!.className).not.toContain('negative')
    await press('Change the type and save', ask)
    expect(sent()[0].confirmDropped).toBeUndefined()
  })

  it('AC-4: saves with nothing said when no value is stored and no rule goes', async () => {
    await open('quote')
    await type_('field-type', 'string')
    await press('Save')
    expect(all(ask)).toHaveLength(0)
    expect(sent()).toEqual([{ name: 'words', type: 'string' }])
  })

  it('AC-4: with no value, it still says which rules go', async () => {
    await toNumber()
    await press('Save')
    expect(asked()).toContain('removed: Longest')
    expect(asked()).not.toContain('The site gets')
  })

  it('the saved type again brings its rules back, and there is nothing to save', async () => {
    await toNumber()
    await type_('field-type', 'string')
    await tab('Rules')
    expect(input('max-length')!.value).toBe('80')
    expect(button('Save')!.hasAttribute('disabled')).toBe(true)
  })

  it('a title that moved to another field in the meantime stays there', async () => {
    store[2]!.fields = [{ name: 'words', type: 'text', useAsTitle: true }, { name: 'by', type: 'string' }] as never
    await open('quote')
    await type_('field-type', 'number')
    await pick('by')
    await tab('Display')
    await tick('use-as-title')
    await pick('words')
    await tab('General')
    await type_('field-type', 'text')
    await press('Save')
    expect(sent()).toEqual([{ name: 'words', type: 'text' }, { name: 'by', type: 'string', useAsTitle: true }])
  })

  it('groups the types by whether values can follow, once there are values', async () => {
    const groups = () => [...input('field-type')!.querySelectorAll('optgroup')].map((g) => [g.label, [...g.querySelectorAll('option')].slice(0, 4).map((o) => o.value)])
    await open('hero')
    expect(groups()).toEqual([])
    reports.heading = { values: 10, convert: 10, lost: 0, live: 0 }
    w.unmount()
    await open('hero')
    expect(groups()).toEqual([['Values can follow', ['string', 'text', 'richtext', 'number']], ['All 10 values would be lost', ['boolean', 'date', 'asset', 'enum']]])
    // The groups are of the saved type, whatever is chosen now.
    await type_('field-type', 'number')
    expect(groups()[0]![1]).toEqual(['string', 'text', 'richtext', 'number'])
  })

  it('shows more of a long list, and starts it again when it is another by then', async () => {
    const first = dropped('sum-1', [place('Midnat Havn')], 3)
    reports.heading = { values: 5, convert: 2, lost: 3, live: 3, dropped: first }
    await toNumber()
    await press('Save')
    expect(asked()).toContain('3 of them are live, and those are listed first')
    expect(asked()).toContain('Showing 1 of 3')
    reports.heading = { ...reports.heading, dropped: dropped('sum-1', [place('Rav')], 3) }
    await press('Show 2 more', ask)
    expect(api.previewType.mock.calls.at(-1)![3]).toBe(1)
    expect(asked()).toContain('Showing 2 of 3')
    expect(asked()).toContain('Midnat Havn')
    reports.heading = { ...reports.heading, dropped: dropped('sum-2', [place('Ulve Nordlys')], 1) }
    await press('Show 1 more', ask)
    expect(asked()).toContain('A document was saved in the meantime')
    expect(asked()).toContain('Ulve Nordlys')
    expect(asked()).not.toContain('Midnat Havn')
    await press('Remove 3 values and save', ask)
    expect(sent()[0].confirmDropped).toBe('sum-2')
  })

  it('closes and says so when more cannot be read', async () => {
    reports.heading = { values: 5, convert: 2, lost: 3, live: 0, dropped: dropped('sum-1', [place('Midnat Havn')], 3) }
    await toNumber()
    await press('Save')
    api.previewType.mockRejectedValueOnce(refused(500, { error: 'x' }))
    await press('Show 2 more', ask)
    expect(all(ask)).toHaveLength(0)
    expect(page()).toContain('Something went wrong. Try again.')
  })

  it('two fields are one question, each under its name', async () => {
    reports.heading = { values: 2, convert: 1, lost: 1, live: 0, dropped: dropped('sum-1') }
    reports.caption = { values: 3, convert: 2, lost: 1, live: 0, dropped: dropped('sum-2') }
    await toNumber()
    await pick('caption')
    await type_('field-type', 'number')
    await press('Save')
    for (const text of ['Change 2 fields?', 'heading to Number', 'caption to Number', 'None of them is live']) expect(asked()).toContain(text)
    await press('Remove 2 values and save', ask)
    expect(sent().filter((f: any) => f.confirmDropped).map((f: any) => [f.name, f.confirmDropped])).toEqual([['heading', 'sum-1'], ['caption', 'sum-2']])
  })

  it.each([
    ['a day that gets a time', { type: 'date' }, { type: 'date', includeTime: true }, 'A day without a time gets 00:00, Copenhagen time.'],
    ['a time that becomes a day', { type: 'date', includeTime: true }, { type: 'date' }, 'The day is the one in Copenhagen.'],
    ['a time as text', { type: 'date', includeTime: true }, { type: 'string' }, 'in UTC: 2027-01-31T18:30:00Z'],
  ])('names the clock: %s', async (_, from, to, says) => {
    store[2]!.fields = [{ name: 'doors', ...from }] as never
    reports.doors = { values: 2, convert: 2, lost: 0, live: 0, timeZone: 'Europe/Copenhagen' }
    await open('quote')
    if (to.type !== from.type) await type_('field-type', to.type)
    else {
      await tab('Rules')
      await tick('include-time')
    }
    await press('Save')
    expect(asked()).toContain(says)
  })

  it('writes every kind of value in words', async () => {
    const lost = [{ kind: 'boolean', text: 'true' }, { kind: 'boolean', text: 'false' }, { kind: 'document', id: 'x', name: 'Ekko' }, { kind: 'document', id: 'y' }, { kind: 'items', count: 1 }, { kind: 'items', count: 3 }, { kind: 'formatting' }, { kind: 'component', text: 'hero' }]
    reports.heading = { values: 1, convert: 0, lost: 1, live: 0, dropped: dropped('s', [place('Midnat Havn', { lost, bin: true })]) }
    await toNumber()
    await press('Save')
    for (const text of ['Yes is', 'No is', 'Ekko is', 'A document that is gone is', '1 entry is', '3 entries is', 'Formatting is', 'hero is', 'in the bin']) expect(asked()).toContain(text)
    expect(links()).toHaveLength(0)
  })
})

describe('one value for all languages (US-R220)', () => {
  const languages = [
    { locale: 'en', kept: 9, lost: 0, live: 0 },
    { locale: 'da', kept: 1, lost: 2, live: 1, first: { documentId: 'r', type: 'page', title: 'Rav', slug: 'releases/rav' } },
  ]
  async function translated(on: boolean) {
    locales = ['da', 'en']
    find('id-hero').fields.find((f) => f.name === 'caption')!.i18n = !on
    await open('hero')
    await pick('caption')
    await tick('field-i18n')
  }
  const stays = { kept: [{ kind: 'text', locale: 'en', text: 'New record' }], lost: [{ kind: 'text', locale: 'da', text: 'Ny plade' }] }

  it('off: says which language stays, and which values go', async () => {
    reports.caption = { values: 10, convert: 8, lost: 2, live: 1, languages, dropped: dropped('sum-1', [place('Midnat Havn', stays)], 1) }
    await translated(false)
    await press('Save')
    for (const text of ['One value for all languages?', '9documents keep the English value', '1keeps the Danish value, because English is empty: Rav', '2Danish values are removed. 1 of them is live', 'English: New record stays', 'Danish: Ny plade is removed', 'The site gets the one value at once, in every language']) {
      expect(asked()).toContain(text)
    }
    await press('Remove 2 values and save', ask)
    const caption = sent().find((f: any) => f.name === 'caption')
    expect(caption.confirmDropped).toBe('sum-1')
    expect(caption.i18n).toBeUndefined()
  })

  it('on: asks nothing, and says under the box that nothing is lost', async () => {
    reports.caption = { values: 10, convert: 10, lost: 0, live: 0 }
    await translated(true)
    expect(page()).toContain('Nothing is lost: the 10 values become English, and other languages show the English text until they are translated.')
    await press('Save')
    expect(all(ask)).toHaveLength(0)
    expect(sent().find((f: any) => f.name === 'caption').i18n).toBe(true)
  })
})

describe('a Component field on documents that exist (US-R233)', () => {
  const filled = (confirm: string, over = {}) => ({
    field: 'banner', component: 'hero', documents: 10, live: 7, places: 10, confirm,
    missing: [{ path: 'heading', field: 'heading', rule: 'required', message: 'x' }], ...over,
  })
  const refusal = (...of: object[]) => refused(409, { code: 'confirm_filled', error: 'x', filled: of })
  async function addBanner() {
    await open('page')
    await press('Add field')
    await type_('new-field-type', 'component')
    await type_('new-field-name', 'banner')
    await type_('new-field-component', 'hero')
    await press('Add')
  }

  it('says how many get one, how many are live, and what has to be filled in', async () => {
    await addBanner()
    api.save.mockRejectedValueOnce(refusal(filled('sum-1')))
    await press('Save')
    for (const text of ['Add banner to 10 documents?', '10documents each get one hero, filled in with its default values', '7of them are live', 'heading in hero is required and has no default.', 'none of the 10 can be published again until it is filled in.', 'New documents get one too.']) {
      expect(asked()).toContain(text)
    }
    await press('Add to 10 documents and save', ask)
    expect(sent().at(-1)).toEqual({ name: 'banner', type: 'component', component: 'hero', confirmFilled: 'sum-1' })
    expect(all(ask)).toHaveLength(0)
  })

  it('asks again when it is other documents by then, and warns of nothing when nothing is missing', async () => {
    await addBanner()
    api.save.mockRejectedValueOnce(refusal(filled('sum-1'))).mockRejectedValueOnce(refusal(filled('sum-2', { documents: 1, live: 0, missing: undefined })))
    await press('Save')
    expect(asked()).not.toContain('A document was saved in the meantime')
    await press('Add to 10 documents and save', ask)
    expect(asked()).toContain('A document was saved in the meantime')
    expect(asked()).toContain('Add banner to 1 document?')
    expect(asked()).not.toContain('published again')
    await press('Add to 1 document and save', ask)
    expect(sent().at(-1).confirmFilled).toBe('sum-2')
  })

  it('comes after what another field loses, and both are confirmed in the save', async () => {
    store[0]!.fields.push({ name: 'year', type: 'string' })
    reports.year = { values: 2, convert: 1, lost: 1, live: 0, dropped: dropped('sum-1') }
    await addBanner()
    await pick('year')
    await type_('field-type', 'number')
    api.save.mockRejectedValueOnce(refusal(filled('sum-2')))
    await press('Save')
    await press('Remove 1 value and save', ask)
    expect(asked()).toContain('Add banner to 10 documents?')
    expect(asked()).not.toContain('Number')
    await press('Add to 10 documents and save', ask)
    expect(sent().map((f: any) => f.confirmDropped ?? f.confirmFilled)).toEqual([undefined, 'sum-1', 'sum-2'])
  })
})

describe('a refused save', () => {
  async function failing(e: unknown) {
    api.save.mockRejectedValueOnce(e)
    await open('hero')
    await type_('field-help', 'typed')
    await press('Save')
  }

  it('shows each problem at its setting and keeps what was typed', async () => {
    await failing(refused(422, { error: 'x', problems: [{ field: 'heading', setting: 'minLength', message: 'a length cannot be negative' }] }))
    expect(page()).toContain('Fix this before saving')
    expect(page()).toContain('a length cannot be negative')
    expect(input('field-help')!.value).toBe('typed')
    expect(button('Save')!.hasAttribute('disabled')).toBe(false)
  })

  it.each([
    ['mediaEmbed', { sites: ['spotify.com'] }, 'sites', 'nothing can be embedded from "spotify.com". Sites that can be used: youtube.com, vimeo.com'],
    ['date', {}, 'default', 'the default value breaks a rule: x is before 2027-01-01'],
    ['enum', { list: 'genres', default: 'pop' }, 'default', 'the default value breaks a rule: x has "pop", which is not one of the choices'],
  ])('shows what is wrong with a %s at its setting', async (type, over, setting, message) => {
    store[2]!.fields = [{ name: 'x', type, ...over }] as never
    api.save.mockRejectedValueOnce(refused(422, { error: 'x', problems: [{ field: 'x', setting, message }] }))
    await open('quote')
    await type_('field-help', 'typed')
    await press('Save')
    await tab('Rules')
    expect(page()).toContain(message)
  })

  it.each([
    [refused(409, { error: 'x', code: 'field_taken' }), 'A deleted field keeps its name'],
    [refused(409, { error: 'x', code: 'field_is_condition', fields: ['caption'] }), 'filled in: caption'],
    [refused(0, {}), 'Could not save, your changes are kept'],
  ])('says why: %#', async (e, want) => {
    await failing(e)
    expect(page()).toContain(want)
    expect(input('field-help')!.value).toBe('typed')
  })

  it('offers to load the component again when someone else changed it', async () => {
    await failing(refused(409, { error: 'the component changed since you read it' }))
    expect(page()).toContain('Someone else changed this component')
    await press('Load it again')
    expect(input('field-help')!.value).toBe('')
  })

  it('is stopped here when two fields share a name', async () => {
    await open('hero')
    await type_('field-name', 'caption')
    await press('Save')
    expect(page()).toContain('The component already has a field with this name.')
    expect(api.save).not.toHaveBeenCalled()
  })
})

/** Holds the next answer of a call back until it is let go. */
function hold(call: { mockImplementationOnce: (fn: any) => unknown; getMockImplementation: () => any }) {
  const real = call.getMockImplementation()!
  let go = () => {}
  const gate = new Promise<void>((r) => (go = r))
  call.mockImplementationOnce(async (...args: unknown[]) => {
    const answer = await real(...args)
    await gate
    return answer
  })
  return async () => {
    go()
    await flushPromises()
  }
}
const allow = async (name: string) => {
  all('.fs__set label').find((l) => l.textContent!.trim() === name)!.click()
  await flushPromises()
}
const title = () => document.querySelector('.cs__title')!.textContent
/** Someone else changes the help of the heading of "hero". */
function changedElsewhere() {
  store[1]!.fields[0]!.help = 'theirs'
  store[1]!.version++
}

describe('a component, its draft and its version stay together', () => {
  it('another component opened while the list is read again stays open, with its own fields', async () => {
    await open('page')
    await pick('body')
    await tab('Rules')
    await allow('quote')
    const letGo = hold(api.list)
    await press('Save')
    await press('hero')
    await letGo()
    expect(title()).toBe('hero')
    await tab('General')
    await type_('field-help', 'typed')
    await press('Save')
    expect(api.save.mock.calls.at(-1)![0].id).toBe('id-hero')
    expect(find('id-page').fields.map((f) => f.name)).toEqual(['body'])
  })

  it('another component opened while a save is on its way is left alone by the answer', async () => {
    await open('quote')
    await type_('field-help', 'typed')
    const letGo = hold(api.save)
    await press('Save')
    await press('hero')
    await press('Leave')
    await letGo()
    expect(title()).toBe('hero')
    expect(fields()).toEqual(['heading', 'cover_image', 'caption'])
    expect(useShell().overlayDirty.value).toBe(false)
    await press('quote Unused')
    expect(input('field-help')!.value).toBe('typed')
  })

  it('a component left and opened again while its save is on its way shows what was saved', async () => {
    await open('quote')
    await type_('field-help', 'typed')
    const letGo = hold(api.save)
    await press('Save')
    await press('hero')
    await press('Leave')
    await press('quote Unused')
    await letGo()
    expect(input('field-help')!.value).toBe('typed')
    expect(page()).not.toContain('Unsaved changes')
  })

  it('a refused save of a component that was left says which one it was', async () => {
    await open('quote')
    await type_('field-help', 'typed')
    let refuse = (_: unknown) => {}
    api.save.mockImplementationOnce(() => new Promise((_ok, no) => (refuse = no)))
    await press('Save')
    await press('hero')
    await press('Leave')
    refuse(refused(500, { error: 'the database is away' }))
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith(expect.stringMatching(/^quote: /))
    expect(document.querySelector('.cs__panel [role="alert"]')).toBeNull()
  })

  it.each([
    ['deleting', async () => {
      await pick('caption')
      await press('Delete field')
      await press('Delete field', ':is([role="dialog"], [role="alertdialog"])')
    }],
    ['restoring', () => press('Restore old')],
  ])('%s a field is refused when someone else changed the component, and nothing of theirs is overwritten', async (_what, act) => {
    await open('hero')
    changedElsewhere()
    await act()
    expect(page()).toContain('Someone else changed this component')
    await type_('field-help', 'mine')
    await press('Save')
    expect(find('id-hero').fields[0]!.help).toBe('theirs')
    expect(find('id-hero').fields.filter((f) => f.removed).map((f) => f.name)).toEqual(['old'])
  })

  it('what is typed while a save is on its way is kept, marked and saved next', async () => {
    await open('hero')
    await type_('field-help', 'first')
    const letGo = hold(api.save)
    await press('Save')
    await type_('field-help', 'second')
    await pick('caption')
    await type_('field-label', 'Below the picture')
    await letGo()
    expect(document.querySelector('.fs__name')!.textContent).toBe('caption')
    expect(page()).toContain('Unsaved changes')
    await press('Save')
    expect(find('id-hero').fields[0]!.help).toBe('second')
    expect(find('id-hero').fields[2]!.label).toBe('Below the picture')
    expect(page()).not.toContain('Unsaved changes')
  })

  it('reads the usage again only when a change can move it', async () => {
    await open('hero')
    await type_('field-help', 'typed')
    await press('Save')
    await press('Restore old')
    expect(api.list).toHaveBeenCalledTimes(1)
    await press('page')
    await tab('Rules')
    await allow('quote')
    await press('Save')
    expect(api.list).toHaveBeenCalledTimes(2)
  })
})

describe('deleting and restoring say what they know', () => {
  it('the number of values is unknown when it cannot be counted', async () => {
    const e = refused(500, { error: 'x' })
    api.previewType.mockRejectedValueOnce(e).mockRejectedValueOnce(e)
    await open('hero')
    await press('Delete field')
    expect(page()).toContain('How many documents have a value in it could not be counted')
    expect(page()).not.toContain('No document has a value in it')
  })

  it('a field whose condition is deleted too says which to restore first', async () => {
    store[1]!.fields.push({ name: 'older', type: 'string', showWhen: 'old', removed: true } as never)
    await open('hero')
    await press('Restore older')
    expect(page()).toContain('older is shown only when old is filled in. Restore old first.')
    expect(api.restoreField).not.toHaveBeenCalled()
    await press('Restore old')
    await press('Restore older')
    expect(fields()).toEqual(['heading', 'cover_image', 'caption', 'old', 'older'])
  })
})

describe('components', () => {
  it('US-R202 AC-2, AC-6: a name and one of four kinds is all it asks for, and Cancel creates nothing', async () => {
    await open()
    await press('New component')
    const dialog = document.querySelector<HTMLElement>('[role="dialog"]')!
    expect([...dialog.querySelectorAll('input, select, textarea')].map((x) => (x as HTMLInputElement).name)).toEqual(
      ['component-name', ...Array(4).fill('component-kind')])
    expect([...dialog.querySelectorAll('input[type="radio"]')].map((x) => x.closest('label')!.textContent!.trim())).toEqual([
      'Content type, can be a document', 'Global, edited in Global settings', 'Nestable, goes inside other components', 'Universal, both',
    ])
    await type_('component-name', 'chorus')
    await press('Cancel')
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(api.create).not.toHaveBeenCalled()
  })

  it('New component opens from the New menu, asks for a name and a kind, and selects the new one (US-R202)', async () => {
    useShell().newComponent.value = true
    await open()
    expect(useShell().newComponent.value).toBe(false)
    await type_('component-name', 'Hero')
    await press('Create')
    expect(page()).toContain('The project already has a component with this name.')
    await type_('component-name', 'teaser')
    await press('Create')
    expect(api.create).toHaveBeenCalledWith('teaser', 'nestable')
    expect(document.querySelector('.cs__title')!.textContent).toBe('teaser')
    expect(page()).toContain('No fields yet')
  })

  it('a new component does not take the place of one with unsaved changes before the person says so', async () => {
    await open('hero')
    await type_('field-help', 'typed')
    await press('New component')
    await type_('component-name', 'teaser')
    await press('Create')
    expect(page()).toContain('Leave without saving?')
    await press('Stay')
    expect(document.querySelector('.cs__title')!.textContent).toBe('hero')
    expect(input('field-help')!.value).toBe('typed')
  })

  it('Rename warns first, then renames (US-R203)', async () => {
    await open('hero')
    await press('Rename')
    await type_('component-name', 'intro')
    await press('Rename', '[role="dialog"]')
    expect(page()).toContain('Documents that follow the new name: 3')
    expect(api.rename).not.toHaveBeenCalled()
    await press('Rename anyway')
    expect(document.querySelector('.cs__title')!.textContent).toBe('intro')
  })

  it('Delete is refused while it is used, and asks when it is not (US-R204)', async () => {
    await open('hero')
    await press('Delete')
    expect(page()).toContain('Fields that use it: 1. Documents: 3.')
    await press('quote Unused')
    await press('Delete')
    await press('Delete', ':is([role="dialog"], [role="alertdialog"])')
    expect(api.remove).toHaveBeenCalledWith('id-quote')
    expect(all('.cs__item .cs__name').map((x) => x.textContent)).toEqual(['page', 'site', 'hero'])
  })

  it('leaving with unsaved changes is asked about, by the window too (US-R208)', async () => {
    await open('hero')
    await type_('field-help', 'typed')
    expect(useShell().overlayDirty.value).toBe(true)
    await press('page')
    await press('Stay')
    expect(document.querySelector('.cs__title')!.textContent).toBe('hero')
    expect(input('field-help')!.value).toBe('typed')
    await press('page')
    await press('Leave')
    expect(document.querySelector('.cs__title')!.textContent).toBe('page')
    expect(useShell().overlayDirty.value).toBe(false)
  })
})
