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
import { apiError, conflictOf, describe, type ApiError } from '~/utils/editor/errors'
import { draftPatch, isDirty, type Editable } from '~/utils/editor/dirty'
import { UndoStack } from '~/utils/editor/undo'
import type { Translate } from '~/utils/shell'

export interface DraftApi {
  draft: (id: string) => Promise<EditorDocument>
  saveDraft: (id: string, input: DraftInput) => Promise<EditorDocument>
  publish: (id: string, baseVersion?: number) => Promise<{ document: EditorDocument; alreadyPublished: boolean }>
  unpublish: (id: string) => Promise<EditorDocument>
  discard: (id: string) => Promise<EditorDocument>
  restore: (id: string, version: number) => Promise<EditorDocument>
  schedule: (id: string, publishAt: string) => Promise<unknown>
  cancelSchedule: (id: string) => Promise<unknown>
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
  const editable = (d: EditorDocument): Editable => ({ title: d.title, slug: d.slug, body: prepare(cloneJson(d.body ?? {}), d) })
  const doc = ref<EditorDocument | null>(null)
  const current = ref<Editable>({ title: '', slug: '', body: {} })
  const busy = ref<'' | 'load' | 'save' | 'publish' | 'unpublish' | 'discard' | 'restore' | 'schedule'>('')
  const notice = ref<Notice | null>(null)
  // The rules of the component the draft breaks; they block publishing only.
  const problems = ref<Problem[]>([])
  const conflict = ref<{ version: number; editor: string; updatedAt: string } | null>(null)
  // Access changed under the editor (US-R057): 403, the role was lowered or
  // removed; 404, the project or page is gone. What was typed stays.
  const refused = ref<403 | 404 | null>(null)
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

  let burst = { of: '', at: 0 }

  /** Call before each change made on screen, with the state before it. */
  function beforeChange() {
    undo.record(current.value)
    undoTick.value++
    burst = { of: '', at: 0 }
  }

  /** Changes the body, as one undo step. Changes in a row to the same `field`,
   *  as typing gives, are one step together. */
  function setBody(body: Editable['body'], field = '') {
    const at = Date.now()
    if (!field || field !== burst.of || at - burst.at > BURST_MS) beforeChange()
    burst = { of: field, at }
    current.value = { ...current.value, body }
  }

  function step(dir: 'undo' | 'redo') {
    burst = { of: '', at: 0 }
    const next = dir === 'undo' ? undo.undo(current.value) : undo.redo(current.value)
    if (next) current.value = next
    undoTick.value++
  }

  function fail(action: 'save' | 'publish' | 'schedule' | 'other', e: ApiError) {
    if (action !== 'other' && (e.status === 403 || e.status === 404)) {
      refused.value = e.status
      return
    }
    conflict.value = conflictOf(e)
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
    if (!doc.value || !dirty.value) return true
    const patch = draftPatch(saved.value!, current.value)
    const stored = await run('save', 'save', () => api.saveDraft(id(), { ...patch, baseVersion: doc.value!.version }))
    if (!stored) {
      // A conflict is settled in its own dialog; saving again would only meet it again.
      if (notice.value && !conflict.value) notice.value.retry = () => void again()
      return false
    }
    const onScreen = current.value
    doc.value = stored
    current.value = onScreen // what was typed while saving stays
    notice.value = { kind: 'success', text: t('Saved as draft') }
    return true
  }

  /** Saves first, then publishes that version. */
  async function publish(again: () => unknown = publish) {
    if (!(await save(again))) return
    const r = await run('publish', 'publish', () => api.publish(id(), doc.value?.version))
    if (!r) return
    take(r.document)
    notice.value = r.alreadyPublished
      ? { kind: 'success', text: t('Already published') }
      : { kind: 'success', text: t('Published'), did: 'published' }
  }

  async function unpublish() {
    const d = await run('unpublish', 'other', () => api.unpublish(id()))
    if (d) {
      doc.value = d
      notice.value = { kind: 'success', text: t('Unpublished') }
    }
  }

  /** Throws away the unpublished changes, saved and unsaved. */
  async function discard() {
    const d = await run('discard', 'other', () => api.discard(id()))
    if (d) {
      take(d)
      notice.value = { kind: 'success', text: t('Changes discarded'), did: 'discarded' }
    }
  }

  async function restore(version: number) {
    const d = await run('restore', 'other', () => api.restore(id(), version))
    if (d) {
      beforeChange()
      take(d)
      notice.value = { kind: 'success', text: t('Version {n} restored as a draft', { n: version }), did: 'restored' }
    }
  }

  async function schedule(at: Date, again: () => unknown = () => schedule(at)) {
    if (!(await save(again))) return false
    const ok = await run('schedule', 'schedule', () => api.schedule(id(), at.toISOString()))
    if (ok === undefined) return false
    await load()
    notice.value = { kind: 'success', text: t('Scheduled') }
    return true
  }

  async function cancelSchedule() {
    const ok = await run('schedule', 'other', () => api.cancelSchedule(id()))
    if (ok === undefined) return
    await load()
    notice.value = { kind: 'success', text: t('Schedule cancelled') }
  }

  /** After a conflict: keep mine on top of the newest version, or take theirs. */
  async function resolveConflict(keep: 'mine' | 'theirs') {
    const mine = current.value
    await load()
    if (keep === 'mine' && doc.value) {
      beforeChange()
      current.value = mine
    }
    conflict.value = null
  }

  return {
    doc, current, busy, notice, problems, conflict, refused, dirty, canUndo, canRedo,
    load, save, publish, unpublish, discard, restore, schedule, cancelSchedule, resolveConflict,
    beforeChange, setBody, undo: () => step('undo'), redo: () => step('redo'),
  }
}
