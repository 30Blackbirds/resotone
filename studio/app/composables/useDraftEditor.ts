// The editor's state for one document: what is saved, what is on screen, and
// the actions on it (US-R130–R136). The API is passed in, so this runs in a
// test without Nuxt.
//
// 🔴 NOTHING ON SCREEN IS EVER DROPPED BY A FAILED CALL. A save, publish or
//    schedule that fails leaves `current` as the person left it and says so in
//    `notice`; only a deliberate discard, restore or reload replaces it.
import type { DraftInput, EditorDocument } from '~/utils/editor/types'
import { cloneJson } from '~/utils/cloneJson'
import { problemsFrom, type Problem } from '~/utils/components'
import { apiError, conflictOf, describe, isSlugRefusal, type ApiError } from '~/utils/editor/errors'
import { lastPart } from '~/utils/editor/folders'
import { draftPatch, isDirty, type Editable } from '~/utils/editor/dirty'
import { carryOver } from '~/utils/editor/carryOver'
import { undoField, type FieldRef } from '~/utils/editor/fieldRef'
import { ALL, UndoStack } from '~/utils/editor/undo'
import type { Translate } from '~/utils/shell'

export interface DraftApi {
  draft: (id: string) => Promise<EditorDocument>
  saveDraft: (id: string, input: DraftInput) => Promise<EditorDocument>
  publish: (id: string, baseVersion?: number) => Promise<{ document: EditorDocument; alreadyPublished: boolean }>
  // The version it is based on goes with each, so nothing newer is replaced
  // without a question (US-R141).
  unpublish: (id: string, baseVersion?: number) => Promise<EditorDocument>
  discard: (id: string, baseVersion?: number) => Promise<EditorDocument>
  restore: (id: string, version: number, baseVersion?: number) => Promise<EditorDocument>
  schedule: (id: string, publishAt: string) => Promise<unknown>
  cancelSchedule: (id: string) => Promise<unknown>
  /** The review of a page; none for what is not one. */
  sendForReview?: (id: string, input: { asked?: string; message: string; baseVersion?: number }) => Promise<EditorDocument>
  approve?: (id: string, revision: number) => Promise<EditorDocument>
  sendBack?: (id: string, revision: number, message: string) => Promise<EditorDocument>
  /** None where a document has no tags of its own. */
  setTags?: (id: string, tags: string[], ifVersion: number) => Promise<{ tags: string[]; version: number }>
}

export interface Notice {
  kind: 'success' | 'error' | 'info'
  text: string
  /** What succeeded, for whoever acts on it. */
  did?: 'published' | 'discarded' | 'restored'
  /** Runs the failed action again, where that can help. */
  retry?: () => void
}

/** Changes in one field closer together than this are one undo step. */
const BURST_MS = 800

/** `prepare` readies the body of a document before it is shown. What it adds is
 *  not a change of the person's, and is saved with the first one. */
