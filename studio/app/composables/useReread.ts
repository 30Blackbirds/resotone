// Reads something again while its outcome is still open, so a person who stays
// on the page is told: a mail that could not be delivered (US-R380). Every 15
// seconds for ten minutes, and only while the page is in view; after that the
// next visit tells.
const EVERY = 15_000
const TIMES = 40

/** `waiting` names what is waited for; empty is nothing. Another name starts
 *  the ten minutes again. */
export function useReread(waiting: () => string, read: () => unknown) {
  let timer: ReturnType<typeof setInterval> | undefined
  const stop = () => clearInterval(timer)
  watch(
    waiting,
    (w) => {
      stop()
      if (!w) return
      let left = TIMES
      timer = setInterval(() => {
        if (document.visibilityState === 'visible') void read()
        if (--left === 0) stop()
      }, EVERY)
    },
    { immediate: true },
  )
  onBeforeUnmount(stop)
}
