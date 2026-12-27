// ⌘Z and ⌘⇧Z with the cursor in a field, and outside one (US-R122 AC-8, AC-9).
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { openPage, pageBody, TITLE } from '~/test/componentPage'
import { resetNuxt, stubNuxt } from '~/test/nuxt'
import { band, text } from '../../test/fake'

const { track } = vi.hoisted(() => ({ track: vi.fn() }))
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()
const { useEditorHistory } = await import('./useEditorHistory')

beforeEach(() => {
  resetNuxt()
  track.mockClear()
  document.body.innerHTML = `
    <div data-field-path="body.0.headline"><input id="headline"><input id="own" data-own-undo></div>
    <div data-field-path="body.1.items.0.title"><input id="title"></div>
    <div data-meta="slug"><input id="slug"></div>
    <textarea id="comment"></textarea><button id="button"></button>`
})
const cursor = (id: string) => document.getElementById(id)!.focus()
/** A page with the headline and the slug changed, in that order. */
async function open() {
  const page = await openPage()
  page.editor.select('hero')
  page.editor.setField('headline', text(2))
  page.ed.setMeta('slug', 'tour')
  const headline = () => (page.editor.body.value.body as { headline: string }[])[0]!.headline
  return { ...page, headline, slug: () => page.ed.current.value.slug, ...useEditorHistory(page.ed, page.editor) }
}

describe('undo with a key', () => {
  it('takes back the typing of the field with the cursor first, then the last change (AC-9)', async () => {
    const p = await open()
    cursor('headline')
    p.keys.undo()
    expect([p.headline(), p.slug()]).toEqual([band(0).name, 'tour'])
    p.keys.undo()
    expect(p.slug()).toBe('home')
    p.keys.redo()
    p.keys.redo()
    expect([p.headline(), p.slug()]).toEqual([text(2), 'tour'])
    expect(track.mock.calls.map(([e]) => e).slice(1)).toEqual(['editor.undo', 'editor.undo', 'editor.redo', 'editor.redo'])
  })

  it('knows the slug and a translated field too', async () => {
    const p = await open()
    p.editor.select('card1')
    p.editor.setField('title', { da: text(3) })
    p.editor.select('hero')
    p.editor.setField('headline', text(4))
    cursor('slug')
    p.keys.undo()
    expect([p.headline(), p.slug()]).toEqual([text(4), 'home'])
    cursor('title')
    p.keys.undo()
    expect(p.headline()).toBe(text(4))
    expect(p.editor.places.value.find((x) => x.key === 'card1')!.component.title).toEqual({ da: band(1).name })
  })

  it('takes back the last change when no field has the cursor (AC-1)', async () => {
    const p = await open()
    cursor('button')
    p.keys.undo()
    expect([p.headline(), p.slug()]).toEqual([text(2), 'home'])
  })

  it.each(['comment', 'own'])('is the browser\'s own in a box whose text is not in the document: %s', async (box) => {
    const p = await open()
    cursor(box)
    expect(p.keys.undo()).toBe(false)
    expect(p.keys.redo()).toBe(false)
    expect(p.slug()).toBe('tour')
  })

  it('takes back what was typed on the page, one step per pause (AC-8)', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    const p = await openPage()
    for (const n of [1, 2]) p.editor.setTextAt('body.0.headline', text(n))
    vi.advanceTimersByTime(1000)
    p.editor.setTextAt('body.0.headline', text(3))
    p.editor.setTextAt('body.1.items.0.title', text(4))
    const h = useEditorHistory(p.ed, p.editor)
    h.undo()
    h.undo()
    expect((p.editor.body.value.body as { headline: string }[])[0]!.headline).toBe(text(2))
    h.undo()
    expect(p.editor.body.value).toEqual(pageBody())
    expect(p.ed.current.value.title).toBe(TITLE)
    vi.useRealTimers()
  })

  it('takes back adding, moving, duplicating and deleting a component (AC-4)', async () => {
    const p = await openPage()
    const h = useEditorHistory(p.ed, p.editor)
    const hero = p.editor.places.value.find((x) => x.key === 'hero')!
    for (const act of [() => p.editor.add(hero.slot, 'prose'), () => p.editor.move(1), () => p.editor.duplicate(), () => p.editor.remove()]) {
      p.editor.select('hero')
      const before = p.editor.body.value
      act()
      expect(p.editor.body.value).not.toEqual(before)
      h.undo()
      expect(p.editor.body.value).toEqual(before)
    }
  })
})
