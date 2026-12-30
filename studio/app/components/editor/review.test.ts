// The review of a page in Studio (US-R164 to US-R166): what the note says, the
// two dialogs, and Publish while an approval is missing.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt, t } from '~/test/nuxt'
import { useTimeZone } from '~/composables/useTimeZone'
import { MAX_COMMENT } from '~/utils/editor/comments'
import { partsOf } from '~/utils/editor/schedule'
import { reviewNote, shownReview } from '~/utils/editor/review'
import type { EditorDocument, Member, Review } from '~/utils/editor/types'
import { album, people, person, text } from '../../../test/fake'

stubNuxt()
const reviewers = vi.fn<() => Promise<Member[]>>()
vi.stubGlobal('useResonans', () => ({ editor: { reviewers } }))
const ReviewNote = (await import('./ReviewNote.vue')).default
const SendForReviewDialog = (await import('./SendForReviewDialog.vue')).default
const SendBackDialog = (await import('./SendBackDialog.vue')).default
const PublishMenu = (await import('./PublishMenu.vue')).default

const [EDITOR, REVIEWER] = [person(8).name, person(10).name]
const review = (more: Partial<Review>): Review => ({ state: 'in_review', sentBy: 'u1', sentByName: EDITOR, sentAt: '2026-12-01T10:00:00Z', ...more })
const doc = (more: Partial<EditorDocument> = {}): EditorDocument => ({
  id: 'd1', type: 'page', title: album(0).title, slug: 's', body: {}, status: 'changed', version: 4, createdAt: '', updatedAt: '', tags: [], ...more,
})
const EDITS = { edit: true, publish: false }
const PUBLISHES = { edit: true, publish: true }
const READS = { edit: false, publish: false }
const approved = { state: 'approved' as const, answeredByName: REVIEWER, answeredAt: '2026-12-01T11:00:00Z' }

let w: VueWrapper
beforeEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  reviewers.mockReset().mockResolvedValue(people().slice(4, 7).map((p, i) => ({ id: `m${i}`, name: p.name })))
})
const inBody = (sel: string) => document.body.querySelector<HTMLElement>(sel)
const button = (name: string) => [...document.body.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)!
const fill = async (value: string) => {
  const area = inBody('textarea') as HTMLTextAreaElement
  area.value = value
  area.dispatchEvent(new Event('input'))
  await flushPromises()
}
const press = async (name: string) => {
  button(name).click()
  await flushPromises()
}

describe('US-R168 AC-3: the way to the changes', () => {
  const link = (d: EditorDocument, comparing = false) => {
    w = mount(ReviewNote, { props: { doc: d, canEdit: false, canPublish: false, members: [], comparing }, global: { plugins: [plugins] } })
    return w.findAll('button').find((b) => b.text() === 'See what changed since it was published')
  }
  it('is on a page in review that is published', async () => {
    await link(doc({ review: review({}) }))!.trigger('click')
    expect(w.emitted('compare')).toHaveLength(1)
  })
  it.each([
    ['never published', doc({ status: 'draft', review: review({}) }), false],
    ['sent back', doc({ review: review({ state: 'sent_back' }) }), false],
    ['shown as changes already', doc({ review: review({}) }), true],
  ])('is not on one that is %s', (_, d, comparing) => {
    expect(link(d, comparing)).toBeUndefined()
    expect(w.find('.rn').exists()).toBe(true)
  })
})

