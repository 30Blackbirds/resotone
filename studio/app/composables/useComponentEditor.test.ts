// What an editor does to components, on a real draft with its undo (US-R112 to
// US-R117).
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, readonly, ref, shallowRef, toRaw } from 'vue'
import { model, openPage, pageBody } from '~/test/componentPage'
import { stubNuxt } from '~/test/nuxt'
import type { Component } from '~/utils/editor/componentTree'
import { band, text } from '../../test/fake'

const track = vi.hoisted(() => vi.fn())
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()
Object.entries({ computed, readonly, ref, shallowRef, toRaw }).forEach(([k, v]) => vi.stubGlobal(k, v))
beforeEach(() => track.mockClear())

type Opened = Awaited<ReturnType<typeof openPage>>
const keys = ({ editor }: Opened) => editor.places.value.map((p) => p.key)
const slot = ({ editor }: Opened, path: string) => editor.places.value.find((p) => p.slot.path === path)!.slot
/** The list of cards of a grid, before there is anything in it. */
const slotOf = (content: typeof model, path: string) => ({ field: content.components.find((c) => c.name === 'grid')!.fields[0]!, path })
const ORDER = ['hero', 'buy', 'grid', 'card1', 'card2', 'prose', 'gone']

describe('the selection', () => {
  it('is a component by its key, and stays on it when it moves (US-R112)', async () => {
    const p = await openPage()
    p.editor.select('card2')
    expect(p.editor.selectedPath.value).toBe('body.1.items.1')
    p.editor.move(-1)
    expect(p.editor.selectedKey.value).toBe('card2')
    expect(p.editor.selectedPath.value).toBe('body.1.items.0')
    expect(p.editor.trail.value.map((x) => x.key)).toEqual(['grid', 'card2'])
  })

  it('ignores a key no component has (US-R112 AC-8)', async () => {
    const { editor } = await openPage()
    editor.select('hero')
    editor.select('site-menu')
    expect(editor.selectedKey.value).toBe('hero')
  })

  it('takes the innermost component on a path, with the field (US-R112 AC-4)', async () => {
    const { editor } = await openPage()
    editor.selectPath('body.1.items.0.title')
    expect(editor.selectedKey.value).toBe('card1')
    expect(editor.selectedPath.value).toBe('body.1.items.0.title')
    editor.selectPath('lead')
    expect(editor.selected.value).toBeUndefined()
    expect(editor.selectedPath.value).toBe('lead')
  })

  it('is the empty place when a path goes into a component that is not there', async () => {
    const { editor } = await openPage()
    editor.selectPath('footer.title')
    expect(editor.selectedPath.value).toBe('footer')
    editor.selectPath('body.1.extras.0.title')
    expect(editor.selectedKey.value).toBe('grid')
    expect(editor.selectedPath.value).toBe('body.1.extras')
  })

  it('follows the cursor within the component, and not into another', async () => {
    const { editor } = await openPage()
    editor.select('card1')
    editor.pickField('body.1.items.0.link')
    expect(editor.selectedPath.value).toBe('body.1.items.0.link')
    editor.pickField('body.0.headline')
    expect(editor.selectedPath.value).toBe('body.1.items.0.link')
  })

  it('is the document when undo takes the selected component away', async () => {
    const p = await openPage()
    p.editor.add(slot(p, 'body'), 'prose')
    p.ed.undo()
    expect(p.editor.selected.value).toBeUndefined()
    expect(p.editor.selectedPath.value).toBeNull()
  })

  it('reports the component by name only', async () => {
    const { editor } = await openPage()
    editor.select('card1')
    editor.select('card1')
    expect(track.mock.calls).toEqual([['editor.component_selected', { component: 'card' }]])
  })
})

