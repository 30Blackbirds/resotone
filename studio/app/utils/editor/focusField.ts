// Gives a field of the form the cursor, wherever the form is about to show it.

// The toolbar of a rich text is not what is typed in.
const CONTROL = 'input, textarea, select:not([role="group"] > *), [contenteditable="true"]'

/** Focuses what is typed or chosen in, inside an element; a list of components
 *  has only its buttons. */
export async function focusControl(el: HTMLElement | null | undefined) {
  // The editor of a rich text is fetched the first time one is shown.
  for (let i = 0; i < 80 && el?.querySelector(`${CONTROL}, [data-loading]`)?.matches('[data-loading]'); i++) await new Promise((done) => setTimeout(done, 25))
  ;(el?.querySelector<HTMLElement>(CONTROL) ?? el?.querySelector<HTMLElement>('button'))?.focus({ preventScroll: true })
}

/** Whether a tab around the element is still taking the place of another: the
 *  old one's fields stand above it until they have faded. */
function swapping(el: HTMLElement) {
  for (let panel = el.closest('[role="tabpanel"]'); panel; panel = panel.parentElement?.closest('[role="tabpanel"]') ?? null) {
    if ([...(panel.parentElement?.children ?? [])].some((x) => x !== panel && x.matches('[role="tabpanel"]'))) return true
  }
  return false
}

/** Waits for an element that a tab is about to show, until the panel is at rest:
 *  a click right after must not miss because the panel moves under it. */
export async function atRest(find: () => HTMLElement | null | undefined) {
  const ready = (el = find()) => !!el && !swapping(el)
  for (let i = 0; i < 40 && !ready(); i++) await new Promise((done) => setTimeout(done, 25))
  return find()
}

/** Counts the fields asked for: the last one gets the cursor. */
let asked = 0

/** Waits for the field on a body path to be drawn inside `root`, since a tab
 *  takes the length of its transition to show its fields, and focuses it. A
 *  field that is not shown (US-R241) gives nothing, and neither does one when
 *  another was asked for while it waited. */
export async function focusField(root: () => HTMLElement | null | undefined, path: string) {
  const mine = ++asked
  const find = () => root()?.querySelector<HTMLElement>(`[data-field-path="${path}"]`)
  const el = await atRest(find)
  if (mine !== asked) return
  el?.scrollIntoView({ block: 'center' })
  await focusControl(find())
}