describe('what the note says', () => {
  it('nothing for a page with no review and nothing missing', () => {
    expect(reviewNote(t, doc(), EDITS)).toBeNull()
  })
  it('US-R164 AC-4: who sent it, what they wrote and who is asked', () => {
    const n = reviewNote(t, doc({ review: review({ message: text(0), askedName: REVIEWER }) }), READS)
    expect(n).toMatchObject({ who: EDITOR, heading: `${EDITOR} sent this page for review`, message: text(0), next: `${REVIEWER} is asked to look at it.` })
  })
  it('US-R165 AC-4: who sent it back, and why', () => {
    const n = reviewNote(t, doc({ review: review({ state: 'sent_back', answeredByName: REVIEWER, reason: text(1) }) }), EDITS)
    expect(n).toMatchObject({ who: REVIEWER, heading: `${REVIEWER} sent this page back`, message: text(1) })
  })
  it('US-R165 AC-3: who approved it, and that it is ready', () => {
    const d = doc({ review: review(approved) })
    expect(reviewNote(t, d, PUBLISHES)).toMatchObject({ heading: `Approved by ${REVIEWER}`, next: 'Ready to publish.' })
    expect(shownReview(d)).toBe('approved')
  })
  it('US-R165 AC-5: that it was changed since, by whom, and what each person can do', () => {
    const d = doc({ changedByName: EDITOR, changedAt: '2026-12-01T12:00:00Z', review: review({ ...approved, changed: true }) })
    expect(shownReview(d)).toBeUndefined()
    expect(reviewNote(t, d, PUBLISHES)).toMatchObject({ who: EDITOR, heading: 'Changed since it was approved', next: `${REVIEWER} approved an earlier version. You can publish, or send it for review again.`, again: true })
    expect(reviewNote(t, d, EDITS)?.next).toBe(`${REVIEWER} approved an earlier version. Send it for review again.`)
    expect(reviewNote(t, d, READS)).toMatchObject({ next: `${REVIEWER} approved an earlier version.`, again: false })
    expect(reviewNote(t, { ...d, approvalMissing: true }, PUBLISHES)?.next).toBe(`${REVIEWER} approved an earlier version. Send it for review again before it is published.`)
  })
  it('US-R166 AC-4: that an approval is missing', () => {
    const needed = 'Someone other than the last person who changed it must approve it before it is published.'
    expect(reviewNote(t, doc({ approvalMissing: true }), PUBLISHES)).toEqual({ heading: 'This page is not approved', next: needed })
    // Approved by the one who changed it last, before the setting was turned on.
    expect(reviewNote(t, doc({ approvalMissing: true, review: review(approved) }), PUBLISHES)).toMatchObject({ next: needed, again: true })
  })
  it('someone who left has no name', () => {
    expect(reviewNote(t, doc({ review: review({ sentByName: '' }) }), READS)?.heading).toBe('Someone sent this page for review')
  })
})

it('US-R165 AC-4: shows names in the message, as plain text, and sends again', async () => {
  const id = '11111111-1111-4111-8111-111111111111'
  w = mount(ReviewNote, {
    props: { doc: doc({ changedByName: EDITOR, changedAt: '2026-12-01T12:00:00Z', review: review({ ...approved, changed: true }) }), canEdit: true, canPublish: false, members: [{ id, name: EDITOR }] },
    global: { plugins: [plugins] },
  })
  expect(w.get('.rn__when').text()).toMatch(new RegExp(`^${EDITOR}, `))
  await w.get('button').trigger('click')
  expect(w.emitted('send')).toHaveLength(1)
  await w.setProps({ doc: doc({ review: review({ state: 'sent_back', answeredByName: REVIEWER, reason: `@[${id}] <b>x</b>` }) }) })
  expect(w.get('.rn__message').text()).toBe(`@${EDITOR} <b>x</b>`)
})

