// Undo and redo of the editor's body (US-R118). Snapshots, not diffs: a page
// body is small, and a snapshot cannot drift from what was on screen.

export class UndoStack<T> {
  private past: string[] = []
  private future: string[] = []

  constructor(private readonly limit = 100) {}

  /** Records the state before a change. A new change clears what was undone. */
  record(state: T): void {
    const snap = JSON.stringify(state)
    if (this.past.at(-1) === snap) return
    this.past.push(snap)
    if (this.past.length > this.limit) this.past.shift()
    this.future = []
  }

  get canUndo(): boolean {
    return this.past.length > 0
  }

  get canRedo(): boolean {
    return this.future.length > 0
  }

  /** The state to go back to, given the current one; undefined with none. */
  undo(current: T): T | undefined {
    const prev = this.past.pop()
    if (prev === undefined) return undefined
    this.future.push(JSON.stringify(current))
    return JSON.parse(prev) as T
  }

  redo(current: T): T | undefined {
    const next = this.future.pop()
    if (next === undefined) return undefined
    this.past.push(JSON.stringify(current))
    return JSON.parse(next) as T
  }

  clear(): void {
    this.past = []
    this.future = []
  }
}
