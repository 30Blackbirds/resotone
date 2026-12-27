// Undo and redo of what is on screen (US-R122). Snapshots, not diffs: a page
// body is small, and a snapshot cannot drift from what was on screen. A step
// says which field it changed, so the cursor in a field can take that field's
// typing back first.

interface Step {
  /** What it changed: a field's id, '' for more than one field, or ALL. */
  field: string
  state: string
}

/** A step that put another document on screen: a discard, a restored version.
 *  What was typed before it is not taken back past it. */
export const ALL = '*'

/** One field: its id, and how its value goes from one state to another. */
export interface UndoField<T> {
  id: string
  copy: (from: T, to: T) => void
}

const cloned = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T

export class UndoStack<T> {
  private past: Step[] = []
  private future: Step[] = []

  constructor(private readonly limit = 100) {}

  /** Records the state before a change. A new change clears what was undone. */
  record(state: T, field = ''): void {
    const last = this.past.at(-1)
    const snap = JSON.stringify(state)
    this.future = []
    if (last?.state === snap) {
      last.field = field
      return
    }
    this.past.push({ field, state: snap })
    if (this.past.length > this.limit) this.past.shift()
  }

  get canUndo(): boolean {
    return this.past.length > 0
  }

  get canRedo(): boolean {
    return this.future.length > 0
  }

  /** The state to go back to, given the current one; undefined with none. With
   *  a field it takes back the last change to that one, and leaves what was
   *  changed elsewhere since. */
  undo(current: T, field?: UndoField<T>): T | undefined {
    const at = field ? this.lastOf(field.id) : this.past.length - 1
    const [step] = at < 0 ? [] : this.past.splice(at, 1)
    if (!step) return undefined
    this.future.push({ field: step.field, state: JSON.stringify(current) })
    const before = JSON.parse(step.state) as T
    if (!field || at === this.past.length) return before
    // The later steps are about other fields: they keep their change, with
    // this field as it is from now on.
    for (const later of this.past.slice(at)) {
      const state = JSON.parse(later.state) as T
      field.copy(before, state)
      later.state = JSON.stringify(state)
    }
    const next = cloned(current)
    field.copy(before, next)
    return next
  }

  redo(current: T): T | undefined {
    const next = this.future.pop()
    if (!next) return undefined
    this.past.push({ field: next.field, state: JSON.stringify(current) })
    return JSON.parse(next.state) as T
  }

  clear(): void {
    this.past = []
    this.future = []
  }

  private lastOf(field: string): number {
    const at = this.past.findLastIndex((s) => s.field === field || s.field === ALL)
    return this.past[at]?.field === field ? at : -1
  }
}