describe('Send for review (US-R164)', () => {
  const send = vi.fn<(input: { asked?: string; message: string }) => Promise<boolean>>()
  const open = async () => {
    send.mockReset().mockResolvedValue(true)
    w = mount(SendForReviewDialog, { props: { open: true, title: album(0).title, busy: false, send, 'onUpdate:open': (o: boolean) => w.setProps({ open: o }) }, global: { plugins: [plugins] }, attachTo: document.body })
    await flushPromises()
  }

  it('AC-2: offers everyone who can approve, or one of them by name only', async () => {
    await open()
    const options = [...inBody('select')!.querySelectorAll('option')].map((o) => o.textContent?.trim()).filter(Boolean)
    expect(options).toEqual(['Anyone who can approve (3)', person(4).name, person(5).name, person(6).name])
    expect(document.body.textContent).toContain(`${album(0).title} is saved first.`)
    const select = inBody('select') as HTMLSelectElement
    select.value = 'm1'
    select.dispatchEvent(new Event('change'))
    await fill(` ${text(0)} `)
    await press('Send for review')
    expect(send).toHaveBeenCalledExactlyOnceWith({ asked: 'm1', message: text(0) })
    expect(w.props()).toMatchObject({ open: false })
  })

  it('AC-3: needs no message, and keeps what was written when it was not sent', async () => {
    await open()
    send.mockResolvedValue(false)
    await fill(text(1))
    await press('Send for review')
    expect(w.props()).toMatchObject({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    expect((inBody('textarea') as HTMLTextAreaElement).value).toBe(text(1))
    await fill('')
    await press('Send for review')
    expect(send).toHaveBeenLastCalledWith({ asked: undefined, message: '' })
  })

  it('AC-2: says when no one else can approve, and when that could not be read', async () => {
    reviewers.mockResolvedValue([])
    await open()
    expect(document.body.textContent).toContain('No one else here can approve pages yet.')
    w.unmount()
    reviewers.mockRejectedValue(new Error('down'))
    await open()
    expect(inBody('[role="alert"]')!.textContent).toContain('Could not load who can approve')
  })
})

it('US-R165 AC-2: sends back only with a message', async () => {
  const send = vi.fn(async () => true)
  w = mount(SendBackDialog, { props: { open: true, to: EDITOR, busy: false, send, 'onUpdate:open': (o: boolean) => w.setProps({ open: o }) }, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
  expect(document.body.textContent).toContain(`${EDITOR} sees your message on the page and under Comments.`)
  await fill('   ')
  await press('Send back')
  expect(send).not.toHaveBeenCalled()
  expect(document.body.textContent).toContain('Write what should change first')
  await fill(text(2))
  await press('Send back')
  expect(send).toHaveBeenCalledExactlyOnceWith(text(2))
  expect(w.props()).toMatchObject({ open: false })
})

describe('a message over the limit is not cut, and not sent', () => {
  const tooLong = 'a'.repeat(MAX_COMMENT + 10)
  const send = vi.fn(async () => true)
  it.each([
    ['Send for review', SendForReviewDialog, { title: album(0).title }],
    ['Send back', SendBackDialog, { to: EDITOR }],
  ] as const)('%s', async (action, dialog, more) => {
    send.mockClear()
    w = mount(dialog as typeof SendBackDialog, { props: { open: true, busy: false, send, ...more } as never, global: { plugins: [plugins] }, attachTo: document.body })
    await flushPromises()
    await fill(tooLong)
    const area = inBody('textarea') as HTMLTextAreaElement
    expect(area.hasAttribute('maxlength')).toBe(false)
    expect(area.getAttribute('aria-invalid')).toBe('true')
    expect(document.body.textContent).toContain('Characters over the limit: 10')
    await press(action)
    expect(send).not.toHaveBeenCalled()
    expect(area.value).toBe(tooLong)
    await fill(tooLong.slice(10))
    await press(action)
    expect(send).toHaveBeenCalledOnce()
  })
})

it.each([
  ['Send for review', SendForReviewDialog, { title: album(0).title }],
  ['Send back', SendBackDialog, { to: EDITOR }],
] as const)('%s counts an emoji as one character, as the API does', async (action, dialog, more) => {
  const send = vi.fn(async () => true)
  w = mount(dialog as typeof SendBackDialog, { props: { open: true, busy: false, send, ...more } as never, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
  await fill('🎸'.repeat(MAX_COMMENT))
  expect(document.body.textContent).toContain('Characters left: 0')
  await press(action)
  expect(send).toHaveBeenCalledOnce()
})

describe('Publish later (US-R133)', () => {
  it('is on the clock of the project, and says whose that is', async () => {
    useTimeZone().setting.value = 'Asia/Tokyo'
    w = mount(PublishMenu, { props: { title: album(0).title, doc: doc({ schedule: { publishAt: '2027-01-15T18:30:00Z' } as EditorDocument['schedule'] }), dirty: false, busy: '', canPublish: true, canEdit: true }, global: { plugins: [plugins] }, attachTo: document.body })
    expect(document.body.textContent).toMatch(/Publishes 16 Jan 2027, 03:30, Tokyo time/)
    ;(inBody('.pm .gt-overflow-menu__trigger') as HTMLButtonElement).click()
    await flushPromises()
    ;[...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent?.includes('Publish later'))!.click()
    await flushPromises()
    expect(document.body.textContent).toContain('Tokyo time (Asia/Tokyo), as set for the project. For example 09:00')
    const soon = partsOf(new Date(Date.now() + 3600_000), 'Asia/Tokyo')
    expect([...document.body.querySelectorAll<HTMLInputElement>('[role="dialog"] input')].map((x) => x.value)).toContain(soon.date.year)
  })
})

describe('Publish (US-R166 AC-4)', () => {
  const menu = async (more: Partial<EditorDocument>) => {
    w = mount(PublishMenu, { props: { title: album(0).title, doc: doc(more), dirty: false, busy: '', canPublish: true, canEdit: true }, global: { plugins: [plugins] }, attachTo: document.body })
    ;(inBody('.pm .gt-overflow-menu__trigger') as HTMLButtonElement).click()
    await flushPromises()
    return [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')]
  }
  const off = (el?: HTMLElement) => el?.getAttribute('aria-disabled') === 'true' || (el as HTMLButtonElement | undefined)?.disabled === true

  it('is off while the approval is missing, now and later; the menu does not ask twice', async () => {
    const items = await menu({ approvalMissing: true })
    expect(off(button('Publish'))).toBe(true)
    expect(off(items.find((x) => x.textContent?.includes('Publish later')))).toBe(true)
    expect(items.some((x) => x.textContent?.includes('Send for review'))).toBe(false)
  })
  it('US-R164 AC-1: a Publisher can ask from the menu, when something differs', async () => {
    const items = await menu({})
    expect(off(button('Publish'))).toBe(false)
    items.find((x) => x.textContent?.includes('Send for review'))!.click()
    await flushPromises()
    expect(w.emitted('review')).toHaveLength(1)
    w.unmount()
    expect((await menu({ status: 'published' })).some((x) => x.textContent?.includes('Send for review'))).toBe(false)
  })
})