export function useDraftEditor(t: Translate, api: DraftApi, id: () => string, prepare: (body: Editable['body'], d: EditorDocument) => Editable['body'] = (b) => b) {
  const editable = (d: EditorDocument): Editable => ({ title: d.title, slug: lastPart(d.slug), body: prepare(cloneJson(d.body ?? {}), d) })
  const doc = ref<EditorDocument | null>(null)
  const current = ref<Editable>({ title: '', slug: '', body: {} })
  const busy = ref<'' | 'load' | 'save' | 'publish' | 'unpublish' | 'discard' | 'restore' | 'schedule' | 'tags' | 'review'>('')
  const notice = ref<Notice | null>(null)
  // The rules of the component the draft breaks; they block publishing only.
  const problems = ref<Problem[]>([])
  const conflict = ref<{ version: number; editor: string; updatedAt: string } | null>(null)
  // Access changed under the editor (US-R057): 403, the role was lowered or
  // removed; 404, the project or page is gone. What was typed stays.
  const refused = ref<403 | 404 | null>(null)
  // The slug the API refused, and why. Another slug is another question.
  const refusedSlug = ref({ slug: '', why: '' })
  const slugError = computed(() => (refusedSlug.value.slug === current.value.slug ? refusedSlug.value.why : ''))
  // Reaches back to when the document was opened, past a save too (US-R122).
  const undo = new UndoStack<Editable>()
  const undoTick = ref(0) // makes canUndo/canRedo reactive

  const saved = computed(() => (doc.value ? editable(doc.value) : null))
  const dirty = computed(() => isDirty(saved.value, current.value))
  const canUndo = computed(() => (undoTick.value, undo.canUndo))
  const canRedo = computed(() => (undoTick.value, undo.canRedo))

  function take(d: EditorDocument) {
    doc.value = d
    current.value = editable(d)
  }

  async function load() {
    busy.value = 'load'
    try {
      take(await api.draft(id()))
      undo.clear()
      undoTick.value++
      conflict.value = null
    } finally {
      busy.value = ''
    }
  }

  /** Lets go of a document that is gone, with what was typed in it. */
  function clear() {
    doc.value = null
    current.value = { title: '', slug: '', body: {} }
    undo.clear()
    undoTick.value++
  }

  let burst = { of: '', at: 0 }

  /** Records the state before a change, `of` the field with this id. */
  function record(of: string) {
    undo.record(current.value, of)
    undoTick.value++
    burst = { of: '', at: 0 }
  }

  /** Makes a change, as one undo step. Changes in a row to the same field, as
   *  typing gives, are one step together. */
  function change(next: Editable, field?: FieldRef) {
    // Leaving a field may write what it holds already: that is no change.
    if (!isDirty(current.value, next)) return
    const of = field ? undoField(field).id : ''
    const at = Date.now()
    if (!of || of !== burst.of || at - burst.at > BURST_MS) record(of)
    burst = { of, at }
    current.value = next
  }
  const setBody = (body: Editable['body'], field?: FieldRef) => change({ ...current.value, body }, field)
  const setMeta = (meta: 'title' | 'slug', v: string) => change({ ...current.value, [meta]: v }, { meta })

  /** Puts `next` on screen; false when there was nothing to go to. */
  function step(next: Editable | undefined): boolean {
    burst = { of: '', at: 0 }
    if (next) current.value = next
    undoTick.value++
    return !!next
  }

  function fail(action: 'save' | 'publish' | 'schedule' | 'other', e: ApiError) {
    if (action !== 'other' && (e.status === 403 || e.status === 404)) {
      refused.value = e.status
      return
    }
    conflict.value = conflictOf(e)
    if (isSlugRefusal(e)) refusedSlug.value = { slug: current.value.slug, why: describe(t, action, e) }
    const found = problemsFrom(e)
    if (found.length) problems.value = found
    notice.value = { kind: 'error', text: describe(t, action, e) }
  }

  async function run<T>(kind: Exclude<typeof busy.value, '' | 'load'>, action: 'save' | 'publish' | 'schedule' | 'other', fn: () => Promise<T>): Promise<T | undefined> {
    if (busy.value) return undefined
    busy.value = kind
    notice.value = null
    try {
      const r = await fn()
      refused.value = null // a call that went through proves access again
      return r
    } catch (e) {
      fail(action, apiError(e))
      return undefined
    } finally {
      busy.value = ''
    }
  }

  /** Saves what changed. Returns false when the save did not happen; "Try again"
   *  then runs `again`, the whole action the save was part of. */
  async function save(again: () => unknown = save): Promise<boolean> {
    return !doc.value || !dirty.value || store(again)
  }

  async function store(again: () => unknown): Promise<boolean> {
    if (!doc.value) return false
    const patch: DraftInput = draftPatch(saved.value!, current.value)
    // The first save makes the document, also when nothing is filled in.
    if (doc.value.version === 0) patch.body = current.value.body
    // The slug here is the last part; the folder is the one the page is in, also
    // when it got another name since.
    if (patch.slug !== undefined) patch.folderId = doc.value.folderId ?? null
    const stored = await run('save', 'save', () => api.saveDraft(id(), { ...patch, baseVersion: doc.value!.version }))
    if (!stored) {
      // A conflict is settled in its own dialog; saving again would only meet it again.
      // Nor does a refused slug get better by itself.
      if (notice.value && !conflict.value && !slugError.value) notice.value.retry = () => void again()
      return false
    }
    refusedSlug.value = { slug: '', why: '' }
    const onScreen = current.value
    doc.value = stored
    current.value = onScreen // what was typed while saving stays
    notice.value = { kind: 'success', text: t('Saved as draft') }
    return true
  }

  /** Saves first, then publishes that version. What was never saved, as a
   *  global can be, is saved as it is. */
  async function publish(again: () => unknown = publish) {
    if (!(await (doc.value?.version === 0 ? store(again) : save(again)))) return
    const sent = current.value
    const r = await run('publish', 'publish', () => api.publish(id(), doc.value?.version))
    if (!r) return
    // What was typed while publishing stays, as a change of the published page.
    if (isDirty(sent, current.value)) doc.value = r.document
    else take(r.document)
    notice.value = r.alreadyPublished
      ? { kind: 'success', text: t('Already published') }
      : { kind: 'success', text: t('Published'), did: 'published' }
  }

  async function unpublish() {
    const d = await run('unpublish', 'other', () => api.unpublish(id(), doc.value?.version))
    if (d) {
      doc.value = d
      notice.value = { kind: 'success', text: t('Unpublished') }
    }
  }

  /** Saves first, then asks for a review of that version. */
  async function sendForReview(input: { asked?: string; message: string }): Promise<boolean> {
    if (!api.sendForReview || !(await save(() => undefined))) return false
    const ask = api.sendForReview
    const d = await run('review', 'other', () => ask(id(), { ...input, baseVersion: doc.value?.version }))
    if (!d) return false
    doc.value = d
    notice.value = { kind: 'success', text: t('Sent for review') }
    return true
  }

  /** Answers a review of exactly what is on screen: approves it, or sends it
   *  back with a message. When it changed meanwhile, the newer one is shown. */
  async function answerReview(message?: string): Promise<boolean> {
    const { approve, sendBack } = api
    const revision = doc.value?.revision
    if (!approve || !sendBack || revision === undefined) return false
    const d = await run('review', 'other', () => (message === undefined ? approve(id(), revision) : sendBack(id(), revision, message)))
    if (d) {
      doc.value = d
      notice.value = { kind: 'success', text: message === undefined ? t('Approved') : t('Sent back') }
      return true
    }
    const now = notice.value ? await api.draft(id()).catch(() => null) : null
    if (now) renamed(now)
    return false
  }

  /** Throws away the unpublished changes, saved and unsaved. Where none is
   *  saved, what is published is here already, and there is nothing to ask for. */
  async function discard() {
    const d = await run('discard', 'other', async () => (doc.value?.status === 'published' ? doc.value : api.discard(id(), doc.value?.version)))
    if (d) {
      record(ALL)
      take(d)
      notice.value = { kind: 'success', text: t('Changes discarded'), did: 'discarded' }
    }
  }

  async function restore(version: number) {
    const d = await run('restore', 'other', () => api.restore(id(), version, doc.value?.version))
    if (d) {
      record(ALL)
      take(d)
      notice.value = { kind: 'success', text: t('Restored as a new draft'), did: 'restored' }
    }
  }

  /** Only the schedule changed: what is typed, and what can be undone, stays. */
  async function readSchedule() {
    const { schedule } = await api.draft(id())
    if (doc.value) doc.value = { ...doc.value, schedule }
  }

  async function schedule(at: Date, again: () => unknown = () => schedule(at)) {
    if (!(await save(again))) return false
    const ok = await run('schedule', 'schedule', () => api.schedule(id(), at.toISOString()))
    if (ok === undefined) return false
    await readSchedule()
    notice.value = { kind: 'success', text: t('Scheduled') }
    return true
  }

  async function cancelSchedule() {
    const ok = await run('schedule', 'other', () => api.cancelSchedule(id()))
    if (ok === undefined) return
    await readSchedule()
    notice.value = { kind: 'success', text: t('Schedule cancelled') }
  }

  /** The page was saved as `d` from outside the editor: a new title, or another
   *  address. What is not saved here stays, with that in it. */
  function renamed(d: EditorDocument) {
    const [before, mine] = [doc.value, current.value]
    const kept = dirty.value
    // A move changes nothing that can be undone here.
    if (before && isDirty(editable(before), editable(d))) record(ALL)
    take(d)
    if (kept && before) current.value = carryOver(editable(before), editable(d), mine)
  }

  /** Tags are live at once and no part of the draft: what is typed stays. */
  async function setTags(tags: string[]) {
    if (!api.setTags) return false
    const set = api.setTags
    const d = await run('tags', 'other', () => set(id(), tags, doc.value!.version))
    if (d && doc.value) doc.value = { ...doc.value, tags: d.tags, version: d.version }
    return !!d
  }

  /** After a conflict: keep mine on top of the newest version, or take theirs. */
  async function resolveConflict(keep: 'mine' | 'theirs') {
    const mine = current.value
    const theirs = await api.draft(id())
    if (keep === 'theirs') record(ALL)
    take(theirs)
    if (keep === 'mine') current.value = mine
    conflict.value = null
  }

  return {
    doc, current, busy, notice, problems, conflict, refused, slugError, dirty, canUndo, canRedo,
    load, clear, save, publish, unpublish, discard, restore, schedule, cancelSchedule, resolveConflict,
    renamed, setTags, sendForReview, answerReview,
    setBody, setMeta,
    undo: () => step(undo.undo(current.value)),
    redo: () => step(undo.redo(current.value)),
    /** Takes back the last change to one field; false when it had none. */
    undoField: (field: FieldRef) => step(undo.undo(current.value, undoField(field))),
  }
}