describe('adding (US-R115)', () => {
  it('puts the new one right after the selected one, and selects it', async () => {
    const p = await openPage()
    p.editor.select('hero')
    p.editor.add(slot(p, 'body'), 'prose')
    const added = p.editor.selectedKey.value
    expect(keys(p)).toEqual(['hero', 'buy', added, 'grid', 'card1', 'card2', 'prose', 'gone'])
    expect(p.editor.selected.value!.component._type).toBe('prose')
    expect(track).toHaveBeenLastCalledWith('editor.component_added', { component: 'prose' })
  })

  it('fills in the defaults of what is added, at every depth, and nothing later (US-R222)', async () => {
    const content = structuredClone(model)
    const fields = (name: string) => content.components.find((c) => c.name === name)!.fields
    fields('grid').push({ name: 'columns', type: 'number', default: 2 })
    fields('card').push({ name: 'badge', type: 'string', default: text(2) })
    content.fields[1]!.allow!.push('card')
    const p = await openPage({ content, body: {} })
    p.editor.add({ field: content.fields[1]!, path: 'body' }, 'grid')
    p.editor.add(slotOf(content, 'body.0.items'), 'card')
    p.editor.add({ field: content.fields[2]!, path: 'footer' }, 'card')
    expect(p.ed.current.value.body).toMatchObject({ body: [{ _type: 'grid', columns: 2, items: [{ _type: 'card', badge: text(2) }] }], footer: { _type: 'card', badge: text(2) } })
    p.editor.setField('badge', undefined)
    p.editor.setField('link', 'x')
    expect(p.ed.current.value.body.footer).not.toHaveProperty('badge')
  })

  it('counts a component as selected in the list around it too', async () => {
    const p = await openPage()
    p.editor.select('card1')
    p.editor.add(slot(p, 'body'), 'prose')
    expect(keys(p).indexOf(p.editor.selectedKey.value)).toBe(ORDER.indexOf('prose'))
  })

  it('puts it last when nothing in that list is selected', async () => {
    const p = await openPage()
    p.editor.select('grid')
    p.editor.add(slot(p, 'body.1.items'), 'card')
    expect(keys(p)).toEqual(['hero', 'buy', 'grid', 'card1', 'card2', p.editor.selectedKey.value, 'prose', 'gone'])
  })

  it('offers what the field allows, and adds nothing else (AC-2)', async () => {
    const p = await openPage()
    expect(p.editor.offer(slot(p, 'body'))).toEqual({ names: ['hero', 'grid', 'prose'], why: '' })
    p.editor.add(slot(p, 'body'), 'card')
    expect(keys(p)).toEqual(ORDER)
  })

  it('says why it offers nothing (AC-6, AC-7)', async () => {
    const p = await openPage()
    const items = slot(p, 'body.1.items')
    p.editor.add(items, 'card')
    expect(p.editor.offer(items)).toEqual({ names: [], why: 'At most 3 components' })
    expect(p.editor.offer(slot(p, 'body.0.buttons'))).toEqual({ names: [], why: 'At most 1 component' })
    const extras = model.components.find((c) => c.name === 'grid')!.fields[1]!
    expect(p.editor.offer({ field: extras, path: 'body.1.extras' })).toEqual({ names: [], why: 'No components are allowed here' })
    p.editor.add(items, 'card')
    expect(p.editor.places.value.filter((x) => x.slot.path === items.path)).toHaveLength(3)
  })
})

describe('moving, duplicating and deleting (US-R116)', () => {
  it('moves up and down as one undo step each, and does nothing at the ends', async () => {
    const p = await openPage()
    p.editor.select('hero')
    p.editor.move(-1)
    expect(p.ed.canUndo.value).toBe(false)
    p.editor.move(1)
    expect(keys(p).slice(0, 4)).toEqual(['grid', 'card1', 'card2', 'hero'])
    p.ed.undo()
    expect(keys(p)).toEqual(ORDER)
    p.editor.select('gone')
    p.ed.redo()
    expect(p.editor.selected.value!.index).toBe(3)
    p.editor.move(1)
    p.ed.undo()
    expect(keys(p)).toEqual(ORDER)
  })

  it('duplicates with every value, right after it, with keys of its own, and selects the copy (AC-2)', async () => {
    const p = await openPage()
    p.editor.select('hero')
    p.editor.duplicate()
    const [hero, copy] = p.editor.body.value.body as Component[]
    expect(copy!.headline).toBe(hero!.headline)
    expect((copy!.buttons as Component[])[0]!.text).toBe((hero!.buttons as Component[])[0]!.text)
    expect(new Set(keys(p)).size).toBe(ORDER.length + 2)
    expect(p.editor.selectedKey.value).toBe(copy!._key)
    p.ed.undo()
    expect(keys(p)).toEqual(ORDER)
    p.ed.redo()
    expect(keys(p)).toHaveLength(ORDER.length + 2)
  })

  it('stops a duplicate past Most, and says why until something else is done (AC-4)', async () => {
    const p = await openPage()
    p.editor.select('buy')
    p.editor.duplicate()
    expect(keys(p)).toEqual(ORDER)
    expect(p.ed.canUndo.value).toBe(false)
    expect(p.editor.blocked.value).toBe('At most 1 component')
    p.editor.select('hero')
    expect(p.editor.blocked.value).toBe('')
  })

  it('stops a delete past Fewest (AC-4)', async () => {
    const p = await openPage()
    p.editor.select('card1')
    p.editor.remove()
    p.editor.select('card2')
    p.editor.remove()
    expect(p.editor.blocked.value).toBe('At least 1 component is needed')
    expect(keys(p)).toContain('card2')
    p.editor.setField('link', text(0))
    expect(p.editor.blocked.value).toBe('')
  })

  it.each([
    ['prose', 'Deleted prose', ''],
    ['hero', 'Deleted hero and 1 component inside it', ''],
    ['grid', 'Deleted grid and 2 components inside it', ''],
    ['buy', 'Deleted button', 'hero'],
  ])('deletes %s with what is inside, says so, and takes it back (AC-3, AC-6)', async (key, says, then) => {
    const p = await openPage()
    p.editor.select(key)
    p.editor.remove()
    expect(keys(p)).not.toContain(key)
    expect(p.editor.deleted.value).toBe(says)
    expect(p.editor.selectedKey.value).toBe(then)
    p.editor.undoDelete()
    expect(p.editor.body.value).toEqual(pageBody())
    expect(p.editor.selectedKey.value).toBe(key)
    expect(p.editor.deleted.value).toBe('')
  })

  it('offers the Undo of a delete until anything else changes, the title too', async () => {
    const p = await openPage()
    p.editor.select('prose')
    p.editor.remove()
    p.editor.select('hero')
    await p.ed.save()
    expect(p.editor.deleted.value).toBe('Deleted prose')
    p.ed.setMeta('title', band(3).name)
    expect(p.editor.deleted.value).toBe('')
    p.editor.undoDelete()
    expect(p.ed.current.value.title).toBe(band(3).name)
  })
})

