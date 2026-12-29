// The Components screen (US-R200 to US-R243) against a small API in memory:
// what each control does to the draft, what a save sends, and what is asked
// before something is lost.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref, toValue } from 'vue'
import { plugins, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import type { ChoiceUse } from '~/composables/useComponents'
import type { FieldTypeInfo, ModelComponent } from '~/utils/components'

const { track, toast } = vi.hoisted(() => ({ track: vi.fn(), toast: { success: vi.fn(), error: vi.fn() } }))
vi.mock('~/utils/telemetry', () => ({ track }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))

const type = (t: string, translatable = false, offered = true) => ({ type: t, label: t, translatable, translatedByDefault: translatable, offered, defaultable: true }) as unknown as FieldTypeInfo
const fieldTypes = [
  type('string', true), type('text', true), type('richtext', true), type('number'), type('boolean'), type('date'), type('asset'), type('enum'),
  type('link'), type('reference'), type('blocks'), type('component'), type('mediaEmbed'), type('url', false, false),
]
const comp = (name: string, kind: ModelComponent['kind'], fields: ModelComponent['fields'], used: string[] = [], documents = 0) =>
  ({ id: `id-${name}`, name, kind, fields, version: 1, createdAt: '', updatedAt: '', usage: { fields: used, documents, unused: !used.length && !documents } }) as unknown as ModelComponent

const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v))
let store: ModelComponent[]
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
    s.fields = [...fields.map(({ renamedFrom: _r, ...f }: any) => f), ...s.fields.filter((f) => f.removed)]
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
  previewType: vi.fn(async () => ({ values: 0, convert: 0, lost: 0 })),
}
vi.mock('~/composables/useComponents', () => ({ useComponents: () => api }))
vi.mock('~/composables/useLists', async (real) => ({
  ...(await real<object>()),
  useLists: () => ({ lists: async () => [{ id: 'l1', name: 'genres', label: 'Genres' }], entries: async () => ({ entries: [{ value: 'rock', names: {} }], total: 1 }) }),
}))

stubNuxt()
const role = ref<string | null>('admin')
vi.stubGlobal('useWorkspace', () => ({ role, project: ref({ id: 'p1' }), projectOpen: ref(true) }))
vi.stubGlobal('useResonans', () => ({ listAssets: async () => ({ rules: { requireAlt } }), timeZone: async () => '', locales: async () => locales }))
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
const sent = () => api.save.mock.calls.at(-1)![1]
const page = () => document.body.textContent!.replace(/\s+/g, ' ')

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  vi.clearAllMocks()
  role.value = 'admin'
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
    api.previewType.mockResolvedValueOnce({ values: 2, convert: 2, lost: 0 })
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

