// The panel and Layers on one page of components, with the real form inside
// (US-R112, US-R113, US-R115 to US-R118).
import { GTToastContainer, useToast } from '@grundtone/vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { model, openPage, pageBody, TITLE } from '~/test/componentPage'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { TreeQuery } from '~/composables/useResonans'
import { MARK_EMPTY } from '~/utils/components'
import type { Component, Model } from '~/utils/editor/componentTree'
import type { TreeItem } from '~/utils/editor/types'
import { band, text } from '../../../test/fake'
import { pageId, treePage } from '../../../test/pages'

const { useEditorHistory } = await import('~/composables/useEditorHistory')
const { useContentLanguages } = await import('~/composables/useContentLanguages')
stubNuxt()
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
vi.stubGlobal('useMediaOverlay', () => ({ open: vi.fn() }))
const tree = vi.fn(async (_f: TreeQuery): Promise<TreeItem[]> => [])
vi.stubGlobal('useResonans', () => ({ request: vi.fn(), editor: { tree } }))
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
const ComponentPanel = (await import('./ComponentPanel.vue')).default
const LayersPanel = (await import('./LayersPanel.vue')).default
await import('~/components/RichTextField.vue') // SchemaField fetches it when it shows a text

let w: VueWrapper
async function open(options: Parameters<typeof openPage>[0] = {}, mark = false) {
  const page = await openPage(options)
  w = mount(
    defineComponent(() => () => [
      h(LayersPanel, { editor: page.editor, type: 'page', title: TITLE }),
      h(ComponentPanel, { editor: page.editor, fields: (options.content ?? model).fields, title: TITLE }),
      h(GTToastContainer),
    ]),
    {
      global: { plugins: [plugins], stubs: { AssetPicker: true, transition: true }, provide: { [MARK_EMPTY as symbol]: ref(mark) } },
      attachTo: document.body,
    },
  )
  await flushPromises()
  return page
}
beforeEach(resetNuxt)
afterEach(() => {
  w.unmount()
  useToast().dismissAll()
  document.body.innerHTML = ''
})

const panel = () => w.getComponent(ComponentPanel)
const named = (name: string, root: ParentNode = document) =>
  [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent!.trim()) === name)
async function press(name: string, root?: ParentNode) {
  named(name, root)!.click()
  await flushPromises()
}
const heading = () => panel().find('h2').text()
const path = () => panel().findAll('nav li').map((x) => x.text().replace(/^\//, '').trim()).join(' / ')
const toast = () => document.querySelector('.gt-toast')
const fields = () => panel().findAll('[data-field-path]').map((x) => x.attributes('data-field-path'))
const field = (at: string) => panel().get<HTMLElement>(`[data-field-path="${at}"]`).element
const rows = (at: string) => [...field(at).querySelectorAll('li')].map((x) => x.textContent!.trim())
const dialog = () => [...document.querySelectorAll<HTMLElement>('[role="dialog"]')].find((d) => d.textContent!.includes('Add component'))
const layer = (name: string) => w.findAll('[role="treeitem"]').find((x) => x.get('[class*="__label"]').text() === name)!
const chosenLayer = () => w.get('[role="treeitem"][aria-selected="true"] [class*="__label"]').text()
const clickLayer = (name: string) => layer(name).get('[class*="__row"]').trigger('click')

const PAGE = `page · ${TITLE}`
const CARD1 = `card · ${band(1).name}`
const CARD2 = `card · ${band(2).name}`
const HERO = `hero · ${band(0).name}`

describe('Layers (US-R112)', () => {
  it('shows the document and its components as a tree, named by their title fields (AC-3, AC-6)', async () => {
    await open()
    expect(w.get('[role="tree"]').attributes('aria-label')).toBe('Layers')
    expect(w.findAll('[role="treeitem"]').map((x) => [x.get('[class*="__label"]').text(), x.attributes('aria-level')])).toEqual([
      [PAGE, '1'], [HERO, '2'], [expect.stringContaining('button · '), '3'], ['grid', '2'], [CARD1, '3'], [CARD2, '3'], ['prose', '2'], ['gone', '2'],
    ])
    expect(chosenLayer()).toBe(PAGE)
  })

  it('selects in the panel and the lists with one click, the card and not the grid (AC-3, AC-4, AC-5)', async () => {
    await open()
    await clickLayer('grid')
    expect(heading()).toBe('grid')
    expect(field('body').querySelector('[aria-current]')!.textContent!.trim()).toBe('grid')
    await clickLayer(CARD1)
    expect(heading()).toBe('card')
    expect(chosenLayer()).toBe(CARD1)
    await clickLayer(PAGE)
    expect(panel().find('nav').exists()).toBe(false)
  })

  it('goes with the arrow keys and Enter (AC-7)', async () => {
    await open()
    const key = (k: string) => {
      document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }))
      return flushPromises()
    }
    ;(layer(PAGE).element as HTMLElement).focus()
    await key('ArrowDown')
    expect(panel().find('nav').exists()).toBe(false) // moving is not selecting
    await key('Enter')
    expect(heading()).toBe('hero')
    await key('ArrowRight')
    await key('Enter')
    expect(heading()).toBe('button')
    expect(document.activeElement!.getAttribute('role')).toBe('treeitem')
  })

  it('stays open when a component is chosen, closes by its arrow, and opens for what is selected elsewhere', async () => {
    const { editor } = await open()
    await clickLayer('grid')
    await clickLayer('grid')
    await layer('grid').trigger('keydown', { key: 'Enter' })
    expect(layer('grid').attributes('aria-expanded')).toBe('true')
    await flushPromises()
    await layer('grid').get('[class*="__toggle"]').trigger('click')
    await flushPromises()
    expect(layer('grid').attributes('aria-expanded')).toBe('false')
    editor.select('card2')
    await flushPromises()
    expect(chosenLayer()).toBe(CARD2)
  })
})

