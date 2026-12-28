// Comments on a component (US-R124); mentions, replies, resolving, editing and
// deleting (US-R128).
import { flushPromises, mount, type DOMWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { Comment, Member } from '~/utils/editor/types'
import { person, text } from '../../../test/fake'

stubNuxt()
const ID = (n: number) => `${n}`.repeat(8) + '-1111-4111-8111-111111111111'
const comment = (id: string, over: Partial<Comment> = {}): Comment => ({
  id, documentId: 'd1', componentKey: 'k1', text: text(0), author: 'u1', authorName: person(0).name, mentions: [], mentionNames: {}, createdAt: new Date().toISOString(), ...over,
})
let stored: Comment[]
let members: Member[]
type Input = { text: string; mentions: string[]; componentKey?: string }
const send = vi.fn(async (_id: string, input: Input) => comment('new', { ...input, authorName: person(1).name }))
const reply = vi.fn(async (to: string, input: Input) => comment('reply', { ...input, parentId: to, authorName: person(1).name }))
const editComment = vi.fn(async (id: string, input: Input) => ({ ...stored.find((c) => c.id === id)!, ...input, editedAt: 'now' }))
const deleteComment = vi.fn(async (_id: string) => {})
const setResolved = vi.fn(async (id: string, on: boolean) => ({ ...stored.find((c) => c.id === id)!, resolvedAt: on ? 'now' : undefined }))
vi.stubGlobal('useResonans', () => ({ editor: { comments: async () => stored, members: async () => members, comment: send, reply, editComment, deleteComment, setResolved } }))
const undo = vi.fn()
vi.mock('~/composables/useUndoToast', () => ({ useUndoToast: () => ({ show: undo }) }))
const CommentsPanel = (await import('./CommentsPanel.vue')).default

// What the page has now: one hero.
const componentName = (key: string) => (key === 'k1' ? 'hero' : undefined)
const nothing = { edit: () => false, delete: () => false, resolve: () => false }
const all = { edit: () => true, delete: () => true, resolve: () => true }
let w: ReturnType<typeof mount<typeof CommentsPanel>>
async function open(componentKey = 'k1', rights = nothing, show?: { id: string }) {
  w = mount(CommentsPanel, { attachTo: document.body, props: { documentId: 'd1', componentKey, componentName, rights, show }, global: { plugins: [plugins], stubs: { transition: true } } })
  await flushPromises()
  return w
}
const items = () => w.findAll('article')
const box = () => w.get<HTMLTextAreaElement>('.cm > form textarea')
const button = () => w.get<HTMLButtonElement>('.cm > form button[type="submit"]')
const press = async (name: string, within: Pick<DOMWrapper<Element>, 'findAll'> = w) => {
  await within.findAll('button').find((b) => b.text() === name)!.trigger('click')
  await flushPromises()
}
/** Types at the end of a box, as a person does. */
const type = async (el: Pick<DOMWrapper<HTMLTextAreaElement>, 'setValue' | 'element' | 'trigger'>, value: string) => {
  await el.setValue(value)
  el.element.setSelectionRange(value.length, value.length)
  await el.trigger('keyup')
}
const people = () => w.findAll('[role="option"]')
/** Chooses in the menu of a comment. */
const choose = async (i: number, name: string) => {
  await items()[i]!.get('[aria-haspopup="menu"]').trigger('click')
  await flushPromises()
  ;[...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent!.trim() === name)!.click()
  await flushPromises()
}
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"], [role="alertdialog"]')
const answer = async (name: string) => {
  ;[...dialog()!.querySelectorAll('button')].find((b) => b.textContent!.trim() === name)!.click()
  await flushPromises()
}
const initials = (name: string) => name.split(' ').map((n) => n[0]).join('')
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  Element.prototype.scrollIntoView = vi.fn() // jsdom has none
  stored = [comment('a')]
  members = [{ id: ID(1), name: person(10).name }, { id: ID(2), name: person(11).name }]
})
afterEach(() => w.unmount())

it('lists each with initials, the component, when and the text (AC-1)', async () => {
  await open()
  const [first] = items()
  expect(first!.get('[class*="avatar"]').text()).toContain(initials(person(0).name))
  expect(first!.get('.ci__meta').text()).toMatch(/hero.*now/)
  expect(first!.get('.ct').text()).toBe(text(0))
})

