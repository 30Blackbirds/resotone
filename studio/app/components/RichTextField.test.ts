// The rich text box (US-R118): what the field allows in the toolbar, the text
// alone for a Viewer, links and images; and it shows what changes outside it
// (US-R122), leaving the cursor alone while its own typing comes back.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { cloneJson } from '~/utils/cloneJson'
import type { Obj } from '~/utils/richText/portableText'
import { band, richText, text } from '../../test/fake'
import { pageId, treePage } from '../../test/pages'

vi.mock('~/utils/telemetry', () => ({ track: vi.fn() }))
stubNuxt()
const FILE = { id: 'a1', filename: 'cover.png', mime: 'image/png', kind: 'image', alt: band(1).name }
const findDocuments = async () => ({ documents: [treePage(0)], total: 1 })
vi.stubGlobal('useResonans', () => ({ editor: { tree: async () => [], findDocuments }, getAsset: async () => FILE, patchAsset: vi.fn(), listAssets: async () => ({ rules: {} }) }))
const pick = vi.fn(async (_: object) => [FILE] as object[] | null)
vi.stubGlobal('useMediaOverlay', () => ({ open: pick }))
vi.stubGlobal('useAssetPictures', () => () => '')
vi.stubGlobal('useInstallation', () => ({ info: { value: { defaultLocale: 'en' } } }))
// jsdom lays nothing out, and the editor asks where the cursor is to scroll to it.
Range.prototype.getClientRects = () => [] as unknown as DOMRectList
Range.prototype.getBoundingClientRect = () => new DOMRect()
const RichTextField = (await import('./RichTextField.vue')).default

