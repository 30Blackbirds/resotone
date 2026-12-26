// What moving a row of a grundtone list or table needs besides its grip: Move up
// and Move down in the row's menu, for those who cannot drag, and what the grip
// itself lacks (`grips`, for v-bind on the list or table).
import type { OverflowMenuItem } from '@grundtone/vue'
import { movedText } from '~/utils/grundtoneTexts'

export function useRowMoves(total: () => number, move: (from: number, to: number) => void) {
  const { t } = useT()
  /** Read out after a move from the menu; belongs in a role="status". */
  const said = ref('')

  const moveItems = (i: number): OverflowMenuItem[] => [
    { label: t('Move up'), value: 'up', disabled: i === 0 },
    { label: t('Move down'), value: 'down', disabled: i === total() - 1 },
  ]

  /** Does what was chosen in the menu of row `i`, called `text`. */
  async function onMoveItem(i: number, text: string, item: OverflowMenuItem) {
    const to = item.value === 'up' ? i - 1 : item.value === 'down' ? i + 1 : i
    if (to === i) return
    const menu = document.activeElement?.closest('.gt-overflow-menu')
    said.value = ''
    move(i, to)
    await nextTick()
    said.value = movedText(t)({ text, position: to + 1, total: total() })
    // The row's element was moved, which drops the focus: back to the menu.
    menu?.querySelector<HTMLElement>('[aria-haspopup]')?.focus()
  }

  const gripOf = (e: Event) => (e.target as Element).closest<HTMLElement>('[aria-keyshortcuts*="Alt+Arrow"]')

  // TODO(grundtone): 3.16.1 moves a row with Alt and an arrow key only. The
  // arrow key alone does the same here.
  function onKeydown(e: KeyboardEvent) {
    if (e.altKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return
    const grip = gripOf(e)
    if (!grip) return
    e.preventDefault()
    grip.dispatchEvent(new KeyboardEvent('keydown', { key: e.key, altKey: true, bubbles: true, cancelable: true }))
  }

  // TODO(grundtone): 3.16.1 ends a drag when the grip loses the pointer, and it
  // does each time its row's element is moved, which is on every way up. While a
  // grip is held it is not told of that, and gets the events that land elsewhere.
  function onPointerdown(down: PointerEvent) {
    const grip = gripOf(down)
    if (!grip) return
    const held = new AbortController()
    const pass = (e: PointerEvent) => {
      if (e.pointerId !== down.pointerId) return
      if (e.type === 'lostpointercapture') return e.stopPropagation()
      if (e.type !== 'pointermove') held.abort()
      if (!grip.contains(e.target as Node)) grip.dispatchEvent(new PointerEvent(e.type, e))
    }
    for (const type of ['pointermove', 'pointerup', 'pointercancel', 'lostpointercapture'] as const) {
      window.addEventListener(type, pass, { capture: true, signal: held.signal })
    }
  }

  return { said, moveItems, onMoveItem, grips: { onKeydown, onPointerdown } }
}