it('adds one on the selected component, at once (AC-2, AC-4)', async () => {
  await open()
  expect(w.get('.cm > form label').text()).toContain('Comment on hero')
  await box().setValue(text(1))
  await w.get('.cm > form').trigger('submit')
  await flushPromises()
  expect(send).toHaveBeenCalledWith('d1', { text: text(1), mentions: [], componentKey: 'k1' })
  expect(items()[1]!.text()).toContain(text(1))
  expect(box().element.value).toBe('')
})

it('is about the page when no component is selected', async () => {
  expect((await open('')).get('.cm > form label').text()).toContain('Comment on page')
})

it.each(['', '   '])('cannot be sent empty: "%s" (AC-3)', async (value) => {
  await open()
  await box().setValue(value)
  expect(button().element.disabled).toBe(true)
  await w.get('.cm > form').trigger('submit')
  expect(send).not.toHaveBeenCalled()
})

it('keeps the text when it could not be sent, and says so', async () => {
  send.mockRejectedValueOnce({ statusCode: 500, data: {} })
  await open()
  await box().setValue(text(1))
  await w.get('.cm > form').trigger('submit')
  await flushPromises()
  expect(w.get('[role="alert"]').text()).toContain('Could not send the comment, try again')
  expect(box().element.value).toBe(text(1))
  expect(button().element.disabled).toBe(false)
})

it('is plain text: HTML is shown and links are not made (AC-7)', async () => {
  const html = '<img src=x onerror=alert(1)> https://example.com'
  stored = [comment('a', { text: html })]
  await open()
  expect(w.get('.ct').text()).toBe(html)
  expect(w.find('.ct *').exists()).toBe(false)
})

it('stays when its component is deleted, and says so', async () => {
  stored = [comment('a', { componentKey: 'gone' })]
  await open()
  expect(w.get('.ci__meta em').text()).toBe('component deleted')
  expect(w.get('.ct').text()).toBe(text(0))
})

describe('mentions (US-R128)', () => {
  it('"@" offers the members by name, and the chosen one is sent by id (AC-1)', async () => {
    await open()
    await type(box(), 'Look, @')
    expect(people().map((p) => p.text())).toEqual(members.map((m) => expect.stringContaining(m.name)))
    await type(box(), `Look, @${person(11).name.slice(0, 3)}`)
    expect(people()).toHaveLength(1)
    await people()[0]!.trigger('mousedown')
    expect(box().element.value).toBe(`Look, @${person(11).name} `)
    expect(people()).toHaveLength(0)
    await w.get('.cm > form').trigger('submit')
    expect(send).toHaveBeenCalledWith('d1', expect.objectContaining({ text: `Look, @[${ID(2)}] `, mentions: [ID(2)] }))
  })

  it('is chosen with the keyboard, in the middle of a text too (AC-1)', async () => {
    await open()
    await box().setValue('@ is this right?')
    box().element.setSelectionRange(1, 1)
    await box().trigger('keyup')
    const active = () => document.getElementById(box().attributes('aria-activedescendant')!)!.textContent
    expect(active()).toContain(person(10).name)
    await box().trigger('keydown', { key: 'ArrowDown' })
    expect(active()).toContain(person(11).name)
    await box().trigger('keydown', { key: 'ArrowDown' })
    await box().trigger('keydown', { key: 'ArrowUp' })
    await box().trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(box().element.value).toBe(`@${person(11).name} is this right?`)
    expect(box().attributes('aria-activedescendant')).toBeUndefined()
    expect(send).not.toHaveBeenCalled()
  })

  it('Esc closes the list and keeps the text (AC-1)', async () => {
    await open()
    await type(box(), 'Look, @')
    await box().trigger('keydown', { key: 'Escape' })
    expect(people()).toHaveLength(0)
    expect(box().element.value).toBe('Look, @')
    await box().trigger('keydown', { key: 'Enter' })
    await type(box(), `Look, @${person(11).name.slice(0, 1)}`)
    expect(people().length).toBeGreaterThan(0)
  })

  it('finds a member by any of their names, and none in an email address (AC-1)', async () => {
    members = [0, 1, 2, 3, 4, 5, 6].map((i) => ({ id: ID(i + 1), name: person(10 + i).name }))
    await open()
    await type(box(), '@')
    expect(people()).toHaveLength(members.length)
    const last = person(12).name.split(' ').at(-1)!
    await type(box(), `@${last}`)
    expect(people().map((p) => p.text())).toContainEqual(expect.stringContaining(person(12).name))
    for (const none of [`mail@${last}`, `@ ${last}`, '@nobody at all']) {
      await type(box(), none)
      expect(people(), none).toHaveLength(0)
    }
  })

  it('sends the one that was chosen when two have the same name (AC-1)', async () => {
    members = [{ id: ID(1), name: person(10).name }, { id: ID(2), name: person(10).name }]
    await open()
    await type(box(), '@')
    await people()[1]!.trigger('mousedown')
    await w.get('.cm > form').trigger('submit')
    expect(send).toHaveBeenCalledWith('d1', expect.objectContaining({ mentions: [ID(2)] }))
  })

  it('tells a screen reader about the list, each by name alone (AC-1)', async () => {
    await open()
    expect(box().attributes('aria-autocomplete')).toBe('list')
    expect(box().attributes('aria-controls')).toBeUndefined()
    await type(box(), '@')
    const list = document.getElementById(box().attributes('aria-controls')!)!
    expect(list.getAttribute('role')).toBe('listbox')
    expect(list.getAttribute('aria-label')).toBe('People you can mention')
    expect(people().map((p) => p.attributes('aria-selected'))).toEqual(['true', 'false'])
    expect(people()[0]!.get('.gt-avatar').attributes('aria-hidden')).toBe('true')
  })

  it('Esc closes the list before it gives up a reply (AC-1)', async () => {
    await open()
    await press('Reply')
    const area = w.get<HTMLTextAreaElement>('.cm__reply textarea')
    await type(area, '@')
    await area.trigger('keydown', { key: 'Escape' })
    expect(people()).toHaveLength(0)
    expect(w.find('.cm__reply').exists()).toBe(true)
    await area.trigger('keydown', { key: 'Escape' })
    expect(w.find('.cm__reply').exists()).toBe(false)
  })

  it('marks who is mentioned from the id, and never a name that is only written (AC-2)', async () => {
    const [name, other] = [person(10).name, person(11).name]
    stored = [comment('a', { text: `@[${ID(1)}] @[${ID(3)}] <b>@${other}</b>`, mentions: [ID(1), ID(3)], mentionNames: { [ID(1)]: name } })]
    await open()
    expect(w.findAll('.ct__mention').map((m) => m.text())).toEqual([`@${name}`, '@Someone'])
    expect(w.get('.ct').text()).toBe(`@${name} @Someone <b>@${other}</b>`)
  })
})