describe('the panel (US-R113)', () => {
  it('shows the path, the name and what can be done (AC-1)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    expect(path()).toBe(`${TITLE} / grid / card`)
    expect(heading()).toBe('card')
    expect(panel().findAll('[role="group"] button').map((b) => b.attributes('aria-label'))).toEqual(['Move up', 'Move down', 'Duplicate', 'Delete'])
  })

  it('goes back up by a part of the path (US-R117 AC-2, AC-4)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    await press('grid', panel().get('nav').element)
    expect(path()).toBe(`${TITLE} / grid`)
    await press(TITLE, panel().get('nav').element)
    expect(fields()).toEqual(['lead', 'footer', 'body'])
  })

  it('shows the fields with their help, and marks the required one (AC-2, AC-10)', async () => {
    const { editor } = await open()
    expect(field('lead').textContent).toContain('Shown in search results')
    editor.select('hero')
    await flushPromises()
    expect(fields()).toEqual(['body.0.headline', 'body.0.buttons', 'body'])
    const star = (path: string) => field(path).querySelector('.rz-field__label .gt-input-label__required')
    expect(star('body.0.headline')).not.toBeNull()
    expect(field('body.0.headline').querySelector('input')!.getAttribute('aria-required')).toBe('true')
    expect(star('body.0.buttons')).toBeNull()
  })

  it('makes a published page changed, and keeps the other values (AC-3)', async () => {
    const { ed, editor } = await open()
    editor.select('hero')
    await flushPromises()
    await panel().get('[data-field-path="body.0.headline"] input').setValue(text(3))
    expect(ed.dirty.value).toBe(true)
    expect((editor.body.value.body as Component[])[0]).toEqual({ ...(pageBody().body as Component[])[0], headline: text(3) })
  })

  it('has a tab per group, and opens the tab of a field selected elsewhere (AC-5)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    expect(panel().findAll('[role="tab"]').map((x) => x.text())).toEqual(['Content', 'SEO'])
    editor.selectPath('body.1.items.0.seo')
    await flushPromises()
    expect(fields()).toEqual(['body.1.items.0.seo', 'body'])
  })

  it('shows a field when the one it waits for is filled in (AC-6)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    expect(fields()).not.toContain('body.1.items.0.link_text')
    await panel().get('[data-field-path="body.1.items.0.link"] input').setValue(text(1))
    expect(fields()).toContain('body.1.items.0.link_text')
  })

  it('shows and changes a translated value in the language being edited (AC-7, US-R120 AC-2)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    const title = () => panel().get<HTMLInputElement>('[data-field-path="body.1.items.0.title"] input')
    expect(title().element.value).toBe(band(1).name)
    useContentLanguages().language.value = 'en'
    await flushPromises()
    expect(title().element.value).toBe('') // not written yet: empty, not the Danish (US-R120 AC-4)
    await title().setValue(text(4))
    expect(editor.selected.value!.component.title).toEqual({ da: band(1).name, en: text(4) })
  })

  it('lists the components of the page at the bottom, whatever is selected (AC-8)', async () => {
    const { editor } = await open()
    for (const key of ['', 'card1']) {
      editor.select(key)
      await flushPromises()
      expect(fields().at(-1)).toBe('body')
      expect(field('body').textContent).toContain(`Body of ${TITLE}`)
      expect(rows('body')).toEqual([HERO, 'grid', 'prose', expect.stringMatching(/^gone\s*unknown component/)])
      expect(named('Add component', field('body'))).toBeDefined()
    }
  })

  it('makes the field with the cursor the selected one', async () => {
    const { editor } = await open()
    editor.select('hero')
    await flushPromises()
    panel().get<HTMLElement>('[data-field-path="body.0.headline"] input').element.focus()
    expect(editor.selectedPath.value).toBe('body.0.headline')
    await flushPromises()
    expect(field('body.0.headline').classList).toContain('rz-field--on')
  })
})

