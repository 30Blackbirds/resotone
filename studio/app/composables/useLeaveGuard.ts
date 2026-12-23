// Asks before unsaved changes are lost (US-R130): when the page is left, when
// the tab is closed, and when another project or organisation is opened. The
// last one asks before anything is switched, so "Stay" leaves the page in the
// project it belongs to.
import type { Ref } from 'vue'

// Module state, as in useEditorCommands: one editor is on screen at a time.
let guard: ((opts: { askOnce?: boolean }) => Promise<boolean>) | null = null

/** Whether the page on screen may be left for another project. Once it may,
 *  the navigation that follows does not ask again. With askOnce, "Stay" is the
 *  answer until nothing is unsaved: for a caller that is not the person, and
 *  would ask again and again. */
export async function mayLeavePage(opts: { askOnce?: boolean } = {}): Promise<boolean> {
  return guard ? guard(opts) : true
}

/** Guards the page that calls it for as long as it is mounted. */
export function useLeaveGuard(dirty: Readonly<Ref<boolean>>) {
  /** Whether the question is on screen. */
  const asking = ref(false)
  let answer: ((leave: boolean) => void) | null = null
  let leaving = false
  let stayed = false
  watch(dirty, () => (stayed = false))

  function settle(leave: boolean) {
    asking.value = false
    answer?.(leave)
    answer = null
  }
  /** Lets the page be left without asking, as when it was just deleted. */
  function release() {
    leaving = true
  }
  async function mayLeave(): Promise<boolean> {
    if (leaving || !dirty.value) return true
    settle(false) // a second way out replaces the first
    asking.value = true
    return new Promise((resolve) => (answer = resolve))
  }

  async function forSwitch({ askOnce }: { askOnce?: boolean }) {
    if (askOnce && stayed) return false
    const leave = await mayLeave()
    if (askOnce) stayed = !leave
    if (leave) release()
    return leave
  }
  function onUnload(e: BeforeUnloadEvent) {
    if (dirty.value) e.preventDefault()
  }
  onMounted(() => {
    guard = forSwitch
    window.addEventListener('beforeunload', onUnload)
  })
  onBeforeUnmount(() => {
    if (guard === forSwitch) guard = null
    window.removeEventListener('beforeunload', onUnload)
  })
  onBeforeRouteLeave(mayLeave)
  onBeforeRouteUpdate((to, from) => to.path === from.path || mayLeave())

  return { asking, settle, release }
}