describe('one file or several (US-R228 AC-7)', () => {
  const dialog = ':is([role="dialog"], [role="alertdialog"])'
  const said = () => all(dialog).map((x) => x.textContent!.replace(/\s+/g, ' ')).join(' ')
  const place = (title: string, files: string[], more = 0) => ({
    documentId: title, type: 'page', title, path: 'body[1].cover_image', published: true, draft: false, bin: false,
    kept: { id: 'k', name: 'kept.jpg' }, files: files.map((name) => ({ id: name, name })), more,
  })
  const dropped = (confirm: string, title = album) => ({ files: 7, documents: 3, places: 3, first: [place(title, ['b.jpg', 'c.jpg'], 2)], confirm })
  const album = 'Paranoid'
  async function switched(several: boolean) {
    find('id-hero').fields.find((f) => f.name === 'cover_image')!.multiple = !several
    await open('hero')
    await pick('cover_image')
    await tab('Rules')
    await tick('multiple')
  }
  const sentField = () => sent().find((f: any) => f.name === 'cover_image') as any

  it('to several: says the site gets a list and that no file is lost, then saves', async () => {
    await switched(true)
    api.previewType.mockResolvedValueOnce({ values: 4, convert: 4, lost: 0 })
    await press('Save')
    expect(api.save).not.toHaveBeenCalled()
    expect(said()).toContain('Stored values: 4. Each becomes a list with its file first. No file is lost.')
    expect(said()).toContain('The site gets a list instead of one file')
    await press('Save', dialog)
    expect(sentField()).toMatchObject({ multiple: true })
    expect(sentField().confirmDropped).toBeUndefined()
    expect(all(dialog)).toHaveLength(0)
  })

  it('saves at once when the field holds nothing', async () => {
    await switched(true)
    await press('Save')
    expect(sentField()).toMatchObject({ multiple: true })
  })

  it('to one: shows which files go from where, and Cancel saves nothing', async () => {
    await switched(false)
    api.previewType.mockResolvedValueOnce({ values: 5, convert: 2, lost: 3, dropped: dropped('sum-1') } as any)
    await press('Save')
    for (const text of ['Files taken out: 7. Documents: 3. The files stay in Media.', album, 'body[1].cover_image · published', 'Keeps kept.jpg', 'Takes out b.jpg, c.jpg and 2 more', 'and 2 more', 'The site gets one file instead of a list']) {
      expect(said()).toContain(text)
    }
    await press('Cancel', dialog)
    expect(api.save).not.toHaveBeenCalled()
  })

  it('sends back what was confirmed, and asks again when the files are others by then', async () => {
    await switched(false)
    api.previewType.mockResolvedValueOnce({ values: 5, convert: 2, lost: 3, dropped: dropped('sum-1') } as any)
    api.save.mockRejectedValueOnce(refused(409, { code: 'confirm_dropped', error: 'x', field: 'cover_image', dropped: dropped('sum-2', 'Master of Reality') }))
    await press('Save')
    await press('Take them out and save', dialog)
    expect(sentField().confirmDropped).toBe('sum-1')
    expect(said()).toContain('A document was saved in the meantime')
    expect(said()).toContain('Master of Reality')
    await press('Take them out and save', dialog)
    expect(sentField().confirmDropped).toBe('sum-2')
    expect(all(dialog)).toHaveLength(0)
    expect(toast.success).toHaveBeenCalledWith('Saved')
  })

  it('says a new name in the same question', async () => {
    await switched(true)
    await tab('General')
    await type_('field-name', 'covers')
    api.previewType.mockResolvedValueOnce({ values: 1, convert: 1, lost: 0 })
    await press('Save')
    expect(said()).toContain('cover_image to covers')
    await press('Save', dialog)
    expect(sent().find((f: any) => f.name === 'covers')).toMatchObject({ renamedFrom: 'cover_image', multiple: true })
  })

  it('keeps the change when the files cannot be looked up', async () => {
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
  it('says what fits and which rules go, and changes it when confirmed', async () => {
    api.previewType.mockResolvedValueOnce({ values: 3, convert: 3, lost: 0 })
    await open('hero')
    await type_('field-type', 'number')
    expect(page()).toContain('Stored values: 3. All of them fit')
    expect(page()).toContain('removed: Longest')
    await press('Change the type')
    await press('Save')
    expect(sent()[0]).toEqual({ name: 'heading', type: 'number', required: true })
    expect(track).toHaveBeenCalledWith('field.type_changed', { from: 'string', to: 'number' })
  })

  it('AC-4: changes at once, with nothing said, when no value is stored and no rule goes', async () => {
    await open('quote')
    await type_('field-type', 'string')
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(page()).not.toContain('Stored values')
    await press('Save')
    expect(sent()).toEqual([{ name: 'words', type: 'string' }])
  })

  it('is not offered when values would be lost, and Cancel leaves the type', async () => {
    api.previewType.mockResolvedValueOnce({ values: 3, convert: 1, lost: 2 })
    await open('hero')
    await type_('field-type', 'number')
    expect(page()).toContain('2 of 3 stored values do not fit')
    expect(button('Change the type')!.hasAttribute('disabled')).toBe(true)
    await press('Cancel', '[role="dialog"]')
    expect(input('field-type')!.value).toBe('string')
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
    [refused(409, { error: 'x', field: 'heading', setting: 'i18n', preview: { values: 3, convert: 1, lost: 2 } }), 'Changing "Translated" of heading would lose 2 of 3 stored values'],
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
    api.previewType.mockRejectedValueOnce(refused(500, { error: 'x' }))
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
