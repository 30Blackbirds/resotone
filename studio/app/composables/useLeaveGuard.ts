// Asks before unsaved changes are lost (US-R010, US-R101, US-R130). There is
// one question for every way out: a link, the browser's Back, another window,
// another project, logging out. It covers the page in the editor and the window
// open over it, and is asked once for both.
//
// A change of address is asked about by the router guard. What does more than
// change the address (it opens another project, or ends the session) calls
// mayLeavePage() before it does anything, so "Stay" leaves everything as it was.
import type { Ref } from 'vue'
import type { RouteLocationNormalized } from 'vue-router'

/** What is about to be left: the window over the page, or the page with any
 *  window over it. */
export type Leaving = 'overlay' | 'page'

// Module state, as in useEditorCommands: one editor is on screen at a time.
const pageDirty = shallowRef<(() => boolean) | null>(null)
let answer: ((leave: boolean) => void) | null = null
/** The person said "Leave": nothing more is asked until that has happened. */
let released = false
/** "Stay" was the answer to a caller that asks once, until nothing is unsaved. */
let stayed = false

/** Set by a section that holds unsaved changes, for as long as it does. */
export const useOverlayDirty = () => useState<boolean>('shell-overlay-dirty', () => false)
/** The question on screen: what it is about, or null. */
const useAsking = () => useState<Leaving | null>('leave-asking', () => null)

const isDirty = (what: Leaving) => useOverlayDirty().value || (what === 'page' && !!pageDirty.value?.())
const unsaved = (what: Leaving) => !released && isDirty(what)

function settle(leave: boolean) {
  useAsking().value = null
  answer?.(leave)
  answer = null
}

async function mayLeave(what: Leaving): Promise<boolean> {
  if (!unsaved(what)) return true
  settle(false) // a second way out replaces the first
  useAsking().value = what
  return new Promise((resolve) => (answer = resolve))
}

/** Whether the page, and the window over it, may be left. Once they may, the
 *  navigation that follows does not ask again. With askOnce, "Stay" is the
 *  answer until nothing is unsaved: for a caller that is not the person, and
 *  would ask again and again. */
export async function mayLeavePage({ askOnce = false } = {}): Promise<boolean> {
  if (askOnce && stayed) return false
  const leave = await mayLeave('page')
  if (askOnce) stayed = !leave
  // Asked again before the page is gone, the answer still stands.
  released ||= leave && unsaved('page')
  return leave
}

/** The page was not left after all: its changes are asked about again. */
export function stayOnPage() {
  released = false
}

/** Guards the page that calls it for as long as it is mounted. */
export function useLeaveGuard(dirty: Readonly<Ref<boolean>>) {
  const read = () => dirty.value
  onMounted(() => (pageDirty.value = read))
  onBeforeUnmount(() => {
    if (pageDirty.value === read) pageDirty.value = null
  })
  /** Lets the page be left without asking, as when it was just deleted. */
  function release() {
    released = true
  }
  return { release }
}

/** What a change of address leaves, or null when everything stays. */
function leftBy(to: RouteLocationNormalized, from: RouteLocationNormalized): Leaving | null {
  if (to.path !== from.path) return 'page'
  const { overlay, tab } = from.query
  // Each page of Project settings has its own Save. The other windows keep, or
  // ask about, what is typed in their parts themselves.
  const page = overlay === 'settings' && to.query.tab !== tab
  return overlay && (page || to.query.overlay !== overlay) ? 'overlay' : null
}

/** The question itself, for the one dialog that shows it. While that is
 *  mounted, changing the address and closing the tab are guarded. */
export function useLeaveQuestion() {
  const router = useRouter()
  const asking = useAsking()
  const off: (() => void)[] = []
  // At once: another page may be dirty before the next tick.
  watch(() => isDirty('page'), (dirty) => { if (!dirty) stayed = false }, { immediate: true, flush: 'sync' })

  function onUnload(e: BeforeUnloadEvent) {
    if (unsaved('page')) e.preventDefault()
  }
  onMounted(() => {
    off.push(
      router.beforeEach((to, from) => {
        const what = leftBy(to, from)
        return what ? mayLeave(what) : true
      }),
      router.afterEach(stayOnPage),
    )
    window.addEventListener('beforeunload', onUnload)
    // The browser's back/forward cache brings a page back as it was left.
    window.addEventListener('pageshow', stayOnPage)
  })
  onBeforeUnmount(() => {
    for (const stop of off) stop()
    window.removeEventListener('beforeunload', onUnload)
    window.removeEventListener('pageshow', stayOnPage)
  })
  return { asking, settle }
}