describe('Add component (US-R115)', () => {
  it('offers one button per allowed component, adds the chosen one and shows it (AC-1, AC-2, AC-3)', async () => {
    await open()
    await press('Add component', field('body'))
    expect(dialog()!.textContent).toContain('Allowed in body')
    for (const name of ['hero', 'grid', 'prose']) expect(named(name, dialog())).toBeDefined()
    expect(named('card', dialog())).toBeUndefined()
    await press('prose', dialog())
    expect(dialog()).toBeUndefined()
    expect(heading()).toBe('prose')
    expect(rows('body')).toHaveLength(5)
    await vi.waitFor(() => expect(document.activeElement!.getAttribute('role')).toBe('textbox'))
    expect(document.activeElement!.closest('[data-field-path]')).toBe(field('body.4.text'))
  })

  it.each([
    ['Cancel', () => press('Cancel', dialog())],
    ['Esc', async () => {
      dialog()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
      await flushPromises()
    }],
  ])('closes with %s and adds nothing (AC-5)', async (_how, close) => {
    const { ed } = await open()
    await press('Add component', field('body'))
    await close()
    expect(dialog()).toBeUndefined()
    expect(ed.dirty.value).toBe(false)
  })

  it('says why a full list, and one that allows nothing, offers none (AC-6, AC-7)', async () => {
    const { editor } = await open()
    editor.select('grid')
    await flushPromises()
    const items = 'body.1.items'
    await press('Add component', field(items))
    await press('card', dialog())
    editor.select('grid')
    await flushPromises()
    expect(rows(items)).toHaveLength(3)
    expect(named('Add component', field(items))).toBeUndefined()
    expect(field(items).textContent).toContain('At most 3 components')
    expect(named('Add component', field('body.1.extras'))).toBeUndefined()
    expect(field('body.1.extras').textContent).toContain('No components are allowed here')
  })

  it('fills the empty place of a single component, which then takes no more (US-R117 AC-5)', async () => {
    const { editor } = await open()
    await press('Add component', field('footer'))
    expect(dialog()!.textContent).toContain('Allowed in footer')
    await press('card', dialog())
    expect(path()).toBe(`${TITLE} / card`)
    editor.select('')
    await flushPromises()
    expect(rows('footer')).toEqual(['card'])
    expect(named('Add component', field('footer'))).toBeUndefined()
  })
})