let w: VueWrapper
beforeEach(() => resetNuxt())
afterEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
})
async function open(props: Obj) {
  w = mount(RichTextField, { props: props as never, attrs: { 'aria-labelledby': 'name' }, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
}
const box = () => w.get<HTMLElement>('[role="textbox"]')
const tools = () => w.findAll('.gt-rich-text__toolbar button, .gt-rich-text__toolbar select').map((x) => x.attributes('aria-label') ?? x.text())
const tool = (name: string) => w.get(`.gt-rich-text__toolbar [aria-label="${name}"]`)
const sent = () => w.emitted('update:modelValue') as [Obj[] | undefined][] | undefined
const latest = () => sent()!.at(-1)![0]!
type TipTap = { commands: { setTextSelection: (p: unknown) => void; insertContent: (s: string) => void; selectAll: () => void }; state: { selection: { from: number } } }
const editor = () => (box().element as unknown as { editor: TipTap }).editor
const inDialog = (sel: string) => document.body.querySelector<HTMLInputElement>(`[role="dialog"] ${sel}`)!
const button = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find((b) => b.textContent!.trim() === name)!

describe('what is on screen', () => {
  const [first, typed] = [richText(text(0)), richText(text(1))]
  it('does not change a text by showing it', async () => {
    await open({ modelValue: first })
    expect(box().text()).toBe(text(0))
    expect(box().attributes('aria-labelledby')).toBe('name')
    await w.setProps({ readonly: true })
    await w.setProps({ readonly: false })
    expect(sent()).toBeUndefined()
  })

  it('keeps the cursor while typing comes back, and follows an undo and a redo', async () => {
    await open({ modelValue: first })
    editor().commands.setTextSelection(4)
    editor().commands.insertContent('x')
    const now = latest()
    expect((now[0]!.children as Obj[])[0]!.text).toBe(`${text(0).slice(0, 3)}x${text(0).slice(3)}`)
    await w.setProps({ modelValue: cloneJson(now) as never })
    expect(editor().state.selection.from).toBe(5)
    await w.setProps({ modelValue: first as never })
    expect(box().text()).toBe(text(0))
    await w.setProps({ modelValue: typed as never })
    expect(box().text()).toBe(text(1))
    await w.setProps({ modelValue: undefined })
    expect(box().text()).toBe('')
    expect(sent()).toHaveLength(1)
  })

  it('is read without a toolbar by a Viewer', async () => {
    await open({ modelValue: first, readonly: true })
    expect(box().text()).toBe(text(0))
    expect(box().attributes('contenteditable')).toBe('false')
    expect(tools()).toEqual([])
  })

  it('says so when what is stored is no rich text, and leaves it', async () => {
    await open({ modelValue: { type: 'doc' } })
    expect(w.text()).toContain('in a form Studio cannot show')
    expect(sent()).toBeUndefined()
  })
})

describe('the toolbar', () => {
  it('has what the field allows and nothing else', async () => {
    const all = ['Heading', 'Bold', 'Italic', 'Link', 'Bulleted list', 'Numbered list', 'Quote', 'Image']
    await open({ modelValue: undefined })
    expect(tools()).toEqual(all)
    w.unmount()
    await open({ modelValue: undefined, formatting: ['boldItalic'] })
    expect(tools()).toEqual(['Bold', 'Italic'])
    w.unmount()
    await open({ modelValue: undefined, formatting: ['headings', 'boldItalic', 'links', 'lists'] })
    expect(tools()).toEqual(all.slice(0, 6))
  })

  it('makes bold text, a heading, a list and a quote', async () => {
    await open({ modelValue: richText(text(0)) })
    editor().commands.selectAll()
    await tool('Bold').trigger('click')
    expect((latest()[0]!.children as Obj[])[0]!.marks).toEqual(['strong'])
    expect(tool('Bold').attributes('aria-pressed')).toBe('true')
    await tool('Heading').setValue('h2')
    expect(latest()[0]).toMatchObject({ _key: 'b0', style: 'h2' })
    await tool('Numbered list').trigger('click')
    expect(latest()[0]).toMatchObject({ style: 'normal', listItem: 'number', level: 1 })
    await tool('Quote').trigger('click')
    expect(latest()[0]).toMatchObject({ style: 'blockquote' })
    expect(latest()[0]).not.toHaveProperty('listItem')
  })

  it('offers to take away formatting the field does not allow, and keeps the words', async () => {
    await open({ modelValue: [{ ...richText(text(0))[0], style: 'h2' }], formatting: ['boldItalic'] })
    expect(tools()).toContain('Remove formatting that is not allowed')
    expect(box().find('h2').exists()).toBe(true)
    await w.findAll('.gt-rich-text__toolbar button').at(-1)!.trigger('click')
    expect(latest()).toEqual(richText(text(0)))
    expect(tools()).toEqual(['Bold', 'Italic'])
  })
})

describe('a link', () => {
  const linkOf = (v: Obj[]) => (v[0]!.markDefs as Obj[])[0]
  it('goes to a page, which is kept by its id', async () => {
    await open({ modelValue: richText(text(0)), formatting: ['links'] })
    expect(tool('Link').attributes('disabled')).toBeDefined()
    editor().commands.setTextSelection({ from: 1, to: 4 })
    await flushPromises()
    await tool('Link').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(inDialog('input[type="url"]')) // to write in at once
    button('Page').click()
    await flushPromises()
    document.body.querySelector<HTMLElement>('[role="option"]')!.click()
    await flushPromises()
    button('Save link').click()
    await flushPromises()
    expect(linkOf(latest())).toEqual({ _type: 'link', _key: expect.any(String), kind: 'page', target: pageId(0) })
    expect((latest()[0]!.children as Obj[])[0]).toMatchObject({ text: text(0).slice(0, 3), marks: [linkOf(latest())!._key] })
  })

  it('takes an address, never one that runs something, and can be removed', async () => {
    const stored = [{ ...richText('x')[0], markDefs: [{ _type: 'link', _key: 'l', href: 'https://example.com', note: 1 }], children: [{ _type: 'span', _key: 's', text: 'words', marks: ['l'] }] }]
    await open({ modelValue: stored })
    editor().commands.setTextSelection(3)
    await flushPromises()
    await tool('Link').trigger('click')
    await flushPromises()
    expect(inDialog('[role="group"] b').textContent).toBe('https://example.com')
    // What is written is used by Save link, without Use address first.
    inDialog('[data-choose]').click()
    await flushPromises()
    const type = async (v: string) => {
      inDialog('input[type="url"]').value = v
      inDialog('input[type="url"]').dispatchEvent(new Event('input'))
      button('Save link').click()
      await flushPromises()
    }
    await type('javascript:alert(1)')
    expect(inDialog('[role="alert"]').textContent).toContain('https://')
    expect(sent()).toBeUndefined()
    await type('example.org/a')
    expect(linkOf(latest())).toEqual({ _type: 'link', _key: 'l', note: 1, kind: 'url', target: 'https://example.org/a' })
    await tool('Link').trigger('click')
    await flushPromises()
    button('Remove link').click()
    await flushPromises()
    expect(latest()[0]).toMatchObject({ markDefs: [], children: [{ text: 'words', marks: [] }] })
  })

  it('is saved by Save link alone, not by a button that chooses what it goes to', async () => {
    const stored = [{ ...richText('x')[0], markDefs: [{ _type: 'link', _key: 'l', kind: 'url', target: 'https://example.com' }], children: [{ _type: 'span', _key: 's', text: 'words', marks: ['l'] }] }]
    await open({ modelValue: stored })
    editor().commands.setTextSelection(3)
    await flushPromises()
    await tool('Link').trigger('click')
    await flushPromises()
    const submit = vi.fn()
    inDialog('form').addEventListener('submit', submit)
    const named = (name: string) => [...inDialog('form').querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent!.trim()) === name)!
    for (const name of ['Change https://example.com', 'Page', 'Web address', 'Use address', 'Change https://example.com', 'Cancel', 'Remove https://example.com', 'Link to: Choose a link', 'Page', 'Cancel']) {
      named(name).click()
      await flushPromises()
      expect(document.querySelector('[role="alert"]'), name).toBeNull()
    }
    expect(submit).not.toHaveBeenCalled()
    expect(sent()).toBeUndefined()
  })
})

describe('an image', () => {
  it('is chosen in Media, kept by its id and shown with its alt text', async () => {
    await open({ modelValue: richText(text(0)), formatting: ['images'] })
    await tool('Image').trigger('click')
    await flushPromises()
    expect(pick).toHaveBeenCalledWith({ kinds: ['image'] })
    expect(latest().map((b) => b._type)).toEqual(['block', 'image', 'block'])
    expect(latest()[1]).toEqual({ _type: 'image', _key: expect.any(String), asset: 'a1' })
    expect(box().text()).toContain('cover.png')
    expect(box().text()).toContain(band(1).name)
  })

  it('and anything Studio does not know is a box that is not edited', async () => {
    await open({ modelValue: [...richText(text(0)), { _type: 'quiz', _key: 'q', of: [1] }] })
    expect(w.get('.rt__object').text()).toContain('quiz')
    expect(w.get('.rt__object').attributes('contenteditable')).toBe('false')
  })
})