describe('threads (US-R128)', () => {
  it('replies under the comment, with mentions (AC-5)', async () => {
    await open()
    await press('Reply')
    const area = w.get<HTMLTextAreaElement>('.cm__reply textarea')
    expect(document.activeElement).toBe(area.element)
    await type(area, '@')
    await people()[0]!.trigger('mousedown')
    await w.get('.cm__reply').trigger('submit')
    await flushPromises()
    expect(reply).toHaveBeenCalledWith('a', { text: `@[${ID(1)}] `, mentions: [ID(1)] })
    expect(items()).toHaveLength(2)
    expect(items()[1]!.classes()).toContain('ci--reply')
    expect(w.find('.cm__reply').exists()).toBe(false)
  })

  it('resolves with an Undo, hides the thread, and shows it again when asked (AC-6)', async () => {
    await open('k1', all)
    await press('Resolve')
    expect(setResolved).toHaveBeenCalledWith('a', true)
    expect(items()).toHaveLength(0)
    expect(undo).toHaveBeenCalledWith('Comment resolved', expect.any(Function))
    expect(w.text()).toContain('Show resolved (1)')
    await w.get('input[type="checkbox"]').setValue(true)
    expect(items()).toHaveLength(1)
    await press('Reopen')
    expect(setResolved).toHaveBeenLastCalledWith('a', false)
    await press('Resolve')
    await undo.mock.lastCall![1]()
    expect(setResolved).toHaveBeenLastCalledWith('a', false)
  })

  it('offers only what the person may do (AC-6, AC-7, AC-9)', async () => {
    await open()
    expect(w.text()).not.toContain('Resolve')
    expect(w.find('[aria-haspopup="menu"]').exists()).toBe(false)
    expect(w.text()).toContain('Reply')
    w.unmount()
    await open('k1', { ...nothing, delete: () => true })
    await items()[0]!.get('[aria-haspopup="menu"]').trigger('click')
    await flushPromises()
    expect([...document.querySelectorAll('[role="menuitem"]')].map((x) => x.textContent!.trim())).toEqual(['Delete'])
  })
})

