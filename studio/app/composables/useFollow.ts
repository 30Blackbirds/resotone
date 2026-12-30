// Asks about something the server works on, again and again until it is done or
// the component is gone. An answer that failed is asked for again too.

/** How often. */
const EVERY = 2000

/** `ask` reads how far it is and answers whether it still runs. */
export function useFollow(ask: () => Promise<boolean>) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let gone = false
  onBeforeUnmount(() => {
    gone = true
    clearTimeout(timer)
  })
  return function follow() {
    clearTimeout(timer)
    if (gone) return
    timer = setTimeout(async () => {
      if (await ask().catch(() => true)) follow()
    }, EVERY)
  }
}
