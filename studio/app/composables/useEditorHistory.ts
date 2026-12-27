// Undo and redo as the keys and the buttons ask for them (US-R122): with the
// cursor in a field of the document, that field's typing first.
import { isTypingTarget } from '@grundtone/utils'
import type { ComponentEditor } from '~/composables/useComponentEditor'
import type { useDraftEditor } from '~/composables/useDraftEditor'
import type { FieldRef } from '~/utils/editor/fieldRef'
import { track } from '~/utils/telemetry'

type Editor = Pick<ReturnType<typeof useDraftEditor>, 'undo' | 'redo' | 'undoField'>

export function useEditorHistory(ed: Editor, components: Pick<ComponentEditor, 'fieldRef'>) {
  /** The field with the cursor; null when nothing is being typed in, and false
   *  for a box whose text is not in the document: a comment, a new tag. */
  function typing(): FieldRef | null | false {
    const el = document.activeElement
    if (!isTypingTarget(el)) return null
    if (el!.closest('[data-own-undo]')) return false
    const meta = el!.closest<HTMLElement>('[data-meta]')?.dataset.meta
    if (meta) return { meta: meta as 'title' | 'slug' }
    const path = el!.closest<HTMLElement>('[data-field-path]')?.dataset.fieldPath
    return path ? components.fieldRef(path) : false
  }

  function undo() {
    if (ed.undo()) track('editor.undo')
  }
  function redo() {
    if (ed.redo()) track('editor.redo')
  }
  return {
    undo,
    redo,
    /** For the shortcuts; false leaves the key to the browser. */
    keys: {
      undo: () => {
        const field = typing()
        if (field === false) return false
        if (field && ed.undoField(field)) track('editor.undo')
        else undo()
      },
      redo: () => (typing() === false ? false : redo()),
    },
  }
}
