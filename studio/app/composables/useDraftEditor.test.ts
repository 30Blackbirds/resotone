import { describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import type { DraftApi } from './useDraftEditor'
import type { EditorDocument } from '~/utils/editor/types'
import { setText } from '~/utils/visualEditing'
import { album, text } from '../../test/fake'
import { t } from '~/test/nuxt'

// Nuxt auto-imports ref and computed. These are Vue's own: a plain box is not a
// proxy, and hid that the editor could not open any page (#338).
vi.stubGlobal('ref', ref)
vi.stubGlobal('computed', computed)
const { useDraftEditor } = await import('./useDraftEditor')

const base: EditorDocument = {
  id: 'd1', type: 'page', title: 'Home', slug: 'home', body: { a: 1 }, status: 'published', version: 3,
  createdAt: 't', updatedAt: 't', tags: [],
}

function fakeApi(over: Partial<DraftApi> = {}): DraftApi {
  return {
    draft: vi.fn(async () => structuredClone(base)),
    saveDraft: vi.fn(async (_id, input) => ({ ...base, ...input, status: 'changed' as const, version: 4 })),
    publish: vi.fn(async () => ({ document: { ...base, version: 5 }, alreadyPublished: false })),
    unpublish: vi.fn(async () => ({ ...base, status: 'draft' as const })),
    discard: vi.fn(async () => structuredClone(base)),
    restore: vi.fn(async () => ({ ...base, title: 'Old', status: 'changed' as const })),
    schedule: vi.fn(async () => ({})),
    cancelSchedule: vi.fn(async () => ({})),
    setTags: vi.fn(async (_id, tags) => ({ tags, version: 4 })),
    ...over,
  }
}

const conflictErr = { statusCode: 409, data: { code: 'version_conflict', error: 'x', version: 7, editor: 'u2', updatedAt: 't2' } }

// Blocks inside columns: every level of the body is a proxy of its own.
const nested: EditorDocument = {
  ...base,
  body: { body: [{ _type: 'columns', columns: [{ content: [{ _type: 'rich_text', value: { da: text(0) } }] }] }] },
}
const nestedText = 'body.0.columns.0.content.0.value'

describe('useDraftEditor', () => {
  it('opens, edits, saves and undoes a page with nested blocks', async () => {
    const api = fakeApi({ draft: vi.fn(async () => structuredClone(nested)) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    expect(ed.dirty.value).toBe(false)

    // Text typed on the page, as pages/[type]/[id].vue applies it.
    const next = setText(ed.current.value.body, nestedText, text(1), 'da')!
    ed.setBody(next)
    expect(ed.dirty.value).toBe(true)
    expect(ed.doc.value?.body).toEqual(nested.body) // the saved page is not changed

    ed.undo()
    expect(ed.dirty.value).toBe(false)
    ed.redo()
    expect(await ed.save()).toBe(true)
    expect(api.saveDraft).toHaveBeenCalledWith('d1', { body: next, baseVersion: 3 })
    expect(ed.dirty.value).toBe(false)
  })

  it('saves only what changed, with the base version, and keeps typing', async () => {
    const api = fakeApi()
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    expect(ed.dirty.value).toBe(false)
    expect(await ed.save()).toBe(true) // nothing to save
    expect(api.saveDraft).not.toHaveBeenCalled()

    ed.setMeta('title', 'Welcome')
    expect(ed.dirty.value).toBe(true)
    expect(await ed.save()).toBe(true)
    expect(api.saveDraft).toHaveBeenCalledWith('d1', { title: 'Welcome', baseVersion: 3 })
    expect(ed.doc.value?.status).toBe('changed')
    expect(ed.notice.value?.text).toBe('Saved as draft')
    expect(ed.dirty.value).toBe(false)
  })

  it('keeps the changes on a failed save and shows the conflict', async () => {
    const api = fakeApi({ saveDraft: vi.fn(async () => { throw conflictErr }) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.current.value = { ...ed.current.value, title: 'Mine' }
    expect(await ed.save()).toBe(false)
    expect(ed.current.value.title).toBe('Mine')
    expect(ed.conflict.value).toEqual({ version: 7, editor: 'u2', updatedAt: 't2' })
    expect(ed.notice.value?.kind).toBe('error')
    expect(ed.notice.value?.retry).toBeUndefined()

    await ed.resolveConflict('mine')
    expect(ed.current.value.title).toBe('Mine')
    expect(ed.conflict.value).toBeNull()
    await ed.resolveConflict('theirs')
    expect(ed.current.value.title).toBe('Home')
  })

  it('offers to save again when a save failed (US-R130)', async () => {
    const api = fakeApi({ saveDraft: vi.fn(async () => { throw new Error('offline') }) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.current.value = { ...ed.current.value, title: 'Mine' }
    expect(await ed.save()).toBe(false)
    api.saveDraft = vi.fn(async (_id, input) => ({ ...base, ...input, version: 4 }))
    ed.notice.value!.retry!()
    await vi.waitFor(() => expect(ed.notice.value?.text).toBe('Saved as draft'))
    expect(ed.doc.value?.title).toBe('Mine')
  })

  it.each([
    ['publish', 'Published', (ed: ReturnType<typeof useDraftEditor>) => ed.publish()],
    ['schedule', 'Scheduled', (ed: ReturnType<typeof useDraftEditor>) => ed.schedule(new Date(Date.now() + 60_000))],
  ] as const)('tries the whole action again when its save failed: %s', async (action, done, run) => {
    const api = fakeApi({ saveDraft: vi.fn(async () => { throw new Error('offline') }) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.current.value = { ...ed.current.value, title: 'Mine' }
    await run(ed)
    expect(api[action]).not.toHaveBeenCalled()
    api.saveDraft = vi.fn(async (_id, input) => ({ ...base, ...input, version: 4 }))
    ed.notice.value!.retry!()
    await vi.waitFor(() => expect(ed.notice.value?.text).toBe(done))
    expect(api[action]).toHaveBeenCalledOnce()
  })

  it('keeps what was typed when access changed under the editor (US-R057)', async () => {
    let status = 403
    const api = fakeApi({ saveDraft: vi.fn(async () => { throw { statusCode: status, data: {} } }) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.current.value = { ...ed.current.value, title: 'Typed' }
    expect(await ed.save()).toBe(false)
    expect(ed.refused.value).toBe(403)
    expect(ed.current.value.title).toBe('Typed')
    expect(ed.notice.value).toBeNull()
    status = 404
    await ed.save()
    expect(ed.refused.value).toBe(404)
    api.saveDraft = vi.fn(async (_id, input) => ({ ...base, ...input, version: 4 }))
    expect(await ed.save()).toBe(true)
    expect(ed.refused.value).toBeNull()
  })

  it('publishes after saving and lists the broken rules when refused', async () => {
    const api = fakeApi()
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.current.value = { ...ed.current.value, body: { a: 2 } }
    await ed.publish()
    expect(api.saveDraft).toHaveBeenCalled()
    expect(api.publish).toHaveBeenCalledWith('d1', 4)
    expect(ed.notice.value?.text).toBe('Published')

    const refused = fakeApi({
      publish: vi.fn(async () => { throw { statusCode: 422, data: { code: 'rule_broken', error: '1 problem(s) need fixing before publishing', problems: [{ path: 'x', rule: 'required', message: 'Fill this in' }] } } }),
    })
    const ed2 = useDraftEditor(t, refused, () => 'd1')
    await ed2.load()
    await ed2.publish()
    expect(ed2.problems.value).toHaveLength(1)
    expect(ed2.notice.value?.text).toBe('Fix this before publishing')

    const already = fakeApi({ publish: vi.fn(async () => ({ document: base, alreadyPublished: true })) })
    const ed3 = useDraftEditor(t, already, () => 'd1')
    await ed3.load()
    await ed3.publish()
    expect(ed3.notice.value?.text).toBe('Already published')
  })

  it('keeps what is typed while Publish runs, and shows it as a change (US-R130)', async () => {
    let release!: () => void
    const published = { ...base, version: 5 }
    const api = fakeApi({ publish: vi.fn(() => new Promise<{ document: EditorDocument; alreadyPublished: boolean }>((r) => { release = () => r({ document: published, alreadyPublished: false }) })) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    const publishing = ed.publish()
    await vi.waitFor(() => expect(api.publish).toHaveBeenCalled())
    ed.setBody({ a: text(0) })
    release()
    await publishing
    expect(ed.current.value.body).toEqual({ a: text(0) })
    expect(ed.dirty.value).toBe(true)
    expect(ed.doc.value?.status).toBe('published')
    expect(ed.notice.value?.text).toBe('Published')
    expect(await ed.save()).toBe(true)
    expect(api.saveDraft).toHaveBeenCalledWith('d1', { body: { a: text(0) }, baseVersion: 5 })
  })

  it('US-R155: saves what was never saved before it is published, also with nothing filled in', async () => {
    const empty = { ...base, id: '', body: {}, status: 'draft' as const, version: 0 }
    const api = fakeApi({ draft: vi.fn(async () => structuredClone(empty)), saveDraft: vi.fn(async () => ({ ...empty, id: 'd1', version: 1 })) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    expect(await ed.save()).toBe(true)
    expect(api.saveDraft).not.toHaveBeenCalled() // Save alone has nothing to save
    await ed.publish()
    expect(api.saveDraft).toHaveBeenCalledExactlyOnceWith('d1', { body: {}, baseVersion: 0 })
    expect(api.publish).toHaveBeenCalledExactlyOnceWith('d1', 1)
    expect(ed.notice.value?.text).toBe('Published')
  })

  it('does not publish when the save before it fails', async () => {
    const api = fakeApi({ saveDraft: vi.fn(async () => { throw new Error('offline') }) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.current.value = { ...ed.current.value, title: 'X' }
    await ed.publish()
    expect(api.publish).not.toHaveBeenCalled()
    expect(ed.notice.value?.text).toBe('Could not save, your changes are kept')
    expect(await ed.schedule(new Date(Date.now() + 60_000))).toBe(false)
  })

  it('unpublishes, discards, restores, schedules and undoes', async () => {
    const api = fakeApi()
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    await ed.unpublish()
    expect(ed.doc.value?.status).toBe('draft')
    ed.current.value = { ...ed.current.value, title: 'Unsaved' }
    await ed.discard()
    expect(ed.current.value.title).toBe('Home')
    await ed.restore(2)
    expect(ed.current.value.title).toBe('Old')
    expect(ed.notice.value?.text).toBe('Restored as a new draft')
    expect(ed.canUndo.value).toBe(true)
    ed.undo()
    expect(ed.current.value.title).toBe('Home')
    expect(ed.canRedo.value).toBe(true)
    ed.redo()
    expect(ed.current.value.title).toBe('Old')

    expect(await ed.schedule(new Date(Date.now() + 60_000))).toBe(true)
    expect(api.schedule).toHaveBeenCalled()
    await ed.cancelSchedule()
    expect(api.cancelSchedule).toHaveBeenCalled()
    expect(ed.notice.value?.text).toBe('Schedule cancelled')
  })

  it('takes back what is only typed on a published page itself, without the API (US-R135 AC-2)', async () => {
    const api = fakeApi()
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.setMeta('title', album(0).title)
    await ed.discard()
    expect(ed.current.value.title).toBe(base.title)
    expect(ed.dirty.value).toBe(false)
    expect(ed.notice.value).toMatchObject({ kind: 'success', text: 'Changes discarded', did: 'discarded' })
    expect(api.discard).not.toHaveBeenCalled()
    // One step brings it back.
    ed.undo()
    expect(ed.current.value.title).toBe(album(0).title)
  })

  it.each(['unpublish', 'discard', 'restore'] as const)('%s names the version it is based on, and asks when somebody else saved a newer one (US-R141 AC-4)', async (action) => {
    const refuses = vi.fn(async () => { throw conflictErr })
    const changed = { ...base, status: 'changed' as const }
    const api = fakeApi({ draft: vi.fn(async () => structuredClone(changed)), [action]: refuses })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.setMeta('title', album(0).title)
    await (action === 'restore' ? ed.restore(2) : ed[action]())
    expect(refuses.mock.lastCall).toEqual(action === 'restore' ? ['d1', 2, 3] : ['d1', 3])
    expect(ed.conflict.value).toMatchObject({ version: 7, editor: 'u2' })
    expect(ed.current.value.title).toBe(album(0).title)
  })

  it('takes a new title in from the page\'s menu and keeps what is not saved, as one undo step (US-R126 AC-5)', async () => {
    const ed = useDraftEditor(t, fakeApi(), () => 'd1')
    await ed.load()
    ed.setMeta('slug', 'typed')
    ed.renamed({ ...base, title: 'New', version: 4 })
    expect(ed.current.value).toMatchObject({ title: 'New', slug: 'typed' })
    expect(ed.doc.value?.version).toBe(4)
    expect(ed.dirty.value).toBe(true)
    ed.undo()
    expect(ed.current.value).toMatchObject({ title: 'Home', slug: 'typed' })
  })

  it('edits only the last part of the address and sends the folder it is in now (US-R123 AC-5)', async () => {
    const api = fakeApi({ draft: vi.fn(async () => ({ ...structuredClone(base), slug: 'releases/home', folderId: 'f1' })) })
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    expect(ed.current.value.slug).toBe('home')
    ed.setMeta('slug', 'tour')
    await ed.save()
    expect(api.saveDraft).toHaveBeenLastCalledWith('d1', expect.objectContaining({ slug: 'tour', folderId: 'f1' }))
    // A title alone moves nothing.
    ed.setMeta('title', album(0).title)
    await ed.save()
    expect(vi.mocked(api.saveDraft).mock.lastCall![1]).not.toHaveProperty('folderId')
  })

  it('takes another folder in, keeps what is typed and makes no undo step of it (US-R126 AC-3)', async () => {
    const ed = useDraftEditor(t, fakeApi(), () => 'd1')
    await ed.load()
    ed.renamed({ ...base, slug: 'releases/home', folderId: 'f1', version: 4 })
    expect(ed.dirty.value).toBe(false)
    expect(ed.canUndo.value).toBe(false)
    ed.setMeta('title', album(0).title)
    ed.renamed({ ...base, slug: 'tours/home', folderId: 'f2', version: 5 })
    expect(ed.current.value).toMatchObject({ title: album(0).title, slug: 'home' })
    expect(ed.doc.value).toMatchObject({ slug: 'tours/home', version: 5 })
  })

  it('changes the tags at once and keeps what is not saved (US-R127 AC-2)', async () => {
    const api = fakeApi()
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    ed.setMeta('title', 'Unsaved')
    expect(await ed.setTags(['live'])).toBe(true)
    expect(api.setTags).toHaveBeenCalledWith('d1', ['live'], 3)
    expect(ed.doc.value).toMatchObject({ tags: ['live'], version: 4 })
    expect(ed.current.value.title).toBe('Unsaved')
    // Where a document has no tags of its own there is nothing to change.
    const none = useDraftEditor(t, fakeApi({ setTags: undefined }), () => 'd1')
    await none.load()
    expect(await none.setTags(['live'])).toBe(false)
  })

  it('refuses a second action while one runs, and reports a failed schedule', async () => {
    let release!: () => void
    const slow = fakeApi({ unpublish: vi.fn(() => new Promise<EditorDocument>((r) => { release = () => r(base) })) })
    const ed = useDraftEditor(t, slow, () => 'd1')
    await ed.load()
    const first = ed.unpublish()
    await ed.discard()
    expect(slow.discard).not.toHaveBeenCalled()
    release()
    await first

    const past = fakeApi({ schedule: vi.fn(async () => { throw { statusCode: 422, data: { code: 'past_time', error: 'Pick a time in the future' } } }) })
    const ed2 = useDraftEditor(t, past, () => 'd1')
    await ed2.load()
    expect(await ed2.schedule(new Date())).toBe(false)
    expect(ed2.notice.value?.text).toBe('Pick a time in the future')
    const failingCancel = fakeApi({ cancelSchedule: vi.fn(async () => { throw { statusCode: 404, data: { code: 'no_schedule', error: 'x' } } }) })
    const ed3 = useDraftEditor(t, failingCancel, () => 'd1')
    await ed3.load()
    await ed3.cancelSchedule()
    expect(ed3.notice.value?.kind).toBe('error')
  })

  it('keeps typing in one field as one undo step, and every other change as its own', async () => {
    vi.useFakeTimers()
    const [a, b] = ['a', 'b'].map((name) => ({ key: '', name }))
    const ed = useDraftEditor(t, fakeApi(), () => 'd1')
    await ed.load()
    const steps = () => {
      let n = 0
      for (; ed.canUndo.value; n++) ed.undo()
      return n
    }
    for (const n of [2, 3, 4]) ed.setBody({ a: n }, a)
    expect(steps()).toBe(1)
    expect(ed.current.value.body).toEqual({ a: 1 })
    ed.setBody({ a: 2 }, a)
    vi.advanceTimersByTime(801)
    ed.setBody({ a: 3 }, a) // after a pause
    ed.setBody({ a: 3, b: 1 }, b) // another field
    ed.setBody({ b: 1 }) // not typing
    ed.setBody({ a: 5, b: 1 }, b) // the row was broken
    expect(steps()).toBe(5)
    vi.useRealTimers()
  })

  it('prepares the body it shows, which is no change to save on its own', async () => {
    const api = fakeApi()
    const ed = useDraftEditor(t, api, () => 'd1', (body, d) => ({ ...body, key: d.type }))
    await ed.load()
    expect(ed.current.value.body).toEqual({ a: 1, key: 'page' })
    expect(ed.dirty.value).toBe(false)
    ed.setBody({ ...ed.current.value.body, a: 2 })
    await ed.save()
    expect(api.saveDraft).toHaveBeenCalledWith('d1', { body: { a: 2, key: 'page' }, baseVersion: 3 })
  })

  // US-R122: how far back Undo goes.
  describe('undo', () => {
    const opened = async (over: Partial<DraftApi> = {}) => {
      const ed = useDraftEditor(t, fakeApi(over), () => 'd1')
      await ed.load()
      return ed
    }

    it('reaches back past a save, to when the document was opened (AC-6)', async () => {
      const ed = await opened()
      ed.setMeta('title', album(1).title)
      await ed.save()
      expect(ed.canUndo.value).toBe(true)
      ed.undo()
      expect(ed.current.value.title).toBe('Home')
      expect(ed.dirty.value).toBe(true) // taking it back is a change to save
      expect(ed.canUndo.value).toBe(false)
    })

    it('is empty when a document is opened: older states come from History (AC-5)', async () => {
      const ed = await opened()
      ed.setMeta('title', album(1).title)
      await ed.save()
      await ed.load()
      expect([ed.canUndo.value, ed.canRedo.value]).toEqual([false, false])
    })

    it('takes back a discard, unsaved text and all', async () => {
      const ed = await opened()
      ed.setMeta('title', album(1).title)
      await ed.discard()
      expect(ed.current.value.title).toBe('Home')
      ed.undo()
      expect(ed.current.value.title).toBe(album(1).title)
    })

    it('and what is typed are left alone when a schedule is cancelled', async () => {
      const ed = await opened()
      ed.setMeta('title', album(1).title)
      await ed.cancelSchedule()
      expect(ed.current.value.title).toBe(album(1).title)
      expect(ed.canUndo.value).toBe(true)
    })

    it('makes no step of a value the field had already', async () => {
      const ed = await opened()
      ed.setMeta('slug', 'home')
      expect(ed.canUndo.value).toBe(false)
    })
  })

  describe('a refused slug (US-R123)', () => {
    it.each([
      ['used by another document (AC-4)', { statusCode: 409, data: { code: 'slug_taken', error: `That slug is used by ${album(2).title}`, title: album(2).title } }, `That slug is used by ${album(2).title}`],
      ['with other characters (AC-3)', { statusCode: 400, data: { code: 'invalid_slug', error: 'A slug can only have lowercase letters, digits, underscores and single hyphens, and folders with a slash after each, at most 200 characters' } }, 'A slug can only have lowercase letters, digits, underscores and single hyphens, and folders with a slash after each, at most 200 characters'],
    ])('%s says why until the slug is another', async (_what, refusal, why) => {
      const ed = useDraftEditor(t, fakeApi({ saveDraft: vi.fn(async () => { throw refusal }) }), () => 'd1')
      await ed.load()
      ed.setMeta('slug', 'café')
      expect(await ed.save()).toBe(false)
      expect(ed.slugError.value).toBe(why)
      expect(ed.notice.value).toEqual({ kind: 'error', text: why })
      expect(ed.current.value.slug).toBe('café')
      ed.setMeta('slug', 'cafe')
      expect(ed.slugError.value).toBe('')
    })
  })
})

describe('the review of a page (US-R164, US-R165)', () => {
  const sent = { ...base, status: 'changed' as const, version: 4, revision: 9, review: { state: 'in_review' as const, sentBy: 'u1', sentAt: 't' } }
  const reviewApi = (over: Partial<DraftApi> = {}) =>
    fakeApi({
      draft: vi.fn(async () => structuredClone(sent)),
      sendForReview: vi.fn(async () => structuredClone(sent)),
      approve: vi.fn(async () => ({ ...sent, review: { ...sent.review, state: 'approved' as const } })),
      sendBack: vi.fn(async () => ({ ...sent, review: { ...sent.review, state: 'sent_back' as const } })),
      ...over,
    })
  async function opened(api: DraftApi) {
    const ed = useDraftEditor(t, api, () => 'd1')
    await ed.load()
    return ed
  }

  it('saves first, then sends that version', async () => {
    const api = reviewApi()
    const ed = await opened(api)
    ed.setMeta('title', album(0).title)
    expect(await ed.sendForReview({ asked: 'u2', message: text(0) })).toBe(true)
    expect(api.saveDraft).toHaveBeenCalledOnce()
    expect(api.sendForReview).toHaveBeenCalledExactlyOnceWith('d1', { asked: 'u2', message: text(0), baseVersion: 4 })
    expect(ed.doc.value?.review?.state).toBe('in_review')
    expect(ed.notice.value).toMatchObject({ kind: 'success', text: 'Sent for review' })
  })

  it('sends nothing when the save is refused, and keeps the text', async () => {
    const api = reviewApi({ saveDraft: vi.fn(async () => { throw conflictErr }) })
    const ed = await opened(api)
    ed.setMeta('title', album(0).title)
    expect(await ed.sendForReview({ message: '' })).toBe(false)
    expect(api.sendForReview).not.toHaveBeenCalled()
    expect(ed.current.value.title).toBe(album(0).title)
  })

  it('approves, and sends back, exactly the revision on screen', async () => {
    const api = reviewApi()
    const ed = await opened(api)
    expect(await ed.answerReview()).toBe(true)
    expect(api.approve).toHaveBeenCalledExactlyOnceWith('d1', 9)
    expect(ed.doc.value?.review?.state).toBe('approved')
    expect(await ed.answerReview(text(1))).toBe(true)
    expect(api.sendBack).toHaveBeenCalledExactlyOnceWith('d1', 9, text(1))
    expect(ed.doc.value?.review?.state).toBe('sent_back')
  })

  it('shows the newer page, and says so, when it changed while it was read', async () => {
    const api = reviewApi({ approve: vi.fn(async () => { throw { statusCode: 409, data: { code: 'changed_since_read', error: 'The page changed while you were reading it. Read it again before you answer.' } } }) })
    const ed = await opened(api)
    vi.mocked(api.draft).mockResolvedValue({ ...sent, title: album(1).title, revision: 10 })
    expect(await ed.answerReview()).toBe(false)
    expect(ed.notice.value?.text).toBe('The page changed while you were reading it. Read it again before you answer.')
    expect(ed.current.value.title).toBe(album(1).title)
    expect(ed.doc.value?.revision).toBe(10)
    expect(ed.dirty.value).toBe(false)
  })
})
