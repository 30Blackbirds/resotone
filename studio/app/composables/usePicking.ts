// Opening and leaving the picker of a field, and where the cursor goes then
// (US-R235): to the button it was opened from, or to the one in its place.
import type { ShallowRef } from 'vue'

/** `T` says which target is being chosen; null is none. */
export function usePicking<T>(root: Readonly<ShallowRef<HTMLElement | null>>) {
  const picking = shallowRef<T | null>(null)
  /** Closes the picker and focuses the nth button that chooses; when there are
   *  fewer, the last. */
  async function close(button = 0) {
    picking.value = null
    await nextTick()
    const all = root.value?.querySelectorAll<HTMLElement>('[data-choose]') ?? []
    all[Math.min(button, all.length - 1)]?.focus()
  }
  return { picking, close }
}