describe('nested components (US-R117)', () => {
  it('are listed in their field, and one click goes in (AC-1, AC-2)', async () => {
    const { editor } = await open()
    editor.select('grid')
    await flushPromises()
    expect(rows('body.1.items')).toEqual([CARD1, CARD2])
    await press(CARD1, field('body.1.items'))
    expect(path()).toBe(`${TITLE} / grid / card`)
    expect(fields()[0]).toBe('body.1.items.0.title')
  })

  it('are added inside the field (AC-3)', async () => {
    const { editor } = await open()
    editor.select('hero')
    editor.remove()
    editor.select('grid')
    await flushPromises()
    await press('Add component', field('body.0.items'))
    await press('card', dialog())
    expect(path()).toBe(`${TITLE} / grid / card`)
  })
})

describe('the buttons (US-R116)', () => {
  it('move, and are off at the ends; the cursor stays on one that works (AC-1)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    expect(named('Move up')!.disabled).toBe(true)
    expect(named('Move down')!.disabled).toBe(false)
    await press('Move down')
    expect(named('Move down')!.disabled).toBe(true)
    expect(document.activeElement).toBe(named('Move up'))
    editor.select('grid')
    await flushPromises()
    expect(rows('body.1.items')).toEqual([CARD2, CARD1])
  })

  it('duplicate, and show the copy (AC-2)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    await press('Duplicate')
    expect(editor.selected.value).toMatchObject({ index: 1, component: { title: { da: band(1).name } } })
    expect(w.findAll('[role="treeitem"]').filter((x) => x.get('[class*="__label"]').text() === CARD1)).toHaveLength(2)
  })

  it('delete says what went, with Undo beside it (AC-3, AC-6)', async () => {
    const { editor } = await open()
    editor.select('grid')
    await flushPromises()
    await press('Delete')
    expect(toast()!.textContent).toContain('Deleted grid and 2 components inside it')
    expect(toast()!.getAttribute('role')).toBe('status')
    expect(document.activeElement).toBe(panel().element) // the document has no Delete to go to
    await press('Undo', toast()!)
    expect(editor.body.value).toEqual(pageBody())
    expect(heading()).toBe('grid')
    expect(document.activeElement).toBe(named('Delete'))
    expect(toast()).toBeNull()
  })

  it('take Undo away when it would undo something else, and when the page is left', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    await press('Delete')
    expect(toast()!.textContent).toContain('Deleted card')
    expect(document.activeElement).toBe(named('Delete')) // of the grid it was in
    editor.setField('columns', 2)
    await flushPromises()
    expect(toast()).toBeNull()
    editor.remove()
    await flushPromises()
    expect(toast()).not.toBeNull()
    w.unmount()
    await flushPromises()
    await open()
    expect(toast()).toBeNull()
  })

  it('name themselves in a tooltip (GTIconButton)', async () => {
    const { editor } = await open()
    editor.select('card1')
    await flushPromises()
    named('Duplicate')!.focus()
    await flushPromises()
    expect(panel().get('[role="tooltip"]').text()).toBe('Duplicate')
  })

  it('say under themselves why a limit stops them (AC-4)', async () => {
    const { editor } = await open()
    editor.select('card1')
    editor.remove()
    editor.select('card2')
    await flushPromises()
    await press('Delete')
    expect(panel().get('[role="alert"]').text()).toBe('At least 1 component is needed')
    expect(heading()).toBe('card')
    editor.select('buy')
    await flushPromises()
    await press('Duplicate')
    expect(panel().get('[role="alert"]').text()).toBe('At most 1 component')
  })
})