describe('editing and deleting (US-R128)', () => {
  it('edits in place, with the names, and says edited (AC-7, AC-8)', async () => {
    const name = person(10).name
    // One who has left cannot be mentioned again: the words stay.
    stored = [comment('a', { text: `@[${ID(1)}] @[${ID(3)}] one`, mentions: [ID(1), ID(3)], mentionNames: { [ID(1)]: name } })]
    members = [] // could not be read: the mention is kept all the same
    await open('k1', all)
    expect(w.text()).not.toContain('edited')
    await choose(0, 'Edit')
    const area = items()[0]!.get<HTMLTextAreaElement>('textarea')
    expect(area.element.value).toBe(`@${name} @Someone one`)
    await area.setValue(`@${name} @Someone two`)
    await items()[0]!.get('form').trigger('submit')
    await flushPromises()
    expect(editComment).toHaveBeenCalledWith('a', { text: `@[${ID(1)}] @Someone two`, mentions: [ID(1)] })
    expect(items()[0]!.find('textarea').exists()).toBe(false)
    expect(items()[0]!.get('.ci__meta').text()).toContain('edited')
  })

  it('keeps the comment when editing is cancelled, and the words when it fails (AC-7)', async () => {
    await open('k1', all)
    await choose(0, 'Edit')
    await items()[0]!.get('textarea').setValue(text(1))
    editComment.mockRejectedValueOnce({ statusCode: 403, data: {} })
    await items()[0]!.get('form').trigger('submit')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('You do not have permission to do this')
    expect(items()[0]!.get<HTMLTextAreaElement>('textarea').element.value).toBe(text(1))
    await items()[0]!.get('textarea').trigger('keydown', { key: 'Escape' })
    expect(items()[0]!.get('.ct').text()).toBe(text(0))
  })

  it('asks first, then deletes (AC-9)', async () => {
    await open('k1', all)
    await choose(0, 'Delete')
    expect(dialog()!.textContent).toContain('It is deleted for good.')
    await answer('Cancel')
    expect(deleteComment).not.toHaveBeenCalled()
    await choose(0, 'Delete')
    stored = []
    await answer('Delete')
    expect(deleteComment).toHaveBeenCalledWith('a')
    expect(items()).toHaveLength(0)
  })

  it('leaves "Comment deleted" without a name or a menu where there are replies (AC-10)', async () => {
    stored = [comment('a'), comment('b', { parentId: 'a', text: text(1) })]
    await open('k1', all)
    await choose(0, 'Delete')
    expect(dialog()!.textContent).toContain('The replies stay.')
    stored = [comment('a', { text: '', author: '', authorName: '', deletedAt: 'now' }), stored[1]!]
    await answer('Delete')
    expect(items()[0]!.text()).toBe('Comment deleted')
    expect(items()[0]!.find('button').exists()).toBe(false)
    expect(items()[1]!.text()).toContain(text(1))
  })

  it('says when it could not be deleted, and keeps it (AC-9)', async () => {
    await open('k1', all)
    deleteComment.mockRejectedValueOnce({ statusCode: 0 })
    await choose(0, 'Delete')
    await answer('Delete')
    expect(w.get('[role="alert"]').text()).toContain('No connection, try again')
    expect(items()).toHaveLength(1)
  })
})

it('goes to the comment the page was opened for, in a resolved thread too (US-R128 AC-3)', async () => {
  stored = [comment('a', { resolvedAt: 'now' }), comment('b', { parentId: 'a' })]
  await open('k1', nothing, { id: 'b' })
  expect(document.activeElement).toBe(items()[1]!.element)
  await w.setProps({ show: { id: 'a' } })
  await flushPromises()
  expect(document.activeElement).toBe(items()[0]!.element)
  // One that is deleted since is not looked for.
  await w.setProps({ show: { id: 'gone' } })
  await flushPromises()
  expect(document.activeElement).toBe(items()[0]!.element)
})

it('goes to the comment once the tab before it is gone, so the panel does not move under a click', async () => {
  const tabs = document.createElement('div')
  tabs.innerHTML = '<div role="tabpanel"></div><div role="tabpanel"></div>'
  document.body.append(tabs)
  w = mount(CommentsPanel, { attachTo: tabs.lastElementChild!, props: { documentId: 'd1', componentKey: 'k1', componentName, rights: nothing, show: { id: 'a' } }, global: { plugins: [plugins], stubs: { transition: true } } })
  await flushPromises()
  expect(Element.prototype.scrollIntoView).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(document.body)

  tabs.firstElementChild!.remove()
  await vi.waitFor(() => expect(document.activeElement).toBe(items()[0]!.element))
  expect(Element.prototype.scrollIntoView).toHaveBeenCalledTimes(1)
  tabs.remove()
})
