// Gives a field of the form the cursor, wherever the form is about to show it.

// The toolbar of a rich text is not what is typed in, and a link that is
// chosen has a button that changes it.
const CONTROL = '[data-choose], input, textarea, select:not([role="group"] > *), [contenteditable="true"]'

/** Focuses what is typed or chosen in, inside an element; a list of components
 *  has only its buttons. */
export async function focusControl(el: HTMLElement | null | undefined) {
  // The editor of a rich text is fetched the first time one is shown.
  for (let i = 0; i < 80 && el?.querySelector(`${CONTROL}, [data-loading]`)?.matches('[data-loading]'); i++) await new Promise((done) => setTimeout(done, 25))
  ;(el?.querySelector<HTMLElement>(CONTROL) ?? el?.querySelector<HTMLElement>('button'))?.focus({ preventScroll: true })
}

/** Counts the fields asked for: the last one gets the cursor. */
let asked = 0

/** Waits for the field on a body path to be drawn inside `root`, since its tab
 *  may still have to open, and focuses it. A field that is not shown (US-R241)
 *  gives nothing, and neither does one when another was asked for while it
 *  waited. */
export async function focusField(root: () => HTMLElement | null | undefined, path: string) {
  const mine = ++asked
  const find = () => root()?.querySelector<HTMLElement>(`[data-field-path="${path}"]`)
  for (let i = 0; i < 40 && !find(); i++) await new Promise((done) => setTimeout(done, 25))
  if (mine !== asked) return
  const el = find()
  el?.scrollIntoView({ block: 'center' })
  await focusControl(el)
}