describe('a Viewer (US-R113 AC-9, US-R118 AC-8)', () => {
  it('goes everywhere and changes nothing', async () => {
    const { editor } = await open({ canEdit: ref(false) })
    const controls = () => panel().findAll<HTMLInputElement>('input, textarea, select').map((x) => x.element)
    for (const name of [PAGE, HERO, CARD1]) {
      await clickLayer(name)
      await flushPromises()
      expect(controls().length).toBeGreaterThan(0)
      expect(controls().every((x) => x.matches(':disabled'))).toBe(true)
      for (const act of ['Add component', 'Move up', 'Move down', 'Duplicate', 'Delete']) expect(named(act, panel().element)).toBeUndefined()
    }
    await press('grid', field('body'))
    expect(heading()).toBe('grid')
    expect(field('body.1.extras').textContent).toContain('No components yet')
    expect(editor.selectedKey.value).toBe('grid')
  })

  it('reads rich text without the toolbar, and cannot type in it', async () => {
    const canEdit = ref(false)
    const { editor } = await open({ canEdit })
    editor.select('prose')
    await flushPromises()
    const prose = field('body.2.text')
    expect(prose.textContent).toContain(text(1))
    expect(prose.querySelector('[contenteditable="true"]')).toBeNull()
    expect(prose.querySelector('[aria-label="Bold"]')).toBeNull()
    canEdit.value = true
    await flushPromises()
    expect(prose.isConnected ? prose.querySelector('[aria-label="Bold"]') : field('body.2.text').querySelector('[aria-label="Bold"]')).not.toBeNull()
  })
})

describe('the mark of an empty required field (US-R132 AC-2)', () => {
  const marked = () => panel().findAll('.rz-field__missing').map((m) => (m.element.closest('[data-field-path]') as HTMLElement).dataset.fieldPath)
  it('goes when the field is filled in', async () => {
    const body = pageBody()
    delete (body.body as Component[])[0]!.headline
    const { editor } = await open({ body }, true)
    editor.select('hero')
    await flushPromises()
    expect(marked()).toEqual(['body.0.headline'])
    await panel().get('[data-field-path="body.0.headline"] input').setValue(text(0))
    expect(marked()).toEqual([])
  })

  it('is on the empty place of a single component with a required field in it: publishing takes it as one with nothing filled in', async () => {
    const content: Model = { ...model, fields: [{ name: 'top', type: 'component', component: 'hero' }, { name: 'end', type: 'component', component: 'card' }] }
    await open({ body: {}, content }, true)
    expect(marked()).toEqual(['top'])
  })
})

describe('what a page points to (US-R235)', () => {
  it('is read in one call when the page opens, also for the components that are not on screen', async () => {
    tree.mockClear()
    tree.mockResolvedValue([treePage(1)])
    const content: Model = {
      fields: [{ name: 'band', type: 'reference', refs: ['page'] }, { name: 'body', type: 'blocks', allow: ['teaser'] }],
      components: [{ name: 'teaser', fields: [{ name: 'to', type: 'link' }] }],
    }
    const teaser = (key: string, target: string) => ({ _type: 'teaser', _key: key, to: { kind: 'page', target } })
    const { editor } = await open({ content, body: { band: pageId(1), body: [teaser('a', pageId(2)), teaser('b', pageId(1))] } })
    expect(tree.mock.calls).toEqual([[{ ids: [pageId(1), pageId(2)], globals: true }]])
    expect(panel().text()).toContain(treePage(1).title)
    editor.select('a')
    await flushPromises()
    expect(panel().text()).toContain('Deleted page')
    expect(tree).toHaveBeenCalledOnce()
  })

  it('is saved as it is written, before Use address is pressed, and taken back by Undo', async () => {
    const content: Model = { fields: [{ name: 'to', type: 'link', linkKinds: ['url'] }], components: [] }
    const { ed, api, editor } = await open({ content, body: {} })
    await press('To: Choose a link')
    expect(ed.dirty.value).toBe(false)
    const box = panel().get<HTMLInputElement>('.tp input')
    await box.setValue('example.c')
    await box.setValue('example.com')
    expect(ed.dirty.value).toBe(true)
    await ed.save()
    expect(api.saveDraft).toHaveBeenCalledWith('d1', expect.objectContaining({ body: { to: { kind: 'url', target: 'https://example.com' } } }))
    expect(box.element.value).toBe('example.com')
    expect(document.activeElement).toBe(box.element)
    useEditorHistory(ed, editor).keys.undo()
    await flushPromises()
    expect(ed.current.value.body.to).toBeUndefined()
    expect(box.element.value).toBe('')
  })
})