describe('a field of the selected component', () => {
  it('is set in it, and typing in a row is one undo step', async () => {
    const p = await openPage()
    p.editor.select('hero')
    p.editor.setField('headline', 'a')
    p.editor.setField('headline', 'ab')
    expect(p.editor.selected.value!.component.headline).toBe('ab')
    p.ed.undo()
    expect(p.editor.body.value).toEqual(pageBody())
  })

  it('is the document’s own when nothing is selected', async () => {
    const p = await openPage()
    p.editor.setField('lead', text(2))
    expect(p.editor.body.value.lead).toBe(text(2))
  })
})

describe('a text typed on the page (US-R371)', () => {
  const hero = { ...model.components[0]!, fields: [...model.components[0]!.fields, { name: 'intro', type: 'text' as const }, { name: 'genre', type: 'enum' as const, options: ['jazz', 'rock'] }] }
  const content = { ...model, components: [hero, ...model.components.slice(1)] }

  it('is put in the field, and one step takes it back (AC-2, AC-8)', async () => {
    const p = await openPage()
    p.editor.setTextAt('body.0.headline', text(1))
    p.editor.setTextAt('body.0.headline', text(2))
    p.editor.setTextAt('body.1.items.1.title', text(3))
    const body = p.editor.body.value as { body: [{ headline: string }, { items: { title: unknown }[] }] }
    expect(body.body[0].headline).toBe(text(2))
    expect(body.body[1].items[1]!.title).toEqual({ da: text(3) })
    p.ed.undo()
    p.ed.undo()
    expect(p.editor.body.value).toEqual(pageBody())
    // Said once for each field, without the text.
    expect(track.mock.calls).toEqual([['bridge.text_edited', { type: 'string' }], ['bridge.text_edited', { type: 'string' }]])
  })

  it('is no value when it is emptied, as in the panel', async () => {
    const p = await openPage()
    p.editor.setTextAt('lead', '')
    p.editor.setTextAt('body.1.items.0.title', '')
    expect(p.editor.body.value).not.toHaveProperty('lead')
    expect(p.editor.places.value.find((x) => x.key === 'card1')!.component).not.toHaveProperty('title')
  })

  it('has its line breaks in a field for several lines only', async () => {
    const p = await openPage({ content })
    p.editor.setTextAt('body.0.headline', `${text(0)}\n${text(1)}\r\n\n${text(2)}`)
    p.editor.setTextAt('body.0.intro', `${text(0)}\n${text(1)}`)
    expect(p.editor.places.value[0]!.component).toMatchObject({ headline: [0, 1, 2].map(text).join(' '), intro: `${text(0)}\n${text(1)}` })
  })

  it.each([
    ['a field the document does not have', 'title'],
    ['a field the component does not have', 'body.0.subheading'],
    ['a component that is not there', 'body.9.headline'],
    ['a component that is not there yet', 'footer.title'],
    ['a component the project no longer has', 'body.3.headline'],
    ['a rich text', 'body.2.text'],
    ['a part of a rich text', 'body.2.text.0.children.0.text'],
    ['a choice', 'body.0.genre'],
    ['components', 'body.0.buttons'],
    ['one language of a translated field', 'body.1.items.0.title.en'],
    ['something inside a text', 'body.0.headline.x'],
    ['the name of a component', 'body.0._type'],
  ])('is refused for %s', async (_, path) => {
    const p = await openPage({ content })
    p.editor.setTextAt(path, text(1))
    expect(p.editor.body.value).toEqual(pageBody())
    expect(p.ed.dirty.value).toBe(false)
    expect(track).not.toHaveBeenCalled()
  })
})

it('changes nothing for a Viewer (US-R113 AC-9)', async () => {
  const p = await openPage({ canEdit: ref(false) })
  p.editor.select('card1')
  p.editor.add(slot(p, 'body'), 'prose')
  p.editor.move(1)
  p.editor.duplicate()
  p.editor.remove()
  p.editor.setField('link', text(0))
  p.editor.setTextAt('body.0.headline', text(1))
  expect(p.editor.body.value).toEqual(pageBody())
  expect(p.ed.dirty.value).toBe(false)
})
