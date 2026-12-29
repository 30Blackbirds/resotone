// The option the arrow keys have come to in a list under a search box, where
// the focus stays in the box (the combobox pattern).
import type { ShallowRef } from 'vue'

interface Options {
  count: () => number
  list: Readonly<ShallowRef<HTMLElement | null>>
  choose: (i: number) => void
}

export function useActiveOption({ count, list, choose }: Options) {
  /** -1 while there is none. */
  const active = ref(-1)
  const uid = useId()

  function go(to: number) {
    const n = count()
    if (!n || active.value < 0) return
    active.value = (to + n) % n
    show()
  }
  const show = () => void nextTick(() => list.value?.children[active.value]?.scrollIntoView?.({ block: 'nearest' }))
  const KEYS: Record<string, () => void> = {
    ArrowDown: () => go(active.value + 1),
    ArrowUp: () => go(active.value - 1),
    Home: () => go(0),
    End: () => go(-1),
    Enter: () => {
      if (active.value >= 0 && active.value < count()) choose(active.value)
    },
  }
  function onKey(e: KeyboardEvent) {
    const act = !e.isComposing && KEYS[e.key]
    if (!act) return
    e.preventDefault()
    act()
  }
  return { active, show, onKey, listId: `${uid}-list`, optionId: (i: number) => `${uid}-${i}` }
}
